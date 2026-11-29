package com.dreamecho.player.application

import com.dreamecho.player.domain.*
import com.dreamecho.player.ports.PreferencePort

/** A separate account-only state machine. A latest view is never an original-command receipt. */
class PreferenceController(private val sessions: SessionAccess, private val api: PreferencePort) {
    private val stateLock = Any()
    private val binding = sessions.capture()
    private var current: CurrentPreference? = null

    private data class AddressStamp(
        val factId: String,
        val source: AccountSourceRef,
        val recordedAt: String,
    )

    private data class ViewStamp(
        val owner: Owner,
        val tenantId: String?,
        val profileId: String?,
        val revision: Long,
        val sourceSequence: Long,
        val governance: AccountGovernance,
        val cutoffAt: String,
        val availability: String,
        val address: AddressStamp?,
    )

    private var witness: ViewStamp? = null
    private var phase = PreferencePhase.READY
    private var reading = false
    private var original: OriginalPreference? = null
    private var receipt: PreferenceCommandReceipt? = null
    private var source: AddressSource? = null
    private var message = "Read the current account preference before saving."

    private data class SourceIdentity(val sourceId: String, val revision: Long)

    private val retired = mutableMapOf<SourceIdentity, AccountSourceRef>()
    private var minimumRevision = 0L

    init {
        sessions.track(binding) {
            api.close()
            synchronized(stateLock) {
                current = null
                witness = null
                original = null
                receipt = null
                source = null
                retired.clear()
                reading = false
                phase = PreferencePhase.DISCONNECTED
                message = "Account disconnected; private preferences cleared."
            }
        }
    }

    fun view(): PreferenceView =
        synchronized(stateLock) {
            try {
                sessions.requireCurrent(binding)
            } catch (_: Exception) {
                return PreferenceView(
                    false,
                    null,
                    PreferencePhase.DISCONNECTED,
                    false,
                    null,
                    null,
                    "Account disconnected; private preferences cleared.",
                )
            }
            PreferenceView(true, current, phase, reading, receipt, source, message)
        }

    fun refresh() = read {
        val next = api.current(sessions.authorize(binding))
        state {
            if (next.owner != binding.owner || next.revision < minimumRevision)
                throw ProtocolViolation()
            if (isRetired(next.address?.source))
                throw ProtocolViolation("Retired account source cannot be restored")
            val prior = witness
            if (prior != null) {
                if (
                    next.revision < prior.revision ||
                        next.sourceSequence < prior.sourceSequence ||
                        next.revision - next.sourceSequence <
                            prior.revision - prior.sourceSequence ||
                        !next.governance.dominates(prior.governance)
                )
                    throw ProtocolViolation()
                val deltaForget =
                    (next.revision - next.sourceSequence) - (prior.revision - prior.sourceSequence)
                val deltaDeletion = next.governance.deletionEpoch - prior.governance.deletionEpoch
                if (
                    deltaForget > deltaDeletion ||
                        (next.revision > prior.revision &&
                            next.availability == "cleared" &&
                            deltaForget == 0L)
                )
                    throw ProtocolViolation()
                if (next.revision == prior.revision && next.revision > 0 && stamp(next) != prior)
                    throw ProtocolViolation()
                if (
                    prior.profileId != null &&
                        (next.profileId != prior.profileId || next.tenantId != prior.tenantId)
                )
                    throw ProtocolViolation()
            }
            val proof = receipt
            if (proof != null && next.revision == proof.revision) {
                verifyCurrentReceipt(next, proof, original ?: throw ProtocolViolation())
            }
            witness = stamp(next)
            current = next
            source = null
            message =
                if (next.revision == 0L) "No account address has been set."
                else "Current account preference read from Core."
        }
    }

    fun save(text: String, correction: Boolean = false) {
        val frame = state {
            if (reading || phase in setOf(PreferencePhase.SAVING, PreferencePhase.UNKNOWN))
                throw ProtocolViolation("Inspect the original preference command first")
            if (!validAddress(text)) throw ProtocolViolation("Use 1 to 80 valid characters")
            val baseline = current ?: throw ProtocolViolation("Read the current preference first")
            val prepared =
                api.prepare(
                    binding.owner,
                    baseline,
                    text,
                    correction,
                    PlayerController.newId("idempotency"),
                )
            if (
                prepared.owner != binding.owner ||
                    prepared.expectedRevision != baseline.revision ||
                    prepared.previousFactId != baseline.address?.factId ||
                    prepared.previousSource != baseline.address?.source ||
                    !validHash(prepared.fingerprint)
            )
                throw ProtocolViolation()
            original = prepared
            receipt = null
            source = null
            phase = PreferencePhase.SAVING
            message = "Sending the original account preference command."
            prepared
        }
        send(frame)
    }

    fun forget(target: PreferenceForgetTarget? = null) {
        val frame = state {
            if (reading || phase in setOf(PreferencePhase.SAVING, PreferencePhase.UNKNOWN))
                throw ProtocolViolation()
            val baseline = current ?: throw ProtocolViolation()
            val address = baseline.address ?: throw ProtocolViolation()
            if (
                target != null &&
                    (target.revision != baseline.revision ||
                        target.factId != address.factId ||
                        target.source != address.source)
            )
                throw ProtocolViolation()
            val prepared =
                api.prepareForget(binding.owner, baseline, PlayerController.newId("idempotency"))
            if (
                prepared.owner != binding.owner ||
                    prepared.operationType != "profile.preference.forget" ||
                    prepared.expectedRevision != baseline.revision ||
                    prepared.previousFactId != address.factId ||
                    prepared.previousSource != address.source ||
                    !validHash(prepared.fingerprint)
            )
                throw ProtocolViolation()
            original = prepared
            receipt = null
            source = null
            phase = PreferencePhase.SAVING
            message = "Sending the original account address withdrawal."
            prepared
        }
        send(frame)
    }

    private fun send(frame: OriginalPreference) {
        try {
            val result = api.submit(frame, sessions.authorize(binding))
            state {
                if (original === frame && phase == PreferencePhase.SAVING) accept(result, frame)
            }
        } catch (_: PreferenceRejected) {
            try {
                state {
                    if (original === frame && phase == PreferencePhase.SAVING) {
                        phase = PreferencePhase.REJECTED
                        original = null
                        current = null
                        source = null
                        message =
                            "Preference rejected. Read the current account before a new explicit edit."
                    }
                }
            } catch (_: Exception) {}
        } catch (_: Exception) {
            try {
                state {
                    if (original === frame && phase == PreferencePhase.SAVING) {
                        original = frame.copy(canonicalBody = null)
                        current = null
                        source = null
                        phase = PreferencePhase.UNKNOWN
                        message =
                            "Outcome unknown. Read the original command; it will not be resent."
                    }
                }
            } catch (_: Exception) {}
        }
    }

    fun recover() = read {
        val frame = state { original ?: throw ProtocolViolation("No original preference command") }
        val result = api.recover(frame, sessions.authorize(binding))
        state {
            if (original !== frame) throw ProtocolViolation()
            if (result == null)
                message = "Original command not located. This does not prove rollback."
            else accept(result, frame)
        }
    }

    fun readSource() = read {
        val expected = state {
            current?.address ?: throw ProtocolViolation("No readable current account source")
        }
        val result = api.source(expected, sessions.authorize(binding))
        state {
            if (result == null) {
                val loaded = current?.address
                if (loaded?.factId == expected.factId && loaded.source == expected.source) {
                    retire(expected.source)
                    current = null
                }
                if (source?.source == expected.source) source = null
                message = "This precise account source is unavailable. Its body was cleared."
            } else {
                if (
                    result.factId != expected.factId ||
                        result.source != expected.source ||
                        result.text != expected.text ||
                        result.recordedAt != expected.recordedAt
                )
                    throw ProtocolViolation()
                if (!isRetired(expected.source) && current?.address == expected) source = result
                message = "Read your own explicit account source."
            }
        }
    }

    fun disconnect() {
        sessions.clearIfCurrent(binding)
    }

    fun denyResource() =
        synchronized(stateLock) {
            try {
                sessions.requireCurrent(binding)
            } catch (_: Exception) {
                return@synchronized
            }
            current = null
            source = null
            message = "Account preference access is unavailable. Its private body was cleared."
        }

    private fun stamp(view: CurrentPreference) =
        ViewStamp(
            view.owner,
            view.tenantId,
            view.profileId,
            view.revision,
            view.sourceSequence,
            view.governance,
            view.cutoffAt,
            view.availability,
            view.address?.let { address ->
                AddressStamp(address.factId, address.source, address.recordedAt)
            },
        )

    private fun accept(result: PreferenceCommandReceipt, frame: OriginalPreference) {
        val expectedSuperseded: List<String> =
            frame.previousFactId?.let { id -> listOf(id) } ?: emptyList()
        if (
            result.operationType != frame.operationType ||
                result.key != frame.key ||
                result.fingerprint != frame.fingerprint ||
                result.previousRevision != frame.expectedRevision ||
                result.revision != frame.expectedRevision + 1
        )
            throw ProtocolViolation()
        when (result) {
            is PreferenceReceipt ->
                if (
                    frame.operationType == "profile.preference.forget" ||
                        result.supersededFactIds != expectedSuperseded ||
                        result.suppressionIds.size != result.supersededFactIds.size
                )
                    throw ProtocolViolation()
            is PreferenceForgetReceipt ->
                if (
                    frame.operationType != "profile.preference.forget" ||
                        result.erasedFactId != frame.previousFactId ||
                        result.erasedSourceId != frame.previousSource?.sourceId ||
                        !validId(result.suppressionId, "suppression")
                )
                    throw ProtocolViolation()
        }
        if (receipt != null && receipt != result) throw ProtocolViolation()
        val projected = current
        if (projected != null && projected.revision == result.revision)
            verifyCurrentReceipt(projected, result, frame)
        receipt = result
        phase = PreferencePhase.SAVED
        minimumRevision = maxOf(minimumRevision, result.revision)
        frame.previousSource?.let { retire(it) }
        if (
            projected == null ||
                projected.revision < result.revision ||
                isRetired(projected.address?.source)
        )
            current = null
        if (
            current == null ||
                isRetired(source?.source) ||
                source?.source != current?.address?.source
        )
            source = null
        original = frame.copy(canonicalBody = null)
        message =
            "Original command receipt verified. Read the current account preference separately."
    }

    private fun retire(reference: AccountSourceRef) {
        val key = SourceIdentity(reference.sourceId, reference.sourceRevision)
        if (key !in retired) retired[key] = reference
    }

    private fun isRetired(reference: AccountSourceRef?): Boolean =
        reference != null && SourceIdentity(reference.sourceId, reference.sourceRevision) in retired

    private fun verifyCurrentReceipt(
        view: CurrentPreference,
        proof: PreferenceCommandReceipt,
        frame: OriginalPreference,
    ) {
        if (view.cutoffAt != proof.createdAt) throw ProtocolViolation()
        when (proof) {
            is PreferenceForgetReceipt ->
                if (view.availability != "cleared" || view.address != null)
                    throw ProtocolViolation()
            is PreferenceReceipt -> {
                val address = view.address ?: throw ProtocolViolation()
                if (
                    view.availability != "available" ||
                        address.factId != proof.factId ||
                        address.source.sourceId != proof.sourceId ||
                        address.recordedAt != proof.createdAt ||
                        address.source.contentHash != frame.valueHash
                )
                    throw ProtocolViolation()
            }
        }
    }

    private fun read(action: () -> Unit) {
        state {
            if (reading || phase == PreferencePhase.SAVING) throw ProtocolViolation()
            reading = true
        }
        try {
            action()
        } catch (failure: Exception) {
            try {
                state {
                    current = null
                    source = null
                    message = "Preference hidden while a verified account read is unavailable."
                }
            } catch (_: Exception) {}
            throw failure
        } finally {
            try {
                state { reading = false }
            } catch (_: Exception) {}
        }
    }

    private inline fun <T> state(action: () -> T): T =
        synchronized(stateLock) {
            sessions.requireCurrent(binding)
            action()
        }
}
