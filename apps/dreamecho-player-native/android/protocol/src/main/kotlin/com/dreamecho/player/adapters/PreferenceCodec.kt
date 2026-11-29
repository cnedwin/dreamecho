package com.dreamecho.player.adapters

import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import java.time.Instant
import kotlinx.serialization.json.*

/**
 * Deliberately narrow account-address reader. No general profile or story projections are admitted.
 */
class PreferenceCodec {
    fun sourceHash(text: String): String {
        if (!validAddress(text)) throw ProtocolViolation()
        return WireJson.hashUtf8(text)
    }

    fun prepare(
        owner: Owner,
        current: CurrentPreference,
        text: String,
        correction: Boolean,
        key: String,
    ): OriginalPreference {
        if (
            owner != current.owner ||
                !validAddress(text) ||
                key.length !in 8..128 ||
                key.any { letter -> letter.code !in 33..126 }
        )
            throw ProtocolViolation()
        val previous = current.address
        if (
            current.availability !in setOf("available", "not_initialized", "cleared") ||
                current.availability == "available" && previous == null ||
                correction && previous == null ||
                current.revision == 9007199254740991L
        )
            throw ProtocolViolation()
        val body = buildJsonObject {
            if (correction) {
                put("factId", previous!!.factId)
                put("expectedProfileRevision", current.revision)
                putJsonObject("replacementValue") {
                    put("kind", "text")
                    put("text", text)
                }
                put("reason", "outdated")
            } else {
                put("facet", "address")
                putJsonObject("value") {
                    put("kind", "text")
                    put("text", text)
                }
                put("expectedProfileRevision", current.revision)
            }
        }
        val kind =
            if (correction) "dreamecho.profile.explicit_preference.correct.v1"
            else "dreamecho.profile.explicit_preference.set.v1"
        val fp =
            WireJson.hash(
                buildJsonObject {
                    put("kind", kind)
                    put("request", body)
                }
                    .toString()
            )
        return OriginalPreference(
            owner,
            if (correction) "profile.correct" else "profile.preference.set",
            key,
            fp,
            current.revision,
            previous?.factId,
            previous?.source,
            sourceHash(text),
            WireJson.canonical(body.toString()),
        )
    }

    fun prepareForget(owner: Owner, current: CurrentPreference, key: String): OriginalPreference {
        if (
            owner != current.owner ||
                current.availability != "available" ||
                current.revision == 9007199254740991L ||
                key.length !in 8..128 ||
                key.any { letter -> letter.code !in 33..126 }
        )
            throw ProtocolViolation()
        val address = current.address ?: throw ProtocolViolation()
        val body = buildJsonObject {
            put("factId", address.factId)
            put("expectedProfileRevision", current.revision)
            put("reason", "user_requested")
        }
        val fp =
            WireJson.hash(
                buildJsonObject {
                    put("kind", "dreamecho.profile.explicit_preference.forget.v1")
                    put("request", body)
                }
                    .toString()
            )
        return OriginalPreference(
            owner,
            "profile.preference.forget",
            key,
            fp,
            current.revision,
            address.factId,
            address.source,
            address.source.contentHash,
            WireJson.canonical(body.toString()),
        )
    }

    fun current(raw: String, owner: Owner): CurrentPreference {
        val p =
            WireJson.parse(raw)
                .objectValue()
                .exact(
                    setOf(
                        "availability",
                        "views",
                        "profileRevision",
                        "watermark",
                        "governanceRevision",
                    )
                )
        val revision = p.counter("profileRevision")
        val gov = governance(p.getValue("governanceRevision"))
        val watermark = p.getValue("watermark").objectValue()
        val (sequence, cutoff) = watermark(watermark, revision, gov)
        val views = array(p, "views")
        when (p.text("availability")) {
            "not_initialized" -> {
                check(
                    revision == 0L &&
                        sequence == 0L &&
                        gov.values().all { value -> value == 0L } &&
                        views.isEmpty()
                )
                return CurrentPreference(owner, null, null, 0, 0, gov, cutoff, null)
            }
            "available",
            "cleared" ->
                check(
                    revision > 0 &&
                        sequence in 1..revision &&
                        views.size == 1 &&
                        gov.scopeRevision == revision &&
                        gov.sourceEpoch == revision &&
                        gov.deletionEpoch ==
                            sequence - (if (p.text("availability") == "available") 1 else 0) &&
                        gov.suppressionEpoch == gov.deletionEpoch &&
                        (if (p.text("availability") == "available")
                            revision - sequence in 0..sequence - 1
                        else revision - sequence in 1..sequence) &&
                        gov.purposeControlRevision == 0L &&
                        gov.permissionRevision == 0L
                )
            else -> throw ProtocolViolation()
        }
        val view =
            views
                .single()
                .objectValue()
                .exact(
                    setOf(
                        "kind",
                        "profileId",
                        "tenantId",
                        "principalId",
                        "profileRevision",
                        "facts",
                        "sourceManifest",
                        "watermark",
                        "governanceRevision",
                    )
                )
        val tenant = view.text("tenantId")
        val profile = view.text("profileId")
        check(
            validId(tenant, "tenant") &&
                validId(profile, "profile") &&
                view.text("kind") == "user_preference" &&
                view.text("principalId") == owner.principalId &&
                view.counter("profileRevision") == revision &&
                view.getValue("governanceRevision") == p.getValue("governanceRevision") &&
                view.getValue("watermark") == watermark
        )
        val facts = array(view, "facts")
        if (p.text("availability") == "cleared") {
            check(facts.isEmpty())
            val manifest =
                view
                    .getValue("sourceManifest")
                    .objectValue()
                    .exact(setOf("manifestHash", "sources", "governanceRevision"))
            check(
                array(manifest, "sources").isEmpty() &&
                    governance(manifest.getValue("governanceRevision")) == gov
            )
            check(
                manifest.text("manifestHash") ==
                    WireJson.hash(
                        buildJsonObject {
                            put("sources", manifest.getValue("sources"))
                            put("governanceRevision", manifest.getValue("governanceRevision"))
                        }
                            .toString()
                    )
            )
            return CurrentPreference(
                owner,
                tenant,
                profile,
                revision,
                sequence,
                gov,
                cutoff,
                null,
                "cleared",
            )
        }
        check(facts.size == 1)
        val fact =
            facts
                .single()
                .objectValue()
                .exact(
                    setOf(
                        "factId",
                        "subjectKind",
                        "subjectId",
                        "scope",
                        "facet",
                        "value",
                        "evidenceStatus",
                        "sourceRefs",
                        "sourceRevision",
                        "validPeriod",
                        "recordedAt",
                        "purpose",
                        "visibility",
                        "supportingEvidence",
                        "counterEvidence",
                        "revision",
                        "deletionEpoch",
                        "lifecycle",
                        "governanceRevision",
                    )
                )
        val factId = fact.text("factId")
        val text = value(fact.getValue("value"))
        val recorded = timestamp(fact.text("recordedAt"))
        check(
            validId(factId, "fact") &&
                fact.text("subjectKind") == "real_user" &&
                fact.text("subjectId") == owner.principalId &&
                fact.text("facet") == "address" &&
                fact.text("evidenceStatus") == "explicit" &&
                fact.counter("sourceRevision") == 1L &&
                fact.text("purpose") == "profile_personalization" &&
                fact.counter("revision") == 1L &&
                fact.text("lifecycle") == "active" &&
                fact.counter("deletionEpoch") == gov.deletionEpoch &&
                governance(fact.getValue("governanceRevision")) == gov &&
                array(fact, "supportingEvidence").isEmpty() &&
                array(fact, "counterEvidence").isEmpty()
        )
        val period = fact.getValue("validPeriod").objectValue().exact(setOf("startsAt"))
        check(timestamp(period.text("startsAt")) == recorded)
        val scope =
            fact
                .getValue("scope")
                .objectValue()
                .exact(
                    setOf(
                        "kind",
                        "tenantId",
                        "principalId",
                        "purpose",
                        "permissions",
                        "governanceRevision",
                    )
                )
        check(
            scope.text("kind") == "principal" &&
                scope.text("tenantId") == tenant &&
                scope.text("principalId") == owner.principalId &&
                scope.text("purpose") == "profile_personalization" &&
                governance(scope.getValue("governanceRevision")) == gov &&
                array(scope, "permissions")
                    .map { entry -> primitiveText(entry) }
                    .let { permissions ->
                        permissions.size == 2 &&
                            permissions.toSet() == setOf("metadata.read", "private_body.read")
                    }
        )
        val audience =
            fact
                .getValue("visibility")
                .objectValue()
                .exact(setOf("kind", "tenantId", "principalId", "audienceRevision"))
        check(
            audience.text("kind") == "principal_only" &&
                audience.text("tenantId") == tenant &&
                audience.text("principalId") == owner.principalId &&
                audience.counter("audienceRevision") == revision
        )
        val sources = array(fact, "sourceRefs")
        check(sources.size == 1)
        val source = sourceRef(sources.single())
        check(source.governance == gov && source.contentHash == sourceHash(text))
        val manifest =
            view
                .getValue("sourceManifest")
                .objectValue()
                .exact(setOf("manifestHash", "sources", "governanceRevision"))
        check(
            manifest.getValue("sources") == JsonArray(sources) &&
                governance(manifest.getValue("governanceRevision")) == gov
        )
        val mh = buildJsonObject {
            put("sources", manifest.getValue("sources"))
            put("governanceRevision", manifest.getValue("governanceRevision"))
        }
        check(manifest.text("manifestHash") == WireJson.hash(mh.toString()))
        check(recorded == cutoff)
        return CurrentPreference(
            owner,
            tenant,
            profile,
            revision,
            sequence,
            gov,
            cutoff,
            AddressPreference(factId, source, text, recorded),
        )
    }

    fun receipt(raw: String, original: OriginalPreference): PreferenceReceipt {
        if (original.operationType !in setOf("profile.preference.set", "profile.correct"))
            throw ProtocolViolation()
        val p =
            WireJson.parse(raw)
                .objectValue()
                .exact(
                    setOf(
                        "operationId",
                        "operationType",
                        "targetId",
                        "idempotencyKey",
                        "requestFingerprint",
                        "previousProfileRevision",
                        "profileRevision",
                        "factId",
                        "sourceId",
                        "sourceRevision",
                        "supersededFactIds",
                        "suppressionIds",
                        "createdAt",
                    )
                )
        val superseded = array(p, "supersededFactIds").map { entry -> primitiveText(entry) }
        val suppressions = array(p, "suppressionIds").map { entry -> primitiveText(entry) }
        val expectedSuperseded: List<String> =
            original.previousFactId?.let { id -> listOf(id) } ?: emptyList()
        check(
            p.text("operationType") == original.operationType &&
                p.text("targetId") == "current-user-preferences" &&
                p.text("idempotencyKey") == original.key &&
                p.text("requestFingerprint") == original.fingerprint &&
                p.counter("previousProfileRevision") == original.expectedRevision &&
                p.counter("profileRevision") == original.expectedRevision + 1 &&
                p.counter("sourceRevision") == 1L &&
                validId(p.text("operationId"), "operation") &&
                validId(p.text("factId"), "fact") &&
                validId(p.text("sourceId"), "source") &&
                superseded == expectedSuperseded &&
                suppressions.size == superseded.size &&
                suppressions.all { entry -> validId(entry, "suppression") } &&
                (original.previousFactId == null || p.text("factId") != original.previousFactId) &&
                (original.previousSource == null ||
                    p.text("sourceId") != original.previousSource.sourceId)
        )
        return PreferenceReceipt(
            p.text("operationId"),
            p.text("operationType"),
            original.key,
            original.fingerprint,
            original.expectedRevision,
            p.counter("profileRevision"),
            p.text("factId"),
            p.text("sourceId"),
            superseded,
            suppressions,
            timestamp(p.text("createdAt")),
        )
    }

    fun commandReceipt(raw: String, original: OriginalPreference): PreferenceCommandReceipt {
        if (original.operationType != "profile.preference.forget") return receipt(raw, original)
        val p =
            WireJson.parse(raw)
                .objectValue()
                .exact(
                    setOf(
                        "operationId",
                        "operationType",
                        "targetId",
                        "idempotencyKey",
                        "requestFingerprint",
                        "previousProfileRevision",
                        "profileRevision",
                        "erasedFactId",
                        "erasedSourceId",
                        "erasedSourceRevision",
                        "suppressionId",
                        "createdAt",
                    )
                )
        check(
            p.text("operationType") == original.operationType &&
                p.text("targetId") == "current-user-preferences" &&
                p.text("idempotencyKey") == original.key &&
                p.text("requestFingerprint") == original.fingerprint &&
                p.counter("previousProfileRevision") == original.expectedRevision &&
                p.counter("profileRevision") == original.expectedRevision + 1 &&
                p.counter("erasedSourceRevision") == 1L &&
                validId(p.text("operationId"), "operation") &&
                validId(p.text("suppressionId"), "suppression") &&
                p.text("erasedFactId") == original.previousFactId &&
                p.text("erasedSourceId") == original.previousSource?.sourceId
        )
        return PreferenceForgetReceipt(
            p.text("operationId"),
            original.operationType,
            original.key,
            original.fingerprint,
            original.expectedRevision,
            p.counter("profileRevision"),
            p.text("erasedFactId"),
            p.text("erasedSourceId"),
            p.text("suppressionId"),
            timestamp(p.text("createdAt")),
        )
    }

    fun recovered(raw: String, original: OriginalPreference): PreferenceCommandReceipt? {
        val p = WireJson.parse(raw).objectValue()
        return when (p.text("kind")) {
            "not_located" -> {
                p.exact(setOf("kind", "resultIsNoncommitProof"))
                check(p["resultIsNoncommitProof"] == JsonPrimitive(false))
                null
            }
            "located" -> {
                p.exact(setOf("kind", "receipt"))
                commandReceipt(p.getValue("receipt").toString(), original)
            }
            else -> throw ProtocolViolation()
        }
    }

    fun source(raw: String, expected: AddressPreference): AddressSource? {
        val p = WireJson.parse(raw).objectValue()
        return when (p.text("kind")) {
            "unavailable" -> {
                p.exact(setOf("kind", "reason", "factId", "sourceId"))
                check(
                    p.text("reason") == "not_available" &&
                        p.text("factId") == expected.factId &&
                        p.text("sourceId") == expected.source.sourceId
                )
                null
            }
            "available" -> {
                p.exact(
                    setOf("kind", "factId", "source", "sourceKind", "recordedAt", "facet", "value")
                )
                val text = value(p.getValue("value"))
                val recorded = timestamp(p.text("recordedAt"))
                check(
                    p.text("factId") == expected.factId &&
                        sourceRef(p.getValue("source")) == expected.source &&
                        p.text("sourceKind") == "explicit_setting" &&
                        p.text("facet") == "address" &&
                        text == expected.text &&
                        sourceHash(text) == expected.source.contentHash &&
                        recorded == expected.recordedAt
                )
                AddressSource(expected.factId, expected.source, text, recorded)
            }
            else -> throw ProtocolViolation()
        }
    }

    fun sourceQuery(address: AddressPreference) = buildJsonObject {
        put("factId", address.factId)
        put("source", sourceJson(address.source))
    }
        .toString()

    private fun sourceJson(source: AccountSourceRef) = buildJsonObject {
        put("sourceId", source.sourceId)
        put("sourceRevision", source.sourceRevision)
        put("contentHash", source.contentHash)
        put("governanceRevision", governanceJson(source.governance))
    }

    private fun governanceJson(g: AccountGovernance) = buildJsonObject {
        put("scopeRevision", g.scopeRevision)
        put("sourceEpoch", g.sourceEpoch)
        put("deletionEpoch", g.deletionEpoch)
        put("suppressionEpoch", g.suppressionEpoch)
        put("purposeControlRevision", g.purposeControlRevision)
        put("permissionRevision", g.permissionRevision)
    }

    private fun sourceRef(raw: JsonElement): AccountSourceRef {
        val p =
            raw.objectValue()
                .exact(setOf("sourceId", "sourceRevision", "contentHash", "governanceRevision"))
        return AccountSourceRef(
            p.text("sourceId"),
            p.counter("sourceRevision"),
            p.text("contentHash"),
            governance(p.getValue("governanceRevision")),
        )
    }

    private fun governance(raw: JsonElement): AccountGovernance {
        val p =
            raw.objectValue()
                .exact(
                    setOf(
                        "scopeRevision",
                        "sourceEpoch",
                        "deletionEpoch",
                        "suppressionEpoch",
                        "purposeControlRevision",
                        "permissionRevision",
                    )
                )
        return AccountGovernance(
            p.counter("scopeRevision"),
            p.counter("sourceEpoch"),
            p.counter("deletionEpoch"),
            p.counter("suppressionEpoch"),
            p.counter("purposeControlRevision"),
            p.counter("permissionRevision"),
        )
    }

    private fun watermark(
        p: JsonObject,
        revision: Long,
        gov: AccountGovernance,
    ): Pair<Long, String> {
        p.exact(setOf("sourceSequence", "profileRevision", "governanceRevision", "cutoffAt"))
        check(
            p.counter("profileRevision") == revision &&
                governance(p.getValue("governanceRevision")) == gov
        )
        return p.counter("sourceSequence") to timestamp(p.text("cutoffAt"))
    }

    private fun value(raw: JsonElement): String {
        val p = raw.objectValue().exact(setOf("kind", "text"))
        val text = p.text("text")
        check(p.text("kind") == "text" && validAddress(text))
        return text
    }

    private fun primitiveText(p: JsonElement): String {
        if (p !is JsonPrimitive || !p.isString) throw ProtocolViolation()
        return p.content
    }

    private fun array(p: JsonObject, key: String): List<JsonElement> =
        (p[key] as? JsonArray)?.toList() ?: throw ProtocolViolation()

    private fun timestamp(raw: String): String {
        check(
            Regex("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\\.[0-9]{1,9})?Z$")
                .matches(raw)
        )
        try {
            Instant.parse(raw)
        } catch (_: Exception) {
            throw ProtocolViolation()
        }
        return raw
    }

    private fun check(value: Boolean) {
        if (!value) throw ProtocolViolation()
    }
}
