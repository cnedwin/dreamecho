package com.dreamecho.player.adapters

import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*

/**
 * Explicit local-fixture smoke driver for the native JVM protocol. It does not run Android, claim a
 * device test, or accept production credentials/defaults.
 */
object NativeSmoke {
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
            val controller =
                PlayerController(
                    vault,
                    CoreHttpAdapter(HttpTransport(endpoint) { vault.clearIfCurrent(binding) }),
                    bootstrap.text("contentHash"),
                )
            var stagePages = 0
            var stageDirectionsValidated = 0
            try {
                controller.enterWorld()
                if (controller.view().world == null) controller.inspect()
                if (controller.view().world == null)
                    throw ProtocolViolation("Unknown original world")
                repeat(2) {
                    controller.requestQuote("Native protocol fixture line ${it+1}.")
                    controller.confirmQuote()
                    val started = System.nanoTime()
                    while (
                        controller.view().operation?.state !in
                            setOf(OperationState.COMMITTED, OperationState.ABORTED)
                    ) {
                        if (System.nanoTime() - started > 30_000_000_000L)
                            throw ProtocolViolation("Original operation remains pending")
                        if (controller.view().operation?.state == OperationState.UNKNOWN)
                            controller.inspect()
                        else controller.refresh()
                        Thread.sleep(100)
                    }
                    if (controller.view().operation?.state != OperationState.COMMITTED)
                        throw ProtocolViolation("Original turn did not commit")
                    val committed = controller.view().operation
                    val seen = mutableSetOf<String>()
                    repeat(2) { page ->
                        val view = controller.view()
                        val stage = view.stage ?: throw ProtocolViolation("Missing admitted stage")
                        val dialogue =
                            view.cue as? DisplayCue.Dialogue
                                ?: throw ProtocolViolation("Missing dialogue page")
                        if (
                            stage.roster.size != 2 ||
                                dialogue.characterId != stage.roster[page] ||
                                stage.dialogue != dialogue ||
                                dialogue.text != "Development fixture response." ||
                                !seen.add(dialogue.characterId)
                        )
                            throw ProtocolViolation("Wrong approved dialogue page")
                        val expression = stage.expressions[dialogue.characterId]
                        val gesture = stage.gestures[dialogue.characterId]
                        if (
                            expression != StaticStagePose("smile", 67, "strong") ||
                                gesture != StaticStagePose("nod", 67, "strong")
                        )
                            throw ProtocolViolation("Wrong finite stage direction")
                        if (view.operation != committed)
                            throw ProtocolViolation("Playback changed business receipt")
                        stagePages++
                        stageDirectionsValidated += 2
                        if (page == 0) {
                            if (!view.hasNextPage)
                                throw ProtocolViolation("Missing next dialogue page")
                            controller.advance()
                        }
                    }
                    if (controller.view().hasNextPage)
                        throw ProtocolViolation("Unexpected extra decoration page")
                    val finalStage = controller.view().stage
                    repeat(4) { controller.advance() }
                    if (
                        controller.view().operation != committed ||
                            controller.view().stage != finalStage
                    )
                        throw ProtocolViolation("Local playback changed immutable state")
                }
                controller.disconnect()
                val cleared = controller.view()
                if (cleared.connected || cleared.cue != null || cleared.stage != null)
                    throw ProtocolViolation("Private stage survived disposal")
                println(
                    "DREAMECHO_NATIVE_RESULT={\"status\":\"PASS\",\"committedTurns\":2,\"stagePages\":$stagePages,\"stageDirectionsValidated\":$stageDirectionsValidated,\"bodyDisposalCleared\":true,\"actualCoreHTTP\":true,\"androidDevice\":false}"
                )
            } finally {
                controller.disconnect()
            }
        } catch (e: Exception) {
            System.err.println(
                "DREAMECHO_NATIVE_RESULT={\"status\":\"FAIL\",\"failureClass\":\"${e.javaClass.simpleName}\",\"androidDevice\":false}"
            )
            kotlin.system.exitProcess(1)
        }
    }
}
