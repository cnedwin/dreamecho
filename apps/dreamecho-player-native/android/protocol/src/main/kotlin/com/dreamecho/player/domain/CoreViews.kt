package com.dreamecho.player.domain

data class WorldSession(
    val instanceId: String,
    val branchId: String,
    val revision: Long,
    val contentVersion: String,
) {
    init {
        requireProtocol(
            validId(instanceId, "instance") &&
                validId(branchId, "branch") &&
                validCounter(revision) &&
                validHash(contentVersion)
        )
    }
}

data class QuoteOffer(val acceptance: QuoteAcceptance, val priceVersion: String) {
    init {
        requireProtocol(validHash(priceVersion))
    }
}

data class RunSnapshot(
    val identity: OriginalIdentity,
    val accepted: AcceptedTurn,
    val worldRevision: Long,
    val status: String,
    val terminal: TerminalProof?,
    val presentation: RunProof?,
)
