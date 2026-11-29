package com.dreamecho.player.protocol

import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import java.io.File
import java.time.Instant
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

class StaticStageTest {
    @Test
    fun finitePoseConstructorAndCopyCannotCreateImpossibleBucketStates() {
        for (value in
            listOf(StaticStagePose("smile", 67, "strong"), StaticStagePose("nod", 1, "subtle"))) {
            assertThrows(ProtocolViolation::class.java) { value.copy(bucket = "neutral") }
            assertThrows(ProtocolViolation::class.java) { value.copy(value = "invented") }
            assertThrows(ProtocolViolation::class.java) { value.copy(intensity = 0) }
        }
        assertThrows(ProtocolViolation::class.java) { StaticStagePose("neutral", 100, "strong") }
        assertThrows(ProtocolViolation::class.java) { StaticStagePose("none", 34, "normal") }
    }

    private val now = Instant.parse("2026-10-31T01:00:00Z")
    private val root = File(System.getProperty("dreamecho.repository"))

    private fun cases() =
        WireJson.parse(
                root.resolve("contracts/examples/policies/StaticStageGoldenCorpus.json").readText()
            )
            .objectValue()
            .getValue("cases")
            .jsonArray

    private fun admitted(raw: JsonObject): PresentationSession {
        val requirements = raw.getValue("compatibilityRequirements").jsonObject.toMutableMap()
        requirements["approvedFallbackSemanticIdentity"] =
            JsonPrimitive(NativeCapabilities.semanticIdentity)
        val plan =
            JsonObject(
                raw.toMutableMap().also {
                    it["compatibilityRequirements"] = JsonObject(requirements)
                }
            )
        val proof =
            RunProof(
                plan.text("runId"),
                plan.text("turnId"),
                plan.counter("worldRevision"),
                plan.text("planId"),
                "de_delivery_" + "0".repeat(26),
                "de_receipt_" + "0".repeat(26),
                plan.getValue("sourceManifest").jsonObject.text("manifestHash"),
                "available",
                0,
            )
        val admission = buildJsonObject {
            put("admissionId", "de_request_" + "0".repeat(26))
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
        return PresentationSession(
                proof,
                "de_instance_" + "0".repeat(26),
                "de_branch_" + "0".repeat(26),
                plan.text("contentVersion"),
            )
            .also { it.admit(plan.toString(), admission.toString(), now) }
    }

    @Test
    fun nextConsumesAWholeDialoguePageWithoutDecorationClicks() {
        val plan =
            cases()
                .first { it.jsonObject.text("name") == "two_dialogue_pages" }
                .jsonObject
                .getValue("plan")
                .jsonObject
        val session = admitted(plan)
        assertEquals(
            "de_character_" + "0".repeat(25) + "1",
            (session.next(now) as? DisplayCue.Dialogue)?.characterId,
        )
        assertEquals(
            "de_character_" + "0".repeat(25) + "2",
            (session.next(now) as? DisplayCue.Dialogue)?.characterId,
        )
    }

    @Test
    fun decreasingCueOffsetsAreRejectedBeforeAnyPlayback() {
        val original =
            cases()
                .first { it.jsonObject.text("name") == "two_dialogue_pages" }
                .jsonObject
                .getValue("plan")
                .jsonObject
        val cues = original.getValue("orderedCues").jsonArray.toMutableList()
        cues[cues.lastIndex] =
            JsonObject(
                cues.last().jsonObject.toMutableMap().also {
                    it["startOffsetMs"] = JsonPrimitive(0)
                }
            )
        val bad = JsonObject(original.toMutableMap().also { it["orderedCues"] = JsonArray(cues) })
        assertThrows(ProtocolViolation::class.java) { admitted(bad) }
    }

    private fun display(c: JsonObject): DisplayCue =
        when (c.text("type")) {
            "scene" -> DisplayCue.Scene(c.text("sceneId"))
            "dialogue" -> DisplayCue.Dialogue(c.text("speakerCharacterId"), c.text("approvedText"))
            "expression" ->
                DisplayCue.Expression(
                    c.text("characterId"),
                    c.text("expression"),
                    c.counter("intensity").toInt(),
                )
            "gesture" ->
                DisplayCue.Gesture(
                    c.text("characterId"),
                    c.text("gesture"),
                    c.counter("intensity").toInt(),
                )
            else -> throw ProtocolViolation()
        }

    @Test
    fun sharedCanonicalPrefixGoldensMatchFiniteStageState() {
        for (raw in cases()) {
            val c = raw.jsonObject
            val plan = c.getValue("plan").jsonObject
            val projection =
                StaticStageProjection(
                    plan
                        .getValue("audience")
                        .jsonObject
                        .getValue("participantCharacterIds")
                        .jsonArray
                        .map { it.jsonPrimitive.content }
                )
            val cues = plan.getValue("orderedCues").jsonArray
            for (sampleRaw in c.getValue("samples").jsonArray) {
                val sample = sampleRaw.jsonObject
                val index = sample.counter("throughSequence").toInt()
                val cue = cues[index].jsonObject
                projection.apply(
                    AdmittedStageCue(
                        cue.text("cueId"),
                        cue.counter("sequence"),
                        cue.counter("startOffsetMs"),
                        cue.counter("durationMs"),
                        display(cue),
                    )
                )
                val actual = projection.snapshot()
                for ((key, map) in
                    listOf("expressions" to actual.expressions, "gestures" to actual.gestures)) {
                    val expected = sample.getValue(key).jsonArray
                    assertEquals(c.text("name"), expected.size, map.size)
                    for (e in expected) {
                        val v = e.jsonObject
                        val state = map[v.text("characterId")]!!
                        assertEquals(
                            v.text(if (key == "expressions") "expression" else "gesture"),
                            state.value,
                        )
                        assertEquals(v.counter("intensity").toInt(), state.intensity)
                        assertEquals(v.text("bucket"), state.bucket)
                    }
                }
                assertEquals(
                    sample.getValue("dialogue").let {
                        if (it == JsonNull) null else display(it.jsonObject)
                    },
                    actual.dialogue,
                )
            }
        }
    }

    @Test
    fun leaseDisposalAndReplayClearAllDirectionsWithoutLosingApprovedPages() {
        val plan =
            cases()
                .first { it.jsonObject.text("name") == "two_dialogue_pages" }
                .jsonObject
                .getValue("plan")
                .jsonObject
        val session = admitted(plan)
        session.next(now)
        assertEquals("strong", session.stage(now)!!.expressions.values.single().bucket)
        session.next(now)
        assertEquals(2, session.stage(now)!!.expressions.size)
        session.replay(now)
        assertEquals(1, session.stage(now)!!.expressions.size)
        assertNull(session.stage(Instant.parse("2026-11-01T00:00:00Z")))
        session.dispose()
        assertNull(session.stage(now))
        assertNull(session.next(now))
    }

    @Test
    fun invalidDirectionsNeverReachNativeProjection() {
        val plan =
            cases()
                .first { it.jsonObject.text("name") == "two_dialogue_pages" }
                .jsonObject
                .getValue("plan")
                .jsonObject
        for ((field, value) in
            listOf(
                "expression" to JsonPrimitive("invented"),
                "intensity" to JsonPrimitive(-1),
                "intensity" to JsonPrimitive(101),
                "intensity" to JsonPrimitive(0.7),
                "intensity" to JsonPrimitive("40"),
                "characterId" to JsonPrimitive("de_character_" + "9".repeat(26)),
            )) {
            val cues = plan.getValue("orderedCues").jsonArray.toMutableList()
            cues[1] = JsonObject(cues[1].jsonObject.toMutableMap().also { it[field] = value })
            assertThrows(ProtocolViolation::class.java) {
                admitted(
                    JsonObject(plan.toMutableMap().also { it["orderedCues"] = JsonArray(cues) })
                )
            }
        }
    }

    @Test
    fun thirdActorUsesOnlyItsStableRosterLabel() {
        val plan =
            cases()
                .first { it.jsonObject.text("name") == "third_actor_exact_identity" }
                .jsonObject
                .getValue("plan")
                .jsonObject
        val session = admitted(plan)
        val line = session.next(now) as DisplayCue.Dialogue
        assertEquals("Character 3", session.stage(now)!!.label(line.characterId))
        assertNull(NativeCapabilities.fixtureSpeakerName(line.characterId))
        assertEquals("Character", session.stage(now)!!.label("de_character_" + "9".repeat(26)))
    }
}
