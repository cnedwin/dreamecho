package com.dreamecho.player.domain

/** Account preference values never become a story persona or a character identity. */
fun validAddress(text: String): Boolean {
    var index = 0
    var scalars = 0
    var bytes = 0
    var hasVisibleValue = false
    while (index < text.length) {
        val first = text[index++]
        val scalar =
            if (first.isHighSurrogate()) {
                if (index >= text.length || !text[index].isLowSurrogate()) return false
                val low = text[index++]
                0x10000 + ((first.code - 0xd800) shl 10) + low.code - 0xdc00
            } else {
                if (first.isLowSurrogate()) return false
                first.code
            }
        if (scalar < 32 || scalar == 127) return false
        scalars++
        bytes +=
            when {
                scalar < 128 -> 1
                scalar < 2048 -> 2
                scalar < 65536 -> 3
                else -> 4
            }
        if (scalars > 80 || bytes > 320) return false
        if (
            scalar !in 9..13 &&
                scalar !in 0x2000..0x200a &&
                scalar !in setOf(0x20, 0x85, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000)
        )
            hasVisibleValue = true
    }
    return scalars > 0 && hasVisibleValue
}

data class AccountGovernance(
    val scopeRevision: Long,
    val sourceEpoch: Long,
    val deletionEpoch: Long,
    val suppressionEpoch: Long,
    val purposeControlRevision: Long,
    val permissionRevision: Long,
) {
    fun values() =
        listOf(
            scopeRevision,
            sourceEpoch,
            deletionEpoch,
            suppressionEpoch,
            purposeControlRevision,
            permissionRevision,
        )

    init {
        requireProtocol(values().all(::validCounter))
    }

    fun dominates(previous: AccountGovernance) =
        values().zip(previous.values()).all { pair -> pair.first >= pair.second }
}

data class AccountSourceRef(
    val sourceId: String,
    val sourceRevision: Long,
    val contentHash: String,
    val governance: AccountGovernance,
) {
    init {
        requireProtocol(
            validId(sourceId, "source") && sourceRevision == 1L && validHash(contentHash)
        )
    }
}

data class AddressPreference(
    val factId: String,
    val source: AccountSourceRef,
    val text: String,
    val recordedAt: String,
) {
    init {
        requireProtocol(validId(factId, "fact") && validAddress(text))
    }

    override fun toString() = "AddressPreference(redacted)"
}

data class CurrentPreference(
    val owner: Owner,
    val tenantId: String?,
    val profileId: String?,
    val revision: Long,
    val sourceSequence: Long,
    val governance: AccountGovernance,
    val cutoffAt: String,
    val address: AddressPreference?,
    val availability: String = if (revision == 0L) "not_initialized" else "available",
) {
    override fun toString() = "CurrentPreference(revision=$revision, body=redacted)"
}

data class OriginalPreference(
    val owner: Owner,
    val operationType: String,
    val key: String,
    val fingerprint: String,
    val expectedRevision: Long,
    val previousFactId: String?,
    val previousSource: AccountSourceRef?,
    val valueHash: String,
    val canonicalBody: String?,
) {
    override fun toString() = "OriginalPreference(operationType=$operationType, body=redacted)"
}

sealed interface PreferenceCommandReceipt {
    val operationId: String
    val operationType: String
    val key: String
    val fingerprint: String
    val previousRevision: Long
    val revision: Long
    val createdAt: String
}

data class PreferenceReceipt(
    override val operationId: String,
    override val operationType: String,
    override val key: String,
    override val fingerprint: String,
    override val previousRevision: Long,
    override val revision: Long,
    val factId: String,
    val sourceId: String,
    val supersededFactIds: List<String>,
    val suppressionIds: List<String>,
    override val createdAt: String,
) : PreferenceCommandReceipt

data class PreferenceForgetReceipt(
    override val operationId: String,
    override val operationType: String,
    override val key: String,
    override val fingerprint: String,
    override val previousRevision: Long,
    override val revision: Long,
    val erasedFactId: String,
    val erasedSourceId: String,
    val suppressionId: String,
    override val createdAt: String,
) : PreferenceCommandReceipt

data class AddressSource(
    val factId: String,
    val source: AccountSourceRef,
    val text: String,
    val recordedAt: String,
) {
    override fun toString() = "AddressSource(redacted)"
}

data class PreferenceForgetTarget(
    val factId: String,
    val revision: Long,
    val source: AccountSourceRef,
)

class PreferenceRejected : IllegalStateException("DreamEcho preference write was rejected")

enum class PreferencePhase {
    READY,
    SAVING,
    UNKNOWN,
    SAVED,
    REJECTED,
    DISCONNECTED,
}

data class PreferenceView(
    val connected: Boolean,
    val current: CurrentPreference?,
    val phase: PreferencePhase,
    val reading: Boolean,
    val receipt: PreferenceCommandReceipt?,
    val source: AddressSource?,
    val message: String,
)
