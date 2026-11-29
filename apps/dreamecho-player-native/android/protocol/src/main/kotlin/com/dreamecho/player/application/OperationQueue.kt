package com.dreamecho.player.application

import com.dreamecho.player.domain.*
import com.dreamecho.player.ports.OperationPort
import kotlinx.serialization.json.*

/** A failed/missing ACK grants read-only inspection, never another write. */
class OperationQueue(private val sessions: SessionAccess, private val port: OperationPort) {
    private class Entry(
        var request: OriginalTurn,
        val binding: SessionBinding,
        var body: String,
        var state: OperationState = OperationState.QUEUED,
        var accepted: AcceptedTurn? = null,
        var proof: TerminalProof? = null,
    )

    private val entries = linkedMapOf<String, Entry>()
    private val keys = mutableSetOf<String>()
    private var nextId = 0L

    @Synchronized
    fun enqueue(branch: String, key: String, clientMessage: String, body: String): OperationView {
        val binding = sessions.capture()
        if (
            !validId(branch, "branch") ||
                !validId(clientMessage, "clientmsg") ||
                key.length !in 1..128 ||
                key.any { letter -> letter.code < 32 }
        )
            throw ProtocolViolation()
        if (
            entries.values.any { pending ->
                pending.binding === binding &&
                    pending.request.branchId == branch &&
                    pending.state !in
                        setOf(
                            OperationState.COMMITTED,
                            OperationState.ABORTED,
                            OperationState.DISPOSED,
                        )
            }
        )
            throw ProtocolViolation("Inspect the original unresolved turn first")
        val keyIdentity = "${binding.owner.principalId}\u0000turn.create\u0000$key"
        if (!keys.add(keyIdentity)) throw ProtocolViolation()
        val canonical = WireJson.canonical(body)
        val fingerprint =
            WireJson.hash(
                buildJsonObject {
                    put("fingerprintVersion", "1")
                    put("operationType", "turn.create")
                    put("targetId", branch)
                    put("body", WireJson.parse(canonical))
                }
                    .toString()
            )
        val request =
            OriginalTurn(
                "dreamecho-local-${++nextId}",
                binding.owner,
                branch,
                key,
                clientMessage,
                fingerprint,
                canonical,
            )
        val entry = Entry(request, binding, canonical)
        try {
            sessions.track(binding) {
                synchronized(this) {
                    entry.state = OperationState.DISPOSED
                    entry.body = ""
                    entry.request = entry.request.copy(canonicalBody = "")
                    entry.accepted = null
                    entry.proof = null
                }
            }
        } catch (e: Exception) {
            entry.body = ""
            entry.request = entry.request.copy(canonicalBody = "")
            entry.state = OperationState.DISPOSED
            keys.remove(keyIdentity)
            throw e
        }
        entries[request.localId] = entry
        return snapshot(entry)
    }

    @Synchronized fun view(localId: String) = snapshot(entry(localId))

    @Synchronized
    fun verifyOriginal(localId: String, identity: OriginalIdentity, accepted: AcceptedTurn) {
        val e = entry(localId)
        sessions.requireCurrent(e.binding)
        if (
            identity.owner != e.request.owner ||
                identity.branchId != e.request.branchId ||
                identity.idempotencyKey != e.request.idempotencyKey ||
                identity.payloadHash != e.request.payloadHash ||
                identity.operationId != accepted.operationId ||
                e.accepted?.let { it != accepted } == true
        )
            throw ProtocolViolation()
    }

    fun send(localId: String): OperationView {
        val entry =
            synchronized(this) {
                val e = entry(localId)
                sessions.requireCurrent(e.binding)
                if (e.state != OperationState.QUEUED)
                    throw ProtocolViolation("Only original inspection is permitted")
                e.state = OperationState.SENDING
                e
            }
        try {
            val accepted =
                port.createTurn(
                    entry.request.copy(canonicalBody = entry.body),
                    sessions.authorize(entry.binding),
                )
            synchronized(this) {
                sessions.requireCurrent(entry.binding)
                if (entry.state != OperationState.SENDING) throw ProtocolViolation()
                entry.accepted = accepted
                entry.state = OperationState.ACCEPTED
                entry.body = ""
                entry.request = entry.request.copy(canonicalBody = "")
            }
        } catch (_: Exception) {
            synchronized(this) {
                if (entry.state != OperationState.DISPOSED) entry.state = OperationState.UNKNOWN
            }
        } finally {
            synchronized(this) {
                entry.body = ""
                entry.request = entry.request.copy(canonicalBody = "")
            }
        }
        return synchronized(this) { snapshot(entry) }
    }

    fun recover(localId: String): OperationView {
        val entry =
            synchronized(this) {
                val e = entry(localId)
                sessions.requireCurrent(e.binding)
                if (e.state in setOf(OperationState.COMMITTED, OperationState.ABORTED))
                    return snapshot(e)
                if (e.state !in setOf(OperationState.UNKNOWN, OperationState.ACCEPTED))
                    throw ProtocolViolation()
                e
            }
        val query =
            RecoveryQuery(
                entry.request.owner,
                entry.request.branchId,
                entry.request.idempotencyKey,
                entry.request.payloadHash,
            )
        try {
            val recovery = port.recover(query, sessions.authorize(entry.binding))
            synchronized(this) {
                sessions.requireCurrent(entry.binding)
                if (recovery is Recovery.Located) {
                    val i = recovery.identity
                    if (
                        i.owner != entry.request.owner ||
                            i.branchId != entry.request.branchId ||
                            i.idempotencyKey != entry.request.idempotencyKey ||
                            i.payloadHash != entry.request.payloadHash ||
                            i.operationId != recovery.accepted.operationId ||
                            entry.accepted?.let { it != recovery.accepted } == true
                    )
                        throw ProtocolViolation()
                    if (entry.proof != null && recovery.terminal != entry.proof) {
                        if (recovery.terminal == null) return snapshot(entry)
                        throw ProtocolViolation()
                    }
                    entry.accepted = recovery.accepted
                    if (recovery.terminal != null) {
                        entry.proof = recovery.terminal
                        entry.state =
                            if (recovery.terminal.outcome == "committed") OperationState.COMMITTED
                            else OperationState.ABORTED
                        entry.body = ""
                    } else if (entry.proof == null) entry.state = OperationState.ACCEPTED
                }
            }
        } catch (_: Exception) {
            /* An invalid or absent read cannot change original write knowledge. */
        }
        return synchronized(this) { snapshot(entry) }
    }

    private fun entry(id: String) = entries[id] ?: throw ProtocolViolation()

    private fun snapshot(e: Entry) = OperationView(e.request.localId, e.state, e.accepted, e.proof)
}
