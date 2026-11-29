package com.dreamecho.player.adapters

import com.dreamecho.player.application.*
import com.dreamecho.player.contracts.DreamEchoRoutes
import com.dreamecho.player.domain.*
import com.dreamecho.player.ports.PlayerPort
import java.time.Instant
import kotlinx.serialization.json.*

/**
 * Exact D1 subset of the canonical Core contract. Unsupported operations and display kinds fail
 * closed; it is not a replacement for the full JSON Schema.
 */
class CoreHttpAdapter(private val transport: HttpTransport) : PlayerPort {
    override fun worldRequest(contentVersion: String) = buildJsonObject {
        put("publishedContentVersion", contentVersion)
        put("locale", "en-US")
        put("clientCapabilities", NativeCapabilities.json())
    }
        .toString()

    override fun worldFingerprint(rawRequest: String) =
        WireJson.hash(
            buildJsonObject {
                put("fingerprintVersion", "1")
                put("operationType", "world.create")
                put("targetId", "world-instances")
                put("body", WireJson.parse(rawRequest))
            }
                .toString()
        )

    override fun createWorld(rawRequest: String, key: String, authorization: String): WorldSession =
        decodeWorld(
            WireJson.parse(
                    transport.request(
                        DreamEchoRoutes.createWorldInstance.method,
                        DreamEchoRoutes.createWorldInstance.path(),
                        rawRequest,
                        authorization,
                        key,
                    )
                )
                .objectValue()
        )

    override fun inspectWorld(
        key: String,
        fingerprint: String,
        authorization: String,
    ): WorldSession? {
        val body = buildJsonObject {
            put("idempotencyKey", key)
            put("requestFingerprint", fingerprint)
        }
        val result =
            WireJson.parse(
                    transport.request(
                        DreamEchoRoutes.readWorldCreation.method,
                        DreamEchoRoutes.readWorldCreation.path(),
                        body.toString(),
                        authorization,
                    )
                )
                .objectValue()
        return when (result.text("kind")) {
            "located" -> {
                result.exact(setOf("kind", "idempotencyKey", "requestFingerprint", "result"))
                if (
                    result.text("idempotencyKey") != key ||
                        result.text("requestFingerprint") != fingerprint
                )
                    throw ProtocolViolation()
                decodeWorld(result.getValue("result").objectValue(), false)
            }
            "not_located" -> {
                result.exact(setOf("kind", "resultIsNoncommitProof"))
                if (result["resultIsNoncommitProof"] != JsonPrimitive(false))
                    throw ProtocolViolation()
                null
            }
            else -> throw ProtocolViolation()
        }
    }

    override fun quote(
        owner: Owner,
        world: WorldSession,
        text: String,
        key: String,
        authorization: String,
    ): QuoteOffer {
        val body = quoteRequest(world, text)
        val q =
            WireJson.parse(
                    transport.request(
                        DreamEchoRoutes.createActionQuote.method,
                        DreamEchoRoutes.createActionQuote.path(),
                        body,
                        authorization,
                        key,
                    )
                )
                .objectValue()
                .exact(
                    setOf(
                        "quoteId",
                        "principalId",
                        "actionFingerprint",
                        "priceVersion",
                        "creditUnits",
                        "issuedAt",
                        "expiresAt",
                        "reservesFunds",
                    )
                )
        return decodeQuote(q, owner, world, text, true)
    }

    fun quoteRequest(world: WorldSession, text: String) = buildJsonObject {
        put("action", quoteAction(world, text))
    }
        .toString()

    override fun quoteRequestFingerprint(world: WorldSession, text: String): String =
        WireJson.hash(
            buildJsonObject {
                put("fingerprintVersion", "1")
                put("operationType", "quote.create")
                put("targetId", world.branchId)
                putJsonObject("body") { put("action", quoteAction(world, text)) }
            }
                .toString()
        )

    override fun inspectQuote(
        owner: Owner,
        world: WorldSession,
        text: String,
        key: String,
        fingerprint: String,
        authorization: String,
    ): QuoteOffer? {
        if (fingerprint != quoteRequestFingerprint(world, text)) throw ProtocolViolation()
        val query = buildJsonObject {
            put("branchId", world.branchId)
            put("idempotencyKey", key)
            put("requestFingerprint", fingerprint)
        }
        val result =
            WireJson.parse(
                    transport.request(
                        DreamEchoRoutes.readActionQuote.method,
                        DreamEchoRoutes.readActionQuote.path(),
                        query.toString(),
                        authorization,
                    )
                )
                .objectValue()
        return when (result.text("kind")) {
            "not_located" -> {
                result.exact(setOf("kind", "resultIsNoncommitProof"))
                if (result["resultIsNoncommitProof"] != JsonPrimitive(false))
                    throw ProtocolViolation()
                null
            }
            "located" -> {
                result.exact(
                    setOf("kind", "branchId", "idempotencyKey", "requestFingerprint", "result")
                )
                if (
                    result.text("branchId") != world.branchId ||
                        result.text("idempotencyKey") != key ||
                        result.text("requestFingerprint") != fingerprint
                )
                    throw ProtocolViolation()
                decodeQuote(result.getValue("result").objectValue(), owner, world, text, false)
            }
            else -> throw ProtocolViolation()
        }
    }

    private fun decodeQuote(
        q: JsonObject,
        owner: Owner,
        world: WorldSession,
        text: String,
        requireFresh: Boolean,
    ): QuoteOffer {
        q.exact(
            setOf(
                "quoteId",
                "principalId",
                "actionFingerprint",
                "priceVersion",
                "creditUnits",
                "issuedAt",
                "expiresAt",
                "reservesFunds",
            )
        )
        val now = Instant.now()
        if (
            q.text("principalId") != owner.principalId ||
                q.text("actionFingerprint") != WireJson.hash(quoteAction(world, text).toString()) ||
                q["reservesFunds"] != JsonPrimitive(false) ||
                utc(q.text("issuedAt")) > now ||
                (requireFresh && utc(q.text("expiresAt")) <= now)
        )
            throw ProtocolViolation()
        return QuoteOffer(
            QuoteAcceptance(
                owner,
                world.branchId,
                world.revision,
                q.text("actionFingerprint"),
                q.text("quoteId"),
                q.text("creditUnits"),
                utc(q.text("expiresAt")).toEpochMilli(),
            ),
            q.text("priceVersion"),
        )
    }

    override fun turnBody(
        world: WorldSession,
        text: String,
        quote: QuoteOffer,
        clientMessageId: String,
    ) = buildJsonObject {
        put("clientMessageId", clientMessageId)
        put("expectedWorldRevision", world.revision)
        putJsonObject("priceAcceptance") {
            put("kind", "quote")
            put("acceptedQuoteId", quote.acceptance.quoteId)
        }
        putJsonObject("intent") {
            put("type", "say")
            put("text", text)
        }
        put("locale", "en-US")
    }
        .toString()

    override fun actionFingerprint(world: WorldSession, text: String) =
        WireJson.hash(quoteAction(world, text).toString())

    private fun quoteAction(world: WorldSession, text: String) = buildJsonObject {
        put("branchId", world.branchId)
        putJsonObject("intent") {
            put("type", "say")
            put("text", text)
        }
        put("expectedWorldRevision", world.revision)
    }

    override fun createTurn(request: OriginalTurn, authorization: String): AcceptedTurn {
        val p =
            WireJson.parse(
                    transport.request(
                        DreamEchoRoutes.createTurn.method,
                        DreamEchoRoutes.createTurn.path(mapOf("branchId" to request.branchId)),
                        request.canonicalBody,
                        authorization,
                        request.idempotencyKey,
                    )
                )
                .objectValue()
                .exact(
                    setOf(
                        "turnId",
                        "runId",
                        "status",
                        "acceptedWorldRevision",
                        "operationId",
                        "reservedCredits",
                        "eventsPath",
                    ),
                    setOf("quoteVersion"),
                )
        if (
            p.text("status") != "accepted" ||
                p.text("eventsPath") !=
                    DreamEchoRoutes.getRunEvents.path(mapOf("runId" to p.text("runId"))) ||
                !validCredits(p.text("reservedCredits"))
        )
            throw ProtocolViolation()
        p.counter("acceptedWorldRevision")
        return AcceptedTurn(p.text("operationId"), p.text("runId"), p.text("turnId"))
    }

    override fun recover(request: RecoveryQuery, authorization: String): Recovery {
        val query = buildJsonObject {
            put("kind", "idempotency_key")
            put("originalIdempotencyKey", request.idempotencyKey)
            put("operationType", "turn.create")
            put("targetId", request.branchId)
            put("payloadHash", request.payloadHash)
        }
        val result =
            WireJson.parse(
                    transport.request(
                        DreamEchoRoutes.queryOperationRecovery.method,
                        DreamEchoRoutes.queryOperationRecovery.path(),
                        query.toString(),
                        authorization,
                    )
                )
                .objectValue()
        if (result.text("kind") == "not_located") {
            result.exact(setOf("kind", "resultIsNoncommitProof"))
            if (result["resultIsNoncommitProof"] != JsonPrimitive(false)) throw ProtocolViolation()
            return Recovery.NotLocated
        }
        result.exact(setOf("kind", "operation", "status", "receipt"), setOf("runId"))
        if (result.text("kind") != "located") throw ProtocolViolation()
        val identity = decodeIdentity(result.getValue("operation"))
        if (
            identity.owner != request.owner ||
                identity.branchId != request.branchId ||
                identity.idempotencyKey != request.idempotencyKey ||
                identity.payloadHash != request.payloadHash
        )
            throw ProtocolViolation()
        val run = readRun(result.text("runId"), authorization)
        if (run.identity != identity) throw ProtocolViolation()
        return Recovery.Located(identity, run.accepted, run.terminal)
    }

    override fun readRun(runId: String, authorization: String): RunSnapshot {
        if (!validId(runId, "run")) throw ProtocolViolation()
        val p =
            WireJson.parse(
                    transport.request(
                        DreamEchoRoutes.getRun.method,
                        DreamEchoRoutes.getRun.path(mapOf("runId" to runId)),
                        null,
                        authorization,
                    )
                )
                .objectValue()
                .exact(
                    setOf(
                        "runId",
                        "turnId",
                        "commitKey",
                        "status",
                        "businessOutcome",
                        "commitStatus",
                        "deliveryStatus",
                        "planRevision",
                        "attempt",
                        "operation",
                        "worldRevision",
                        "createdAt",
                        "updatedAt",
                        "recovery",
                        "result",
                    )
                )
        val identity = decodeIdentity(p.getValue("operation"))
        val accepted = AcceptedTurn(identity.operationId, p.text("runId"), p.text("turnId"))
        if (accepted.runId != runId || !validId(p.text("commitKey"), "commit"))
            throw ProtocolViolation()
        p.counter("planRevision")
        p.counter("attempt")
        utc(p.text("createdAt"))
        utc(p.text("updatedAt"))
        val recovery =
            p.getValue("recovery")
                .objectValue()
                .exact(
                    setOf("mode", "deletionEpoch", "nextSequence", "snapshotRequired"),
                    setOf("cursor"),
                )
        val epoch = recovery.counter("deletionEpoch")
        recovery.counter("nextSequence")
        val result = p.getValue("result").objectValue()
        var proof: RunProof? = null
        var terminal: TerminalProof? = null
        when (result.text("kind")) {
            "pending" -> {
                result.exact(setOf("kind"))
                if (
                    p.text("businessOutcome") != "open" ||
                        p.text("status") !in setOf("accepted", "running", "reconciling")
                )
                    throw ProtocolViolation()
            }
            "committed" -> {
                result.exact(
                    setOf("kind", "receipt", "deliveryId", "presentationPlanId", "bodyAvailability")
                )
                val receipt = result.getValue("receipt").objectValue().exact(commitKeys)
                if (
                    p.text("status") != "committed" ||
                        p.text("businessOutcome") != "committed" ||
                        p.text("commitStatus") != "committed" ||
                        receipt.text("heldUnits") != "0"
                )
                    throw ProtocolViolation()
                verifyReceipt(receipt, identity, accepted, p.text("commitKey"))
                if (receipt.counter("worldRevisionAfter") != p.counter("worldRevision"))
                    throw ProtocolViolation()
                proof =
                    RunProof(
                        accepted.runId,
                        accepted.turnId,
                        p.counter("worldRevision"),
                        result.text("presentationPlanId"),
                        result.text("deliveryId"),
                        receipt.text("receiptId"),
                        receipt.text("sourceManifestHash"),
                        result.text("bodyAvailability"),
                        epoch,
                    )
                val deliveries =
                    receipt.getValue("resultRefs") as? JsonArray ?: throw ProtocolViolation()
                if (
                    deliveries.none { delivery ->
                        delivery is JsonPrimitive &&
                            delivery.isString &&
                            delivery.content == proof.deliveryId
                    }
                )
                    throw ProtocolViolation()
                terminal =
                    TerminalProof("committed", proof.receiptId, WireJson.hash(receipt.toString()))
            }
            "aborted" -> {
                result.exact(setOf("kind", "receipt"))
                val receipt = result.getValue("receipt").objectValue().exact(abortKeys)
                if (
                    p.text("businessOutcome") != "aborted" ||
                        p.text("commitStatus") != "known_rolled_back" ||
                        receipt.text("runId") != accepted.runId ||
                        receipt.text("turnId") != accepted.turnId ||
                        receipt.text("commitKey") != p.text("commitKey") ||
                        receipt.text("inputFingerprint") != identity.payloadHash ||
                        receipt["branchReleased"] != JsonPrimitive(true) ||
                        receipt.text("heldUnits") != "0" ||
                        receipt.text("capturedUnits") != "0" ||
                        !validCredits(receipt.text("releasedUnits"))
                )
                    throw ProtocolViolation()
                utc(receipt.text("abortedAt"))
                terminal =
                    TerminalProof(
                        "aborted",
                        receipt.text("abortDecisionId"),
                        WireJson.hash(receipt.toString()),
                    )
            }
            else -> throw ProtocolViolation()
        }
        return RunSnapshot(
            identity,
            accepted,
            p.counter("worldRevision"),
            p.text("status"),
            terminal,
            proof,
        )
    }

    override fun presentation(proof: RunProof, authorization: String): Pair<String, String>? {
        if (proof.bodyAvailability != "available") return null
        val query = buildJsonObject {
            put("runId", proof.runId)
            put("clientCapabilities", NativeCapabilities.json())
        }
        val result =
            WireJson.parse(
                    transport.request(
                        DreamEchoRoutes.dreamechoReadPresentation.method,
                        DreamEchoRoutes.dreamechoReadPresentation.path(),
                        query.toString(),
                        authorization,
                    )
                )
                .objectValue()
        return when (result.text("kind")) {
            "ready" -> {
                result.exact(setOf("kind", "plan", "admission"))
                result.getValue("plan").toString() to result.getValue("admission").toString()
            }
            "unavailable",
            "upgrade_required" -> null
            else -> throw ProtocolViolation()
        }
    }

    private fun decodeWorld(p: JsonObject, requireFreshAdmission: Boolean = true): WorldSession {
        p.exact(setOf("instance", "compatibility"))
        val admission = p.getValue("compatibility").objectValue()
        if (
            admission.text("status") !in setOf("admitted", "admitted_with_fallback") ||
                admission.text("clientKind") != "native" ||
                admission.text("protocolVersion") != "1" ||
                admission.text("presentationSchemaVersion") != "1" ||
                admission.text("selectedRenderer") != "static_2d" ||
                admission.text("capabilitiesHash") !=
                    WireJson.hash(NativeCapabilities.json().toString()) ||
                admission.text("approvedFallbackSemanticIdentity") !=
                    NativeCapabilities.semanticIdentity ||
                (requireFreshAdmission && utc(admission.text("expiresAt")) <= Instant.now())
        )
            throw ProtocolViolation("Native reader requires a current matching admission")
        val w =
            p.getValue("instance")
                .objectValue()
                .exact(
                    setOf("instanceId", "contentVersion", "rootBranchId", "revision", "createdAt")
                )
        utc(w.text("createdAt"))
        return WorldSession(
            w.text("instanceId"),
            w.text("rootBranchId"),
            w.counter("revision"),
            w.text("contentVersion"),
        )
    }

    private fun decodeIdentity(raw: JsonElement): OriginalIdentity {
        val i =
            raw.objectValue()
                .exact(
                    setOf(
                        "operationId",
                        "operationType",
                        "idempotencyKey",
                        "ownerPrincipalId",
                        "sessionEpoch",
                        "targetId",
                        "payloadHash",
                    )
                )
        if (
            i.text("operationType") != "turn.create" ||
                !validId(i.text("operationId"), "operation") ||
                !validId(i.text("targetId"), "branch") ||
                !validHash(i.text("payloadHash"))
        )
            throw ProtocolViolation()
        return OriginalIdentity(
            Owner(i.text("ownerPrincipalId"), i.counter("sessionEpoch")),
            i.text("targetId"),
            i.text("idempotencyKey"),
            i.text("payloadHash"),
            i.text("operationId"),
        )
    }

    private fun verifyReceipt(r: JsonObject, i: OriginalIdentity, a: AcceptedTurn, key: String) {
        if (
            r.text("runId") != a.runId ||
                r.text("turnId") != a.turnId ||
                r.text("commitKey") != key ||
                r.text("inputFingerprint") != i.payloadHash ||
                !validId(r.text("receiptId"), "receipt") ||
                !validId(r.text("commitAttemptId"), "commitattempt") ||
                !validId(r.text("userSettlementId"), "settlement") ||
                !validHash(r.text("proposalDigest")) ||
                !validHash(r.text("sourceManifestHash")) ||
                !validCredits(r.text("capturedUnits")) ||
                !validCredits(r.text("releasedUnits"))
        )
            throw ProtocolViolation()
        r.counter("authorityGeneration")
        utc(r.text("committedAt"))
    }

    override fun close() = transport.close()

    companion object {
        private val commitKeys =
            setOf(
                "receiptId",
                "commitKey",
                "turnId",
                "runId",
                "inputFingerprint",
                "proposalDigest",
                "commitAttemptId",
                "authorityGeneration",
                "worldRevisionAfter",
                "userSettlementId",
                "capturedUnits",
                "releasedUnits",
                "heldUnits",
                "resultRefs",
                "eventRefs",
                "sourceManifestHash",
                "committedAt",
            )
        private val abortKeys =
            setOf(
                "abortDecisionId",
                "turnId",
                "runId",
                "commitKey",
                "inputFingerprint",
                "reason",
                "releaseOperationId",
                "closedFence",
                "controlVersion",
                "branchReleased",
                "capturedUnits",
                "releasedUnits",
                "heldUnits",
                "abortedAt",
            )

        private fun validCredits(s: String) = Regex("^(0|[1-9][0-9]{0,17})$").matches(s)

        private fun utc(s: String): Instant {
            if (
                !Regex("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\\.[0-9]{1,9})?Z$")
                    .matches(s)
            )
                throw ProtocolViolation()
            return try {
                Instant.parse(s)
            } catch (_: Exception) {
                throw ProtocolViolation()
            }
        }
    }
}
