package com.dreamecho.player.adapters

import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*

/** Explicit local Core driver; contains no model calls and never starts Android. */
object PreferenceSmoke {
    @JvmStatic
    fun main(args: Array<String>) {
        try {
            if (
                args.isNotEmpty() ||
                    System.getenv("DREAMECHO_NATIVE_SMOKE_ALLOW_MUTATION") != "development-fixture"
            )
                throw ProtocolViolation()
            val endpoint =
                Endpoint(
                    System.getenv("DREAMECHO_NATIVE_SMOKE_ENDPOINT") ?: throw ProtocolViolation(),
                    true,
                )
            if (!endpoint.origin.startsWith("http://127.0.0.1:")) throw ProtocolViolation()
            val bootstrap =
                WireJson.parse(
                        System.getenv("DREAMECHO_NATIVE_SMOKE_BOOTSTRAP_JSON")
                            ?: throw ProtocolViolation()
                    )
                    .objectValue()
            val vault = SessionVault()
            vault.switch(
                Credentials(
                    bootstrap.text("principalId"),
                    bootstrap.counter("sessionEpoch"),
                    bootstrap.text("accessToken"),
                )
            )
            val binding = vault.capture()
            val api =
                PreferenceHttpAdapter(
                    HttpTransport(endpoint) { vault.clearIfCurrent(binding) },
                    binding.owner,
                )
            val app = PreferenceController(vault, api)
            try {
                var sourceReads = 0
                var receiptReads = 0
                fun recover() {
                    app.recover()
                    receiptReads++
                }
                fun source() {
                    app.readSource()
                    sourceReads++
                }
                app.refresh()
                val baseline = app.view().current ?: throw ProtocolViolation()
                app.save("Native account fixture 🌙")
                if (app.view().phase == PreferencePhase.UNKNOWN) recover()
                val firstReceipt = app.view().receipt ?: throw ProtocolViolation()
                app.refresh()
                source()
                val first = app.view().current?.address ?: throw ProtocolViolation()
                if (
                    first.text != "Native account fixture 🌙" ||
                        app.view().source?.source != first.source
                )
                    throw ProtocolViolation()
                val reference =
                    OriginalPreference(
                        binding.owner,
                        firstReceipt.operationType,
                        firstReceipt.key,
                        firstReceipt.fingerprint,
                        baseline.revision,
                        baseline.address?.factId,
                        baseline.address?.source,
                        first.source.contentHash,
                        null,
                    )
                app.save("Native corrected account fixture", true)
                if (app.view().phase == PreferencePhase.UNKNOWN) recover()
                val secondReceipt = app.view().receipt ?: throw ProtocolViolation()
                app.refresh()
                source()
                val second = app.view().current?.address ?: throw ProtocolViolation()
                val retiredFirst = api.source(first, vault.authorize(binding))
                sourceReads++
                val originalFirst = api.recover(reference, vault.authorize(binding))
                receiptReads++
                if (
                    second.text != "Native corrected account fixture" ||
                        second.factId == first.factId ||
                        second.source.sourceId == first.source.sourceId ||
                        secondReceipt.previousRevision != firstReceipt.revision ||
                        secondReceipt.revision != firstReceipt.revision + 1 ||
                        retiredFirst != null ||
                        originalFirst != firstReceipt
                )
                    throw ProtocolViolation()
                recover()
                if (app.view().receipt != secondReceipt) throw ProtocolViolation()
                val beforeForget = app.view().current ?: throw ProtocolViolation()
                app.forget()
                if (app.view().phase == PreferencePhase.UNKNOWN) recover()
                val forgotten =
                    app.view().receipt as? PreferenceForgetReceipt ?: throw ProtocolViolation()
                val forgotReference =
                    PreferenceCodec().prepareForget(binding.owner, beforeForget, forgotten.key)
                app.refresh()
                val cleared = app.view().current ?: throw ProtocolViolation()
                if (
                    cleared.availability != "cleared" ||
                        cleared.address != null ||
                        cleared.profileId != beforeForget.profileId ||
                        cleared.revision != beforeForget.revision + 1 ||
                        cleared.sourceSequence != beforeForget.sourceSequence
                )
                    throw ProtocolViolation()
                val retiredSecond = api.source(second, vault.authorize(binding))
                sourceReads++
                if (retiredSecond != null) throw ProtocolViolation()
                recover()
                if (app.view().receipt != forgotten) throw ProtocolViolation()
                app.save("Native corrected account fixture")
                if (app.view().phase == PreferencePhase.UNKNOWN) recover()
                app.refresh()
                source()
                val reasserted = app.view().current ?: throw ProtocolViolation()
                val third = reasserted.address ?: throw ProtocolViolation()
                if (
                    third.text != second.text ||
                        third.source.contentHash != second.source.contentHash ||
                        third.source.sourceId == second.source.sourceId ||
                        reasserted.profileId != cleared.profileId ||
                        reasserted.revision != cleared.revision + 1 ||
                        reasserted.sourceSequence != cleared.sourceSequence + 1
                )
                    throw ProtocolViolation()
                val oldForget = api.recover(forgotReference, vault.authorize(binding))
                receiptReads++
                if (oldForget != forgotten || app.view().current?.address != third)
                    throw ProtocolViolation()
                println(
                    "DREAMECHO_NATIVE_PREFERENCE_RESULT={\"status\":\"PASS\",\"actualCoreHTTP\":true,\"commands\":4,\"sourceReads\":$sourceReads,\"originalReceiptReads\":$receiptReads,\"clearedAndReasserted\":true,\"androidDevice\":false}"
                )
            } finally {
                app.disconnect()
            }
        } catch (failure: Exception) {
            System.err.println(
                "DREAMECHO_NATIVE_PREFERENCE_RESULT={\"status\":\"FAIL\",\"failureClass\":\"${failure.javaClass.simpleName}\",\"androidDevice\":false}"
            )
            kotlin.system.exitProcess(1)
        }
    }
}
