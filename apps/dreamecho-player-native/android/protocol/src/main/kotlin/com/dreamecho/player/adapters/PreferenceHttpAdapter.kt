package com.dreamecho.player.adapters

import com.dreamecho.player.contracts.DreamEchoRoutes
import com.dreamecho.player.domain.*
import com.dreamecho.player.ports.PreferencePort
import kotlinx.serialization.json.*

class PreferenceHttpAdapter(private val transport: HttpTransport, private val owner: Owner) :
    PreferencePort {
    private val codec = PreferenceCodec()

    override fun current(authorization: String) =
        codec.current(
            transport.request(
                DreamEchoRoutes.getCurrentProfiles.method,
                DreamEchoRoutes.getCurrentProfiles.path(),
                null,
                authorization,
            ),
            owner,
        )

    override fun prepare(
        owner: Owner,
        current: CurrentPreference,
        text: String,
        correction: Boolean,
        key: String,
    ): OriginalPreference {
        if (owner != this.owner) throw ProtocolViolation()
        return codec.prepare(owner, current, text, correction, key)
    }

    override fun prepareForget(
        owner: Owner,
        current: CurrentPreference,
        key: String,
    ): OriginalPreference {
        if (owner != this.owner) throw ProtocolViolation()
        return codec.prepareForget(owner, current, key)
    }

    override fun submit(
        original: OriginalPreference,
        authorization: String,
    ): PreferenceCommandReceipt {
        if (original.owner != owner || original.canonicalBody == null) throw ProtocolViolation()
        val route =
            when (original.operationType) {
                "profile.preference.set" -> DreamEchoRoutes.setExplicitPreference
                "profile.correct" -> DreamEchoRoutes.correctProfile
                "profile.preference.forget" -> DreamEchoRoutes.forgetExplicitPreference
                else -> throw ProtocolViolation()
            }
        val raw =
            try {
                transport.request(
                    route.method,
                    route.path(),
                    original.canonicalBody,
                    authorization,
                    original.key,
                )
            } catch (failure: CoreHttpFailure) {
                if (failure.status in setOf(400, 403, 409, 422)) throw PreferenceRejected()
                throw failure
            }
        return codec.commandReceipt(raw, original)
    }

    override fun recover(
        original: OriginalPreference,
        authorization: String,
    ): PreferenceCommandReceipt? {
        if (original.owner != owner) throw ProtocolViolation()
        val body = buildJsonObject {
            put("operationType", original.operationType)
            put("idempotencyKey", original.key)
            put("requestFingerprint", original.fingerprint)
        }
        return codec.recovered(
            transport.request(
                DreamEchoRoutes.readExplicitPreferenceCommand.method,
                DreamEchoRoutes.readExplicitPreferenceCommand.path(),
                body.toString(),
                authorization,
            ),
            original,
        )
    }

    override fun source(address: AddressPreference, authorization: String) =
        codec.source(
            transport.request(
                DreamEchoRoutes.readExplicitPreferenceSource.method,
                DreamEchoRoutes.readExplicitPreferenceSource.path(),
                codec.sourceQuery(address),
                authorization,
            ),
            address,
        )

    override fun close() = transport.close()
}
