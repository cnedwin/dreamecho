package com.dreamecho.player.protocol

import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import java.io.File
import java.time.Instant
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

class PresentationTest {
    @Test
    fun exactFixtureSpeakersHaveTheirOwnDisplayNames() {
        assertEquals(
            "MIRA",
            NativeCapabilities.fixtureSpeakerName("de_character_00000000000000000000000001"),
        )
        assertEquals(
            "ELIAS",
            NativeCapabilities.fixtureSpeakerName("de_character_00000000000000000000000002"),
        )
    }

    @Test
    fun thirdAndLookalikeSpeakersCannotBorrowFixtureNamesOrHighlights() {
        val unknownSpeakers =
            listOf(
                null,
                "de_character_00000000000000000000000003",
                "de_character_11111111111111111111111111",
                "de_character_22222222222222222222222222",
                "de_scene_00000000000000000000000001",
                "de_scene_00000000000000000000000002",
            )
        for (characterId in unknownSpeakers) {
            assertNull(characterId, NativeCapabilities.fixtureSpeakerName(characterId))
        }
    }

    @Test
    fun implementedCueStillRequiresAdmissionInTheActualPlan() {
        val (raw, admission, proof) = fixture()
        val plan = WireJson.parse(raw).objectValue().toMutableMap()
        val extra = buildJsonObject {
            put("cueId", "de_cue_" + "1".repeat(26))
            put("sequence", 1)
            put("startOffsetMs", 0)
            put("durationMs", 0)
            put("type", "expression")
            put("characterId", id("character"))
            put("expression", "smile")
            put("intensity", 10)
        }
        plan["orderedCues"] = JsonArray(plan.getValue("orderedCues").jsonArray + extra)
        assertThrows(ProtocolViolation::class.java) {
            PresentationSession(proof, id("instance"), id("branch"), "sha256:" + "a".repeat(64))
                .admit(
                    JsonObject(plan).toString(),
                    admission,
                    Instant.parse("2026-10-31T01:00:00Z"),
                )
        }
    }

    private fun id(kind: String) = "de_${kind}_" + "0".repeat(26)

    private fun fixture(): Triple<String, String, RunProof> {
        val root = File(System.getProperty("dreamecho.repository"))
        val plan =
            WireJson.parse(
                    root.resolve("contracts/examples/accepted/PresentationPlan.json").readText()
                )
                .jsonObject
                .toMutableMap()
        val manifest = plan.getValue("sourceManifest").jsonObject.toMutableMap()
        manifest.remove("manifestHash")
        val manifestHash = WireJson.hash(JsonObject(manifest).toString())
        manifest["manifestHash"] = JsonPrimitive(manifestHash)
        plan["sourceManifest"] = JsonObject(manifest)
        val requirements = plan.getValue("compatibilityRequirements").jsonObject.toMutableMap()
        requirements["approvedFallbackSemanticIdentity"] =
            JsonPrimitive(NativeCapabilities.semanticIdentity)
        plan["compatibilityRequirements"] = JsonObject(requirements)
        val admission = buildJsonObject {
            put("admissionId", id("request"))
            put("protocolVersion", "1")
            put("presentationSchemaVersion", "1")
            put("clientKind", "native")
            put("status", "admitted_with_fallback")
            put("selectedRenderer", "static_2d")
            putJsonArray("fallbacks") {
                add("static_avatars")
                add("text_only")
            }
            put("capabilitiesHash", WireJson.hash(NativeCapabilities.json().toString()))
            put("expiresAt", "2026-10-31T23:59:59Z")
            put("requirementsHash", WireJson.hash(JsonObject(requirements).toString()))
            put("admittedMinReaderProtocol", "1")
            put("decisionSemantics", "core_validated_idempotent_v1")
            put("selectedCueKinds", requirements.getValue("requiredCueKinds"))
            put("approvedFallbackSemanticIdentity", NativeCapabilities.semanticIdentity)
        }
        return Triple(
            JsonObject(plan).toString(),
            admission.toString(),
            RunProof(
                id("run"),
                id("turn"),
                0,
                id("plan"),
                id("delivery"),
                id("receipt"),
                manifestHash,
                "available",
                0,
            ),
        )
    }

    @Test
    fun admitsVersionedPlanOnlyWithMatchingRunAndCapabilityProof() {
        val (plan, admission, proof) = fixture()
        val playback =
            PresentationSession(proof, id("instance"), id("branch"), "sha256:" + "a".repeat(64))
        playback.admit(plan, admission, Instant.parse("2026-10-31T01:00:00Z"))
        assertEquals(1, playback.cueCount())
        assertThrows(ProtocolViolation::class.java) {
            PresentationSession(
                    proof.copy(planId = "de_plan_" + "1".repeat(26)),
                    id("instance"),
                    id("branch"),
                    "sha256:" + "a".repeat(64),
                )
                .admit(plan, admission, Instant.parse("2026-10-31T01:00:00Z"))
        }
        assertThrows(ProtocolViolation::class.java) {
            PresentationSession(proof, id("instance"), id("branch"), "sha256:" + "a".repeat(64))
                .admit(plan, admission, Instant.parse("2026-11-01T01:00:00Z"))
        }
    }

    @Test
    fun revocationDisposesBodyAndOlderSnapshotCannotRestoreIt() {
        val (plan, admission, proof) = fixture()
        val playback =
            PresentationSession(proof, id("instance"), id("branch"), "sha256:" + "a".repeat(64))
        playback.admit(plan, admission, Instant.parse("2026-10-31T01:00:00Z"))
        playback.update(proof.copy(bodyAvailability = "erased", deletionEpoch = 1))
        assertEquals(0, playback.cueCount())
        assertThrows(ProtocolViolation::class.java) { playback.update(proof) }
        assertThrows(ProtocolViolation::class.java) {
            playback.admit(plan, admission, Instant.parse("2026-10-31T01:00:00Z"))
        }
    }

    @Test
    fun rawCandidatePrivateFieldsCannotMasqueradeAsPresentation() {
        val (plan, admission, proof) = fixture()
        val mutable = WireJson.parse(plan).jsonObject.toMutableMap()
        mutable["actorProposals"] = buildJsonArray { add("private") }
        assertThrows(ProtocolViolation::class.java) {
            PresentationSession(proof, id("instance"), id("branch"), "sha256:" + "a".repeat(64))
                .admit(
                    JsonObject(mutable).toString(),
                    admission,
                    Instant.parse("2026-10-31T01:00:00Z"),
                )
        }
    }

    @Test
    fun expiredReadLeaseClearsAlreadyAdmittedBody() {
        val (plan, admission, proof) = fixture()
        val playback =
            PresentationSession(proof, id("instance"), id("branch"), "sha256:" + "a".repeat(64))
        playback.admit(plan, admission, Instant.parse("2026-10-31T01:00:00Z"))
        assertNull(playback.next(Instant.parse("2026-11-01T00:00:00Z")))
        assertEquals(0, playback.cueCount())
    }

    @Test
    fun publishedContentVersionMustMatchTheExpectedWorld() {
        val (plan, admission, proof) = fixture()
        assertThrows(ProtocolViolation::class.java) {
            PresentationSession(proof, id("instance"), id("branch"), "sha256:" + "b".repeat(64))
                .admit(plan, admission, Instant.parse("2026-10-31T01:00:00Z"))
        }
    }
}
