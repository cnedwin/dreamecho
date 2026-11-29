package com.dreamecho.player.application

import com.dreamecho.player.domain.*
import java.time.Instant
import kotlinx.serialization.json.*

/** Display-only interpreter; this type has no network or world mutation port. */
class PresentationSession(
    initial: RunProof,
    private val instanceId: String,
    private val branchId: String,
    private val expectedContentVersion: String,
) {
    private var proof = initial
    private var cues: List<AdmittedStageCue> = emptyList()
    private var projection: StaticStageProjection? = null
    private var roster: List<String> = emptyList()
    private var disposed = false
    private var position = 0
    private var leaseExpiresAt: Instant? = null

    @Synchronized fun leaseDeadlineMillis() = leaseExpiresAt?.toEpochMilli()

    @Synchronized fun cueCount() = cues.size

    @Synchronized
    fun leaseCurrent(now: Instant = Instant.now()) =
        !disposed && leaseExpiresAt?.isAfter(now) == true

    @Synchronized
    fun next(now: Instant = Instant.now()): DisplayCue? {
        if (!leaseCurrent(now)) {
            cues = emptyList()
            position = 0
            projection = null
            return null
        }
        if (disposed || proof.bodyAvailability != "available") return null
        while (position < cues.size) {
            val next = cues[position++]
            projection?.apply(next)
            if (next.cue is DisplayCue.Dialogue) return next.cue
        }
        return projection?.snapshot()?.dialogue
    }

    @Synchronized
    fun hasNext(now: Instant = Instant.now()) = leaseCurrent(now) && position < cues.size

    @Synchronized
    fun stage(now: Instant = Instant.now()): StaticStageSnapshot? {
        if (!leaseCurrent(now)) {
            cues = emptyList()
            position = 0
            projection = null
            roster = emptyList()
            return null
        }
        return projection?.snapshot()
    }

    @Synchronized
    fun replay(now: Instant = Instant.now()): DisplayCue? {
        if (!leaseCurrent(now)) return next(now)
        position = 0
        projection = StaticStageProjection(roster)
        return next(now)
    }

    @Synchronized
    fun dispose() {
        disposed = true
        cues = emptyList()
        position = 0
        projection = null
        roster = emptyList()
    }

    @Synchronized
    fun update(next: RunProof) {
        if (
            disposed ||
                next.copy(
                    bodyAvailability = proof.bodyAvailability,
                    deletionEpoch = proof.deletionEpoch,
                ) != proof ||
                next.deletionEpoch < proof.deletionEpoch ||
                proof.bodyAvailability != "available" && next.bodyAvailability == "available"
        )
            throw ProtocolViolation()
        proof = next
        if (next.bodyAvailability != "available") {
            cues = emptyList()
            position = 0
            projection = null
            roster = emptyList()
        }
    }

    @Synchronized
    fun admit(planJson: String, admissionJson: String, now: Instant) {
        if (disposed || proof.bodyAvailability != "available") throw ProtocolViolation()
        val p =
            WireJson.parse(planJson)
                .objectValue()
                .exact(
                    setOf(
                        "planId",
                        "schemaVersion",
                        "runId",
                        "turnId",
                        "worldRevision",
                        "contentVersion",
                        "audience",
                        "locale",
                        "assetManifestVersion",
                        "assetManifest",
                        "orderedCues",
                        "decisionPoints",
                        "checkpoints",
                        "sourceManifest",
                        "governanceRevision",
                        "compatibilityRequirements",
                    )
                )
        if (
            p.text("planId") != proof.planId ||
                p.text("runId") != proof.runId ||
                p.text("turnId") != proof.turnId ||
                p.counter("worldRevision") != proof.worldRevision ||
                p.text("schemaVersion") != "1" ||
                !validHash(p.text("contentVersion")) ||
                p.text("contentVersion") != expectedContentVersion
        )
            throw ProtocolViolation()
        val manifest = p.getValue("sourceManifest").objectValue()
        validateManifest(manifest)
        if (manifest.text("manifestHash") != proof.manifestHash) throw ProtocolViolation()
        validateGovernance(p.getValue("governanceRevision"))
        val audience = p.getValue("audience").objectValue()
        validateAudience(audience)
        val requirements =
            p.getValue("compatibilityRequirements")
                .objectValue()
                .exact(
                    setOf(
                        "minReaderProtocol",
                        "presentationSchemaVersion",
                        "requiredCueKinds",
                        "decisionSemantics",
                        "approvedFallbackSemanticIdentity",
                    )
                )
        val required = strings(requirements.getValue("requiredCueKinds"))
        if (
            requirements.text("minReaderProtocol") != "1" ||
                requirements.text("presentationSchemaVersion") != "1" ||
                requirements.text("decisionSemantics") != "core_validated_idempotent_v1" ||
                requirements.text("approvedFallbackSemanticIdentity") !=
                    NativeCapabilities.semanticIdentity ||
                required.isEmpty() ||
                !NativeCapabilities.cueKinds.containsAll(required)
        )
            throw ProtocolViolation()
        val admission =
            WireJson.parse(admissionJson)
                .objectValue()
                .exact(
                    setOf(
                        "admissionId",
                        "protocolVersion",
                        "presentationSchemaVersion",
                        "clientKind",
                        "status",
                        "selectedRenderer",
                        "fallbacks",
                        "capabilitiesHash",
                        "expiresAt",
                        "requirementsHash",
                        "admittedMinReaderProtocol",
                        "decisionSemantics",
                        "selectedCueKinds",
                        "approvedFallbackSemanticIdentity",
                    )
                )
        if (
            !validId(admission.text("admissionId"), "request") ||
                admission.text("clientKind") != "native" ||
                admission.text("protocolVersion") != "1" ||
                admission.text("presentationSchemaVersion") != "1" ||
                admission.text("status") !in setOf("admitted", "admitted_with_fallback") ||
                admission.text("selectedRenderer") != "static_2d" ||
                admission.text("admittedMinReaderProtocol") != "1" ||
                admission.text("decisionSemantics") != "core_validated_idempotent_v1" ||
                admission.text("approvedFallbackSemanticIdentity") !=
                    NativeCapabilities.semanticIdentity ||
                admission.text("capabilitiesHash") !=
                    WireJson.hash(NativeCapabilities.json(p.text("locale")).toString()) ||
                admission.text("requirementsHash") != WireJson.hash(requirements.toString()) ||
                !strings(admission.getValue("selectedCueKinds")).containsAll(required) ||
                !NativeCapabilities.cueKinds.containsAll(
                    strings(admission.getValue("selectedCueKinds"))
                ) ||
                Instant.parse(admission.text("expiresAt")) <= now
        )
            throw ProtocolViolation()
        val assets =
            p.getValue("assetManifest")
                .objectValue()
                .exact(setOf("manifestVersion", "assets", "governanceRevision"))
        if (
            assets.text("manifestVersion") != p.text("assetManifestVersion") ||
                !validHash(p.text("assetManifestVersion")) ||
                array(assets.getValue("assets")).isNotEmpty()
        )
            throw ProtocolViolation()
        validateGovernance(assets.getValue("governanceRevision"))
        // This first reader advertises no interaction/checkpoint cues. It never
        // discards an unimplemented decision and silently advances the story.
        if (
            array(p.getValue("decisionPoints")).isNotEmpty() ||
                array(p.getValue("checkpoints")).isNotEmpty()
        )
            throw ProtocolViolation()
        val values = array(p.getValue("orderedCues"))
        if (values.size !in 1..512) throw ProtocolViolation()
        val ids = mutableSetOf<String>()
        val decoded = mutableListOf<AdmittedStageCue>()
        var previousOffset = 0L
        for ((index, value) in values.withIndex()) {
            val cue = value.objectValue()
            val kind = cue.text("type")
            if (kind !in required || kind !in strings(admission.getValue("selectedCueKinds")))
                throw ProtocolViolation()
            val common = setOf("cueId", "sequence", "startOffsetMs", "durationMs", "type")
            if (
                !validId(cue.text("cueId"), "cue") ||
                    !ids.add(cue.text("cueId")) ||
                    cue.counter("sequence") != index.toLong() ||
                    cue.counter("startOffsetMs") > 86400000 ||
                    cue.counter("startOffsetMs") < previousOffset ||
                    cue.counter("durationMs") > 86400000
            )
                throw ProtocolViolation()
            previousOffset = cue.counter("startOffsetMs")
            fun append(value: DisplayCue) {
                decoded.add(
                    AdmittedStageCue(
                        cue.text("cueId"),
                        cue.counter("sequence"),
                        cue.counter("startOffsetMs"),
                        cue.counter("durationMs"),
                        value,
                    )
                )
            }
            when (kind) {
                "scene" -> {
                    cue.exact(common + "sceneId")
                    if (cue.text("sceneId") != audience.text("sceneId")) throw ProtocolViolation()
                    append(DisplayCue.Scene(cue.text("sceneId")))
                }
                "dialogue" -> {
                    cue.exact(
                        common +
                            setOf("speakerCharacterId", "approvedText", "observationId", "audience")
                    )
                    val speaker = cue.text("speakerCharacterId")
                    val text = cue.text("approvedText")
                    if (
                        !strings(audience.getValue("participantCharacterIds")).contains(speaker) ||
                            text.length !in 1..16384 ||
                            !validId(cue.text("observationId"), "observation") ||
                            WireJson.canonical(cue.getValue("audience").toString()) !=
                                WireJson.canonical(audience.toString())
                    )
                        throw ProtocolViolation()
                    append(DisplayCue.Dialogue(speaker, text))
                }
                "expression",
                "gesture" -> {
                    val field = if (kind == "expression") "expression" else "gesture"
                    cue.exact(common + setOf("characterId", field, "intensity"))
                    val character = cue.text("characterId")
                    if (
                        !strings(audience.getValue("participantCharacterIds"))
                            .contains(character) || cue.counter("intensity") > 100
                    )
                        throw ProtocolViolation()
                    val choice = cue.text(field)
                    if (kind == "expression") {
                        if (
                            choice !in
                                setOf("neutral", "smile", "sad", "surprised", "concerned", "angry")
                        )
                            throw ProtocolViolation()
                        append(
                            DisplayCue.Expression(
                                character,
                                choice,
                                cue.counter("intensity").toInt(),
                            )
                        )
                    } else {
                        if (choice !in setOf("none", "nod", "shake_head", "wave", "point"))
                            throw ProtocolViolation()
                        append(
                            DisplayCue.Gesture(character, choice, cue.counter("intensity").toInt())
                        )
                    }
                }
                else -> throw ProtocolViolation("Unsupported DreamEcho cue; upgrade is required")
            }
        }
        cues = decoded.toList()
        roster = strings(audience.getValue("participantCharacterIds"))
        projection = StaticStageProjection(roster)
        leaseExpiresAt = Instant.parse(admission.text("expiresAt"))
        position = 0
    }

    private fun validateAudience(a: JsonObject) {
        a.exact(setOf("kind", "scope", "sceneId", "participantCharacterIds", "audienceRevision"))
        if (a.text("kind") != "public_scene" || !validId(a.text("sceneId"), "scene"))
            throw ProtocolViolation()
        a.counter("audienceRevision")
        val scope =
            a.getValue("scope").objectValue().exact(setOf("tenantId", "instanceId", "branchId"))
        if (
            !validId(scope.text("tenantId"), "tenant") ||
                scope.text("instanceId") != instanceId ||
                scope.text("branchId") != branchId
        )
            throw ProtocolViolation()
        val actors = strings(a.getValue("participantCharacterIds"))
        if (
            actors.size !in 1..32 ||
                actors.distinct().size != actors.size ||
                actors.any { !validId(it, "character") }
        )
            throw ProtocolViolation()
    }

    private fun validateGovernance(raw: JsonElement) {
        val g =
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
        g.keys.forEach { g.counter(it) }
    }

    private fun validateManifest(m: JsonObject) {
        m.exact(setOf("manifestHash", "sources", "governanceRevision"))
        if (
            !validHash(m.text("manifestHash")) ||
                WireJson.hash(JsonObject(m.filterKeys { it != "manifestHash" }).toString()) !=
                    m.text("manifestHash")
        )
            throw ProtocolViolation()
        validateGovernance(m.getValue("governanceRevision"))
        val sources = array(m.getValue("sources"))
        if (sources.size > 256) throw ProtocolViolation()
        val ids = mutableSetOf<String>()
        for (raw in sources) {
            val s =
                raw.objectValue()
                    .exact(setOf("sourceId", "sourceRevision", "contentHash", "governanceRevision"))
            if (
                !validId(s.text("sourceId"), "source") ||
                    !ids.add(s.text("sourceId")) ||
                    s.counter("sourceRevision") == 0L ||
                    !validHash(s.text("contentHash"))
            )
                throw ProtocolViolation()
            validateGovernance(s.getValue("governanceRevision"))
        }
    }

    private fun array(e: JsonElement) = e as? JsonArray ?: throw ProtocolViolation()

    private fun strings(e: JsonElement): List<String> =
        array(e).map {
            val s = it as? JsonPrimitive ?: throw ProtocolViolation()
            if (!s.isString) throw ProtocolViolation()
            s.content
        }
}
