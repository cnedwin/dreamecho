package com.dreamecho.player.domain

data class RunProof(
    val runId: String,
    val turnId: String,
    val worldRevision: Long,
    val planId: String,
    val deliveryId: String,
    val receiptId: String,
    val manifestHash: String,
    val bodyAvailability: String,
    val deletionEpoch: Long,
) {
    init {
        requireProtocol(
            validId(runId, "run") &&
                validId(turnId, "turn") &&
                validId(planId, "plan") &&
                validId(deliveryId, "delivery") &&
                validId(receiptId, "receipt") &&
                validHash(manifestHash) &&
                validCounter(worldRevision) &&
                validCounter(deletionEpoch) &&
                bodyAvailability in setOf("available", "revoked", "erased")
        )
    }
}

sealed interface DisplayCue {
    data class Scene(val sceneId: String) : DisplayCue

    data class Dialogue(val characterId: String, val text: String) : DisplayCue

    data class Expression(val characterId: String, val expression: String, val intensity: Int) :
        DisplayCue

    data class Gesture(val characterId: String, val gesture: String, val intensity: Int) :
        DisplayCue
}

/** Validated ordering metadata is retained until the authorized plan is disposed. */
data class AdmittedStageCue(
    val cueId: String,
    val sequence: Long,
    val startOffsetMs: Long,
    val durationMs: Long,
    val cue: DisplayCue,
)

data class StaticStagePose(val value: String, val intensity: Int, val bucket: String) {
    init {
        if (
            value !in
                setOf(
                    "neutral",
                    "smile",
                    "sad",
                    "surprised",
                    "concerned",
                    "angry",
                    "none",
                    "nod",
                    "shake_head",
                    "wave",
                    "point",
                ) || intensity !in 0..100
        )
            throw ProtocolViolation()
        val reset = value == "neutral" || value == "none"
        val expected =
            when (intensity) {
                0 -> "neutral"
                in 1..33 -> "subtle"
                in 34..66 -> "normal"
                else -> "strong"
            }
        if (bucket != expected || reset && intensity != 0 || !reset && intensity == 0)
            throw ProtocolViolation()
    }

    companion object {
        fun expression(value: String, intensity: Int): StaticStagePose =
            finite(
                value,
                intensity,
                "neutral",
                setOf("neutral", "smile", "sad", "surprised", "concerned", "angry"),
            )

        fun gesture(value: String, intensity: Int): StaticStagePose =
            finite(value, intensity, "none", setOf("none", "nod", "shake_head", "wave", "point"))

        private fun finite(
            value: String,
            intensity: Int,
            neutral: String,
            choices: Set<String>,
        ): StaticStagePose {
            if (value !in choices || intensity !in 0..100) throw ProtocolViolation()
            if (intensity == 0 || value == neutral) return StaticStagePose(neutral, 0, "neutral")
            return StaticStagePose(
                value,
                intensity,
                when (intensity) {
                    in 1..33 -> "subtle"
                    in 34..66 -> "normal"
                    else -> "strong"
                },
            )
        }
    }
}

data class StaticStageSnapshot(
    val roster: List<String>,
    val sceneId: String?,
    val lastAppliedSequence: Long,
    val elapsedMs: Long,
    val dialogue: DisplayCue.Dialogue?,
    val expressions: Map<String, StaticStagePose>,
    val gestures: Map<String, StaticStagePose>,
) {
    fun label(characterId: String): String {
        val i = roster.indexOf(characterId)
        return if (i < 0) "Character" else "Character ${i+1}"
    }

    fun expressionLabel(characterId: String): String =
        when (expressions[characterId]?.value ?: "neutral") {
            "smile" -> "Smile"
            "sad" -> "Sad"
            "surprised" -> "Surprised"
            "concerned" -> "Concerned"
            "angry" -> "Angry"
            else -> "Neutral"
        }

    fun gestureLabel(characterId: String): String? =
        when (gestures[characterId]?.value) {
            "nod" -> "Nod"
            "shake_head" -> "Head shake"
            "wave" -> "Wave"
            "point" -> "Point"
            else -> null
        }
}

/**
 * Pure bounded display fold. It cannot submit an action, disclose private context, or buy a call.
 */
class StaticStageProjection(roster: List<String>) {
    private val actors = roster.toList()
    private var scene: String? = null
    private var lastSequence = -1L
    private var elapsed = 0L
    private var dialogue: DisplayCue.Dialogue? = null
    private val expressions = mutableMapOf<String, StaticStagePose>()
    private val gestures = mutableMapOf<String, StaticStagePose>()

    init {
        if (
            actors.size !in 1..32 ||
                actors.distinct().size != actors.size ||
                actors.any { !validId(it, "character") }
        )
            throw ProtocolViolation()
    }

    fun apply(value: AdmittedStageCue) {
        if (
            !validId(value.cueId, "cue") ||
                value.sequence != lastSequence + 1 ||
                value.startOffsetMs !in elapsed..86400000L ||
                value.durationMs !in 0..86400000L
        )
            throw ProtocolViolation()
        when (val cue = value.cue) {
            is DisplayCue.Scene -> {
                scene = cue.sceneId
                expressions.clear()
                gestures.clear()
            }
            is DisplayCue.Dialogue -> {
                requireActor(cue.characterId)
                dialogue = cue
            }
            is DisplayCue.Expression -> {
                requireActor(cue.characterId)
                expressions[cue.characterId] =
                    StaticStagePose.expression(cue.expression, cue.intensity)
            }
            is DisplayCue.Gesture -> {
                requireActor(cue.characterId)
                gestures[cue.characterId] = StaticStagePose.gesture(cue.gesture, cue.intensity)
            }
        }
        lastSequence = value.sequence
        elapsed = value.startOffsetMs
    }

    fun snapshot() =
        StaticStageSnapshot(
            actors.toList(),
            scene,
            lastSequence,
            elapsed,
            dialogue,
            expressions.toMap(),
            gestures.toMap(),
        )

    private fun requireActor(id: String) {
        if (id !in actors) throw ProtocolViolation()
    }
}
