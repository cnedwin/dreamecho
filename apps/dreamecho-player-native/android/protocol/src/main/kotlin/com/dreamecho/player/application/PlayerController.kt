package com.dreamecho.player.application

import com.dreamecho.player.domain.*
import com.dreamecho.player.ports.PlayerPort
import java.security.SecureRandom
import java.time.Instant

data class PlayerView(
    val connected: Boolean,
    val world: WorldSession?,
    val operation: OperationView?,
    val quote: QuoteOffer?,
    val cue: DisplayCue?,
    val message: String,
    val worldCreationPending: Boolean,
    val quoteCreationPending: Boolean,
    val presentationExpiresAtMillis: Long?,
    val resourceAuthorized: Boolean = true,
    val stage: StaticStageSnapshot? = null,
    val hasNextPage: Boolean = false,
)

/**
 * All mutations come from explicit player confirmation. Refresh and inspect use read-only Core
 * endpoints and cannot trigger generation or a new charge.
 */
class PlayerController(
    private val sessions: SessionAccess,
    private val api: PlayerPort,
    private val contentVersion: String,
    private val now: () -> Instant = Instant::now,
) {
    private val stateLock = Any()
    private val boundSession = sessions.capture()
    private val operations = OperationQueue(sessions, api)
    private var world: WorldSession? = null
    private var operation: OperationView? = null
    private var offer: QuoteOffer? = null
    private var offeredText: String? = null
    private var playback: PresentationSession? = null
    private var cue: DisplayCue? = null
    private var message = "Connect a trusted development session."
    private var pendingWorldKey: String? = null
    private var pendingWorldHash: String? = null

    private data class PendingQuote(
        val world: WorldSession,
        val text: String,
        val key: String,
        val fingerprint: String,
    )

    private var pendingQuote: PendingQuote? = null
    private var resourceAuthorized = true

    init {
        if (!validHash(contentVersion)) throw ProtocolViolation()
        val binding = boundSession
        sessions.track(binding) {
            api.close()
            synchronized(stateLock) {
                playback?.dispose()
                playback = null
                cue = null
                world = null
                operation = null
                offer = null
                offeredText = null
                pendingWorldKey = null
                pendingWorldHash = null
                pendingQuote = null
                resourceAuthorized = false
                message = "Session disconnected; private playback cleared."
            }
        }
    }

    fun view(): PlayerView =
        synchronized(stateLock) {
            try {
                sessions.requireCurrent(boundSession)
            } catch (_: Exception) {
                return PlayerView(
                    false,
                    null,
                    null,
                    null,
                    null,
                    "Session disconnected; private playback cleared.",
                    false,
                    false,
                    null,
                )
            }
            if (playback?.leaseCurrent(now()) == false) {
                playback?.dispose()
                playback = null
                cue = null
                message = "Playback authorization expired. Refresh the original result."
            }
            PlayerView(
                true,
                world,
                operation,
                offer,
                cue,
                message,
                pendingWorldKey != null,
                pendingQuote != null,
                playback?.leaseDeadlineMillis(),
                resourceAuthorized,
                playback?.stage(now()),
                playback?.hasNext(now()) == true,
            )
        }

    fun enterWorld() {
        val binding = requireBinding()
        val body = api.worldRequest(contentVersion)
        val key = withCurrentState {
            if (world != null || pendingWorldKey != null)
                throw ProtocolViolation("Inspect the original world creation first")
            newId("idempotency").also {
                pendingWorldKey = it
                pendingWorldHash = api.worldFingerprint(body)
            }
        }
        try {
            val created = api.createWorld(body, key, sessions.authorize(binding))
            sessions.requireCurrent(binding)
            withCurrentState {
                if (created.contentVersion != contentVersion) throw ProtocolViolation()
                world = created
                pendingWorldKey = null
                pendingWorldHash = null
                message = "Your world is ready. Write a line to receive a quote."
            }
        } catch (_: Exception) {
            try {
                sessions.requireCurrent(binding)
            } catch (_: Exception) {
                return
            }
            withCurrentState {
                message = "World creation outcome is unknown. Inspect the original request."
            }
        }
    }

    fun requestQuote(text: String): QuoteOffer {
        if (text.isBlank() || text.length > 8192) throw ProtocolViolation()
        val binding = requireBinding()
        val pending = withCurrentState {
            if (pendingQuote != null) throw ProtocolViolation("Inspect the original quote first")
            if (operation?.state !in setOf(null, OperationState.COMMITTED, OperationState.ABORTED))
                throw ProtocolViolation("Inspect the original turn first")
            val original = world ?: throw ProtocolViolation()
            PendingQuote(
                    original,
                    text,
                    newId("idempotency"),
                    api.quoteRequestFingerprint(original, text),
                )
                .also {
                    pendingQuote = it
                    offer = null
                    offeredText = null
                }
        }
        val original = pending.world
        val quote =
            try {
                api.quote(
                    binding.owner,
                    original,
                    text,
                    pending.key,
                    sessions.authorize(binding),
                )
            } catch (e: Exception) {
                try {
                    sessions.requireCurrent(binding)
                } catch (_: Exception) {
                    throw e
                }
                withCurrentState {
                    message = "Quote outcome is unknown. Inspect the original quote."
                }
                throw e
            }
        sessions.requireCurrent(binding)
        quote.acceptance.requireMatch(
            binding.owner,
            original.branchId,
            original.revision,
            api.actionFingerprint(original, text),
            System.currentTimeMillis(),
        )
        withCurrentState {
            if (world != original) throw ProtocolViolation()
            offer = quote
            pendingQuote = null
            offeredText = text
            message =
                "Confirm ${quote.acceptance.creditUnits} DreamEcho credit(s) to send this line."
        }
        return quote
    }

    fun confirmQuote() {
        val binding = requireBinding()
        val pending = withCurrentState {
            Triple(
                world ?: throw ProtocolViolation(),
                offer ?: throw ProtocolViolation(),
                offeredText ?: throw ProtocolViolation(),
            )
        }
        val (original, quote, text) = pending
        quote.acceptance.requireMatch(
            binding.owner,
            original.branchId,
            original.revision,
            api.actionFingerprint(original, text),
            System.currentTimeMillis(),
        )
        val clientMessage = newId("clientmsg")
        val body = api.turnBody(original, text, quote, clientMessage)
        val queued =
            operations.enqueue(original.branchId, newId("idempotency"), clientMessage, body)
        withCurrentState {
            operation = queued
            offer = null
            offeredText = null
            playback?.dispose()
            playback = null
            cue = null
            message = "Sending the original turn."
        }
        val sent = operations.send(queued.localId)
        withCurrentState {
            if (sent.state == OperationState.DISPOSED) return
            operation = sent
            message =
                if (sent.state == OperationState.ACCEPTED)
                    "Core accepted the turn. Waiting for a committed result."
                else "Outcome unknown. Inspect the original operation; no resend will occur."
        }
    }

    fun confirmationText(): String = withCurrentState {
        sessions.requireCurrent(boundSession)
        if (offer == null) throw ProtocolViolation()
        offeredText ?: throw ProtocolViolation()
    }

    fun inspect() {
        val binding = requireBinding()
        val worldQuery = withCurrentState { pendingWorldKey?.let { it to pendingWorldHash!! } }
        if (worldQuery != null) {
            val located =
                api.inspectWorld(worldQuery.first, worldQuery.second, sessions.authorize(binding))
            sessions.requireCurrent(binding)
            withCurrentState {
                if (located != null) {
                    if (located.contentVersion != contentVersion) throw ProtocolViolation()
                    world = located
                    pendingWorldKey = null
                    pendingWorldHash = null
                    message = "Original world receipt recovered."
                } else message = "Original world is not located yet; this does not prove rollback."
            }
            return
        }
        val quoteQuery = withCurrentState { pendingQuote }
        if (quoteQuery != null) {
            val located =
                api.inspectQuote(
                    binding.owner,
                    quoteQuery.world,
                    quoteQuery.text,
                    quoteQuery.key,
                    quoteQuery.fingerprint,
                    sessions.authorize(binding),
                )
            sessions.requireCurrent(binding)
            withCurrentState {
                if (pendingQuote != quoteQuery) throw ProtocolViolation()
                if (located == null) {
                    message = "Original quote is not located yet; no new quote will be written."
                } else {
                    val a = located.acceptance
                    if (
                        a.owner != binding.owner ||
                            a.branchId != quoteQuery.world.branchId ||
                            a.expectedRevision != quoteQuery.world.revision ||
                            a.actionFingerprint !=
                                api.actionFingerprint(quoteQuery.world, quoteQuery.text)
                    )
                        throw ProtocolViolation()
                    pendingQuote = null
                    if (located.acceptance.expiresAtMillis > System.currentTimeMillis()) {
                        offer = located
                        offeredText = quoteQuery.text
                        message = "Original quote recovered. Review its price before confirming."
                    } else {
                        offer = null
                        offeredText = null
                        message =
                            "Original quote recovered and expired. You may request a new quote."
                    }
                }
            }
            return
        }
        val current = withCurrentState { operation ?: throw ProtocolViolation() }
        val recovered = operations.recover(current.localId)
        sessions.requireCurrent(binding)
        withCurrentState {
            operation = recovered
            message =
                if (recovered.state == OperationState.UNKNOWN) "Original outcome remains unknown."
                else "Original identity inspected."
        }
        if (recovered.accepted != null) refresh()
    }

    fun refresh() {
        try {
            refreshChecked()
        } catch (e: Exception) {
            try {
                withCurrentState {
                    playback?.dispose()
                    playback = null
                    cue = null
                    message = "Playback hidden while current read permission is unavailable."
                }
            } catch (_: Exception) {}
            throw e
        }
    }

    private fun refreshChecked() {
        val binding = requireBinding()
        val original = withCurrentState { operation?.accepted ?: return }
        val snapshot = api.readRun(original.runId, sessions.authorize(binding))
        sessions.requireCurrent(binding)
        if (snapshot.accepted != original || snapshot.identity.owner != binding.owner)
            throw ProtocolViolation()
        val view = operations.view(withCurrentState { operation!!.localId })
        if (snapshot.identity.payloadHash.isBlank()) throw ProtocolViolation()
        operations.verifyOriginal(view.localId, snapshot.identity, snapshot.accepted)
        // Recovery verifies all original business bindings before a terminal can
        // unlock the next write. A bare Run status never replaces that proof.
        if (snapshot.terminal != null) {
            val recovered = operations.recover(view.localId)
            sessions.requireCurrent(binding)
            withCurrentState { operation = recovered }
        }
        val proof = snapshot.presentation
        if (proof == null) {
            withCurrentState {
                message =
                    if (
                        snapshot.status in
                            setOf("failed", "cancelled", "conflicted", "expired", "rejected")
                    )
                        "Turn ended without a committed scene. The original receipt remains available."
                    else "Waiting for the original turn result."
            }
            return
        }
        val prior = withCurrentState {
            val current = playback
            if (current != null && !current.leaseCurrent(now())) {
                current.dispose()
                playback = null
                cue = null
            }
            playback
        }
        if (prior != null) {
            prior.update(proof)
            if (proof.bodyAvailability != "available") {
                withCurrentState {
                    cue = null
                    message =
                        "This result was withdrawn. Its accounting receipt is still available."
                }
                return
            }
        }
        withCurrentState { world = world?.copy(revision = proof.worldRevision) }
        if (proof.bodyAvailability != "available") return
        if (prior == null) {
            val response = api.presentation(proof, sessions.authorize(binding))
            sessions.requireCurrent(binding)
            if (response == null) {
                withCurrentState {
                    message = "Playback is unavailable or requires an upgraded native reader."
                }
                return
            }
            val currentWorld = withCurrentState { world ?: throw ProtocolViolation() }
            val next =
                PresentationSession(
                    proof,
                    currentWorld.instanceId,
                    currentWorld.branchId,
                    currentWorld.contentVersion,
                )
            next.admit(response.first, response.second, now())
            sessions.requireCurrent(binding)
            withCurrentState {
                playback = next
                cue = next.next(now())
                message = "Playing the approved committed scene."
            }
        }
    }

    fun advance() {
        val binding = requireBinding()
        withCurrentState {
            sessions.requireCurrent(binding)
            cue = playback?.next(now())
        }
    }

    fun disconnect() {
        sessions.clearIfCurrent(boundSession)
    }

    fun denyResource() =
        synchronized(stateLock) {
            try {
                sessions.requireCurrent(boundSession)
            } catch (_: Exception) {
                return@synchronized
            }
            resourceAuthorized = false
            playback?.dispose()
            playback = null
            cue = null
            offer = null
            offeredText = null
            pendingQuote = null
            message =
                "Story access is unavailable. Private playback was cleared; the account session remains connected."
        }

    private fun requireBinding(): SessionBinding {
        sessions.requireCurrent(boundSession)
        return boundSession
    }

    private inline fun <T> withCurrentState(block: () -> T): T =
        synchronized(stateLock) {
            sessions.requireCurrent(boundSession)
            if (!resourceAuthorized)
                throw ProtocolViolation("DreamEcho resource access is unavailable")
            block()
        }

    companion object {
        private val random = SecureRandom()

        fun newId(kind: String): String {
            val b = ByteArray(16)
            random.nextBytes(b)
            val alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
            var acc = 0
            var bits = 0
            val out = StringBuilder()
            for (byte in b) {
                acc = (acc shl 8) or (byte.toInt() and 255)
                bits += 8
                while (bits >= 5) {
                    bits -= 5
                    out.append(alphabet[(acc ushr bits) and 31])
                }
            }
            if (bits > 0) out.append(alphabet[(acc shl (5 - bits)) and 31])
            return "de_${kind}_$out"
        }
    }
}
