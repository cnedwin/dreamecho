package com.dreamecho.player.application

import kotlinx.serialization.json.*

object NativeCapabilities {
    const val semanticIdentity =
        "sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb"
    val cueKinds = listOf("scene", "dialogue", "expression", "gesture")

    /**
     * Exact local art identities only. Unknown speakers retain their cue ID and neutral display.
     */
    fun fixtureSpeakerName(characterId: String?): String? =
        when (characterId) {
            "de_character_00000000000000000000000001" -> "MIRA"
            "de_character_00000000000000000000000002" -> "ELIAS"
            else -> null
        }

    fun json(locale: String = "en-US") = buildJsonObject {
        put("protocolVersion", "1")
        put("clientKind", "native")
        put("appVersion", "0.1.0")
        putJsonArray("presentationSchemaVersions") { add("1") }
        putJsonArray("renderers") { add("static_2d") }
        put("audio", "none")
        putJsonArray("inputModes") {
            add("text")
            add("touch")
        }
        put("maxAssetBytes", 0)
        put("reducedMotion", true)
        put("locale", locale)
        putJsonArray("supportedCueKinds") { cueKinds.forEach(::add) }
        putJsonArray("supportedDecisionSemantics") { add("core_validated_idempotent_v1") }
        putJsonArray("supportedFallbackSemanticIdentities") { add(semanticIdentity) }
    }
}
