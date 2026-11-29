package com.dreamecho.player.adapters

import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import java.io.File
import kotlinx.serialization.json.*

/** Emits only original synthetic wire cases from the actual native encoders. */
object ContractFixtureExporter {
    @JvmStatic
    fun main(args: Array<String>) {
        val output = File(args.singleOrNull() ?: throw ProtocolViolation())
        fun id(kind: String) = "de_${kind}_" + "0".repeat(26)
        val hash = "sha256:" + "a".repeat(64)
        val world = WorldSession(id("instance"), id("branch"), 0, hash)
        val quote =
            QuoteOffer(
                QuoteAcceptance(
                    Owner(id("principal"), 0),
                    world.branchId,
                    0,
                    hash,
                    id("quote"),
                    "1",
                    Long.MAX_VALUE,
                ),
                hash,
            )
        val api = CoreHttpAdapter(HttpTransport(Endpoint("https://core.example.invalid", false)))
        val preferenceCodec = PreferenceCodec()
        val preferenceOwner = Owner(id("principal"), 0)
        val zeroGov = AccountGovernance(0, 0, 0, 0, 0, 0)
        val emptyProfile =
            CurrentPreference(
                preferenceOwner,
                null,
                null,
                0,
                0,
                zeroGov,
                "2026-10-31T02:00:00Z",
                null,
            )
        val setting =
            preferenceCodec.prepare(
                preferenceOwner,
                emptyProfile,
                "小雨🌙",
                false,
                "address_setting_key_0001",
            )
        val currentGov = AccountGovernance(1, 1, 0, 0, 0, 0)
        val preference =
            AddressPreference(
                id("fact"),
                AccountSourceRef(id("source"), 1, preferenceCodec.sourceHash("小雨🌙"), currentGov),
                "小雨🌙",
                "2026-10-31T02:00:00Z",
            )
        val profile =
            CurrentPreference(
                preferenceOwner,
                id("tenant"),
                id("profile"),
                1,
                1,
                currentGov,
                "2026-10-31T02:00:00Z",
                preference,
            )
        val correction =
            preferenceCodec.prepare(
                preferenceOwner,
                profile,
                "Edwin",
                true,
                "address_correction_key_0001",
            )
        val forget =
            preferenceCodec.prepareForget(preferenceOwner, profile, "address_forget_key_0001")
        val cases =
            listOf(
                "ClientCapabilities" to NativeCapabilities.json().toString(),
                "CreateWorldInstanceRequest" to api.worldRequest(hash),
                "CreateActionQuoteRequest" to api.quoteRequest(world, "Native contract fixture."),
                "CreateTurnRequest" to
                    api.turnBody(world, "Native contract fixture.", quote, id("clientmsg")),
                "ExplicitPreferenceSettingRequest" to
                    (setting.canonicalBody ?: throw ProtocolViolation()),
                "ProfileCorrectionRequest" to
                    (correction.canonicalBody ?: throw ProtocolViolation()),
                "ExplicitPreferenceSourceReadQuery" to preferenceCodec.sourceQuery(preference),
                "ExplicitPreferenceForgetRequest" to
                    (forget.canonicalBody ?: throw ProtocolViolation()),
            )
        val result = buildJsonArray {
            for ((definition, raw) in cases) add(
                buildJsonObject {
                    put("definition", definition)
                    put("document", WireJson.parse(raw))
                    put("canonicalHash", WireJson.hash(raw))
                }
            )
        }
        output.parentFile.mkdirs()
        output.writeText(result.toString(), Charsets.UTF_8)
        api.close()
        println("Native public contract fixtures exported: ${cases.size}")
    }
}
