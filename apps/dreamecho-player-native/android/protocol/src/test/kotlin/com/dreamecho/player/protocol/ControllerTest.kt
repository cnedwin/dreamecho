package com.dreamecho.player.protocol

import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import com.dreamecho.player.ports.PlayerPort
import java.io.File
import java.time.Instant
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

class ControllerTest {
    @Test
    fun deniedStoryResourceHidesQuoteAndBlocksReadsWithoutDroppingAccountIdentity() {
        val port = Port()
        val app = controller(port)
        app.enterWorld()
        app.requestQuote("private frozen line")
        assertNotNull(app.view().quote)
        app.denyResource()
        assertTrue(app.view().connected)
        assertFalse(app.view().resourceAuthorized)
        assertNull(app.view().quote)
        assertNull(app.view().cue)
        assertThrows(ProtocolViolation::class.java) { app.confirmationText() }
        assertThrows(ProtocolViolation::class.java) { app.refresh() }
        assertThrows(ProtocolViolation::class.java) { app.requestQuote("new input") }
        assertEquals(1, port.quoteWrites)
    }

    @Test
    fun cachedDialogueExpiresWithoutAWorkerReadOrNextTap() {
        val current = java.util.concurrent.atomic.AtomicReference(Instant.now())
        val vault = SessionVault()
        vault.switch(Credentials(owner.principalId, owner.sessionEpoch, "synthetic"))
        val root = File(System.getProperty("dreamecho.repository"))
        val plan =
            WireJson.parse(
                    root.resolve("contracts/examples/accepted/PresentationPlan.json").readText()
                )
                .objectValue()
                .toMutableMap()
        val manifest = plan.getValue("sourceManifest").jsonObject.toMutableMap()
        manifest.remove("manifestHash")
        val mh = WireJson.hash(JsonObject(manifest).toString())
        manifest["manifestHash"] = JsonPrimitive(mh)
        plan["sourceManifest"] = JsonObject(manifest)
        plan["worldRevision"] = JsonPrimitive(1)
        val requirements = plan.getValue("compatibilityRequirements").jsonObject.toMutableMap()
        requirements["approvedFallbackSemanticIdentity"] =
            JsonPrimitive(NativeCapabilities.semanticIdentity)
        requirements["requiredCueKinds"] = buildJsonArray {
            add("scene")
            add("dialogue")
        }
        plan["compatibilityRequirements"] = JsonObject(requirements)
        val dialogue = buildJsonObject {
            put("cueId", id("cue", '1'))
            put("sequence", 1)
            put("startOffsetMs", 0)
            put("durationMs", 0)
            put("type", "dialogue")
            put("speakerCharacterId", id("character"))
            put("approvedText", "private cached line")
            put("observationId", id("observation"))
            put("audience", plan.getValue("audience"))
        }
        plan["orderedCues"] = JsonArray(plan.getValue("orderedCues").jsonArray + dialogue)
        val admission = buildJsonObject {
            put("admissionId", id("request"))
            put("protocolVersion", "1")
            put("presentationSchemaVersion", "1")
            put("clientKind", "native")
            put("status", "admitted")
            put("selectedRenderer", "static_2d")
            put("fallbacks", JsonArray(emptyList()))
            put("capabilitiesHash", WireJson.hash(NativeCapabilities.json().toString()))
            put("expiresAt", current.get().plusMillis(500).toString())
            put("requirementsHash", WireJson.hash(JsonObject(requirements).toString()))
            put("admittedMinReaderProtocol", "1")
            put("decisionSemantics", "core_validated_idempotent_v1")
            put("selectedCueKinds", requirements.getValue("requiredCueKinds"))
            put("approvedFallbackSemanticIdentity", NativeCapabilities.semanticIdentity)
        }
        var originalRequest: OriginalTurn? = null
        var reads = 0
        val accepted = AcceptedTurn(id("operation"), id("run"), id("turn"))
        val terminal = TerminalProof("committed", id("receipt"), hash)
        fun identity(): OriginalIdentity {
            val r = originalRequest ?: throw ProtocolViolation()
            return OriginalIdentity(
                r.owner,
                r.branchId,
                r.idempotencyKey,
                r.payloadHash,
                accepted.operationId,
            )
        }
        val port =
            object : Port() {
                override fun createTurn(
                    request: OriginalTurn,
                    authorization: String,
                ): AcceptedTurn {
                    originalRequest = request
                    return accepted
                }

                override fun readRun(runId: String, authorization: String): RunSnapshot {
                    reads++
                    return RunSnapshot(
                        identity(),
                        accepted,
                        1,
                        "committed",
                        terminal,
                        RunProof(
                            accepted.runId,
                            accepted.turnId,
                            1,
                            id("plan"),
                            id("delivery"),
                            id("receipt"),
                            mh,
                            "available",
                            0,
                        ),
                    )
                }

                override fun recover(request: RecoveryQuery, authorization: String) =
                    Recovery.Located(identity(), accepted, terminal)

                override fun presentation(proof: RunProof, authorization: String) =
                    JsonObject(plan).toString() to admission.toString()
            }
        val app = PlayerController(vault, port, hash) { current.get() }
        app.enterWorld()
        app.requestQuote("line")
        app.confirmQuote()
        app.refresh()
        app.advance()
        assertEquals("private cached line", (app.view().cue as DisplayCue.Dialogue).text)
        assertEquals(app.view().cue, app.view().stage?.dialogue)
        assertNotNull(app.view().stage)
        current.set(current.get().plusSeconds(1))
        assertNull(app.view().cue)
        assertNull(app.view().stage)
        assertEquals(1, reads)
    }

    @Test
    fun responsePassingAnOldCheckCannotReinstallStateAfterSwitch() {
        val vault = SessionVault()
        vault.switch(Credentials(owner.principalId, 1, "synthetic"))
        val arm = java.util.concurrent.atomic.AtomicBoolean(false)
        val raced =
            object : SessionAccess by vault {
                override fun requireCurrent(value: SessionBinding) {
                    vault.requireCurrent(value)
                    if (arm.compareAndSet(true, false))
                        vault.switch(Credentials(id("principal", '1'), 1, "other"))
                }
            }
        val port =
            object : Port() {
                override fun createWorld(
                    rawRequest: String,
                    key: String,
                    authorization: String,
                ): WorldSession {
                    arm.set(true)
                    return world
                }
            }
        val app = PlayerController(raced, port, hash)
        app.enterWorld()
        assertFalse(app.view().connected)
        assertNull(app.view().world)
        assertNull(app.view().cue)
    }

    private fun id(kind: String, c: Char = '0') = "de_${kind}_" + c.toString().repeat(26)

    private val hash = "sha256:" + "a".repeat(64)
    private val world = WorldSession(id("instance"), id("branch"), 0, hash)
    private val owner = Owner(id("principal"), 1)

    private open inner class Port : PlayerPort {
        var worldWrites = 0
        var quoteWrites = 0
        var worldReads = 0
        var quoteReads = 0
        var worldLost = false
        var quoteLost = false
        var locatedWorld: WorldSession? = null
        var locatedQuote: QuoteOffer? = null

        override fun worldRequest(contentVersion: String) = "{}"

        override fun worldFingerprint(rawRequest: String) = hash

        override fun createWorld(
            rawRequest: String,
            key: String,
            authorization: String,
        ): WorldSession {
            worldWrites++
            if (worldLost) throw java.io.IOException("lost ACK")
            return world
        }

        override fun inspectWorld(
            key: String,
            fingerprint: String,
            authorization: String,
        ): WorldSession? {
            worldReads++
            return locatedWorld
        }

        override fun quote(
            owner: Owner,
            world: WorldSession,
            text: String,
            key: String,
            authorization: String,
        ): QuoteOffer {
            quoteWrites++
            if (quoteLost) throw java.io.IOException("lost quote ACK")
            return offer(owner)
        }

        override fun quoteRequestFingerprint(world: WorldSession, text: String) = hash

        override fun inspectQuote(
            owner: Owner,
            world: WorldSession,
            text: String,
            key: String,
            fingerprint: String,
            authorization: String,
        ): QuoteOffer? {
            quoteReads++
            return locatedQuote
        }

        override fun turnBody(
            world: WorldSession,
            text: String,
            quote: QuoteOffer,
            clientMessageId: String,
        ) = "{}"

        override fun actionFingerprint(world: WorldSession, text: String) = hash

        override fun readRun(runId: String, authorization: String): RunSnapshot =
            throw ProtocolViolation()

        override fun presentation(proof: RunProof, authorization: String): Pair<String, String>? =
            throw ProtocolViolation()

        override fun createTurn(request: OriginalTurn, authorization: String) =
            AcceptedTurn(id("operation"), id("run"), id("turn"))

        override fun recover(request: RecoveryQuery, authorization: String): Recovery =
            Recovery.NotLocated

        override fun close() {}
    }

    private fun offer(o: Owner = owner, expires: Long = System.currentTimeMillis() + 60000) =
        QuoteOffer(
            QuoteAcceptance(o, world.branchId, world.revision, hash, id("quote"), "1", expires),
            hash,
        )

    private fun controller(port: Port): PlayerController {
        val vault = SessionVault()
        vault.switch(Credentials(owner.principalId, owner.sessionEpoch, "synthetic"))
        return PlayerController(vault, port, hash)
    }

    @Test
    fun unknownWorldAdmitsOnlyReadQueriesUntilOriginalReceiptArrives() {
        val port = Port().apply { worldLost = true }
        val app = controller(port)
        app.enterWorld()
        assertTrue(app.view().worldCreationPending)
        assertThrows(ProtocolViolation::class.java) { app.enterWorld() }
        app.inspect()
        assertNull(app.view().world)
        assertEquals(1, port.worldWrites)
        port.locatedWorld = world
        app.inspect()
        assertEquals(world, app.view().world)
        assertFalse(app.view().worldCreationPending)
        assertEquals(2, port.worldReads)
        assertEquals(1, port.worldWrites)
    }

    @Test
    fun unknownQuoteCannotMintAnotherKeyAndExpiredReceiptDoesNotConfirm() {
        val port = Port().apply { quoteLost = true }
        val app = controller(port)
        app.enterWorld()
        assertThrows(java.io.IOException::class.java) { app.requestQuote("original private line") }
        assertThrows(ProtocolViolation::class.java) { app.requestQuote("changed line") }
        app.inspect()
        assertTrue(app.view().quoteCreationPending)
        port.locatedQuote = offer(expires = 1)
        app.inspect()
        assertFalse(app.view().quoteCreationPending)
        assertNull(app.view().quote)
        assertEquals(1, port.quoteWrites)
        assertThrows(ProtocolViolation::class.java) { app.confirmQuote() }
    }

    @Test
    fun recoveredQuoteFromOtherOwnerIsRejectedWithoutChangingOriginal() {
        val port = Port().apply { quoteLost = true }
        val app = controller(port)
        app.enterWorld()
        assertThrows(java.io.IOException::class.java) { app.requestQuote("private") }
        port.locatedQuote = offer(Owner(id("principal", '1'), 1))
        assertThrows(ProtocolViolation::class.java) { app.inspect() }
        assertTrue(app.view().quoteCreationPending)
        assertNull(app.view().quote)
    }

    @Test
    fun quoteConfirmationUsesFrozenTextEvenIfEditorChanges() {
        val port = Port()
        val app = controller(port)
        app.enterWorld()
        app.requestQuote("original line")
        assertEquals("original line", app.confirmationText())
        app.confirmQuote()
        assertEquals(OperationState.ACCEPTED, app.view().operation?.state)
        assertNull(app.view().quote)
        assertThrows(ProtocolViolation::class.java) { app.confirmationText() }
    }
}
