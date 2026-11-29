package com.dreamecho.player.domain

class ProtocolViolation(message: String = "DreamEcho protocol rejected the operation") :
    IllegalStateException(message)

internal fun requireProtocol(value: Boolean) {
    if (!value) throw ProtocolViolation()
}

fun validId(value: String, kind: String) =
    Regex("^de_${kind}_[0-9a-hjkmnp-tv-z]{26}$").matches(value)

fun validCounter(value: Long) = value in 0..9007199254740991L

fun validHash(value: String) = Regex("^sha256:[0-9a-f]{64}$").matches(value)

data class Owner(val principalId: String, val sessionEpoch: Long) {
    init {
        requireProtocol(validId(principalId, "principal") && validCounter(sessionEpoch))
    }
}

data class AcceptedTurn(val operationId: String, val runId: String, val turnId: String) {
    init {
        requireProtocol(
            validId(operationId, "operation") && validId(runId, "run") && validId(turnId, "turn")
        )
    }
}

data class OriginalTurn(
    val localId: String,
    val owner: Owner,
    val branchId: String,
    val idempotencyKey: String,
    val clientMessageId: String,
    val payloadHash: String,
    val canonicalBody: String,
) {
    override fun toString() = "OriginalTurn(localId=$localId, body=redacted)"
}

data class RecoveryQuery(
    val owner: Owner,
    val branchId: String,
    val idempotencyKey: String,
    val payloadHash: String,
)

data class OriginalIdentity(
    val owner: Owner,
    val branchId: String,
    val idempotencyKey: String,
    val payloadHash: String,
    val operationId: String,
)

sealed interface Recovery {
    data object NotLocated : Recovery

    data class Located(
        val identity: OriginalIdentity,
        val accepted: AcceptedTurn,
        val terminal: TerminalProof? = null,
    ) : Recovery
}

data class TerminalProof(val outcome: String, val receiptId: String, val digest: String) {
    init {
        requireProtocol(
            outcome in setOf("committed", "aborted") &&
                validHash(digest) &&
                validId(receiptId, if (outcome == "committed") "receipt" else "abortdecision")
        )
    }
}

enum class OperationState {
    QUEUED,
    SENDING,
    UNKNOWN,
    ACCEPTED,
    COMMITTED,
    ABORTED,
    DISPOSED,
}

data class OperationView(
    val localId: String,
    val state: OperationState,
    val accepted: AcceptedTurn?,
    val terminal: TerminalProof?,
)

data class QuoteAcceptance(
    val owner: Owner,
    val branchId: String,
    val expectedRevision: Long,
    val actionFingerprint: String,
    val quoteId: String,
    val creditUnits: String,
    val expiresAtMillis: Long,
) {
    init {
        requireProtocol(
            validId(branchId, "branch") &&
                validCounter(expectedRevision) &&
                validHash(actionFingerprint) &&
                validId(quoteId, "quote") &&
                Regex("^(0|[1-9][0-9]{0,17})$").matches(creditUnits)
        )
    }

    fun requireMatch(
        current: Owner,
        branch: String,
        revision: Long,
        fingerprint: String,
        nowMillis: Long,
    ) {
        requireProtocol(
            owner == current &&
                branchId == branch &&
                expectedRevision == revision &&
                actionFingerprint == fingerprint &&
                nowMillis < expiresAtMillis
        )
    }
}
