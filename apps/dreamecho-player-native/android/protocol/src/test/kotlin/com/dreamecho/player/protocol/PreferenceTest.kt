package com.dreamecho.player.protocol

import com.dreamecho.player.adapters.*
import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import com.dreamecho.player.ports.PreferencePort
import java.io.File
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

class PreferenceTest {
    private val owner = Owner(id("principal"), 1)
    private val codec = PreferenceCodec()

    private fun id(kind: String, c: Char = '0') = "de_${kind}_" + c.toString().repeat(26)

    private fun fixture(name: String) =
        File(System.getProperty("dreamecho.repository"))
            .resolve("contracts/examples/accepted/$name.json")
            .readText()

    private fun current() = codec.current(fixture("AvailableCurrentProfiles"), owner)

    private fun original(correction: Boolean = false): OriginalPreference {
        val c =
            if (correction) current()
            else codec.current(fixture("UninitializedCurrentProfiles"), owner)
        return codec.prepare(owner, c, "小雨🌙", correction, "address_setting_key_0001")
    }

    @Test
    fun editorAcknowledgementCannotClearLaterEditRejectedInputOrAnotherEditor() {
        val editor = AccountEditGuard()
        val submitted = editor.capture()
        assertFalse(editor.mayClear(submitted, false))
        assertTrue(editor.mayClear(submitted, true))
        editor.changed()
        assertFalse(editor.mayClear(submitted, true))
        val another = AccountEditGuard()
        assertFalse(another.mayClear(editor.capture(), true))
        val active = editor.capture()
        editor.dispose()
        assertFalse(editor.mayClear(active, true))
    }

    @Test
    fun addressUsesScalarsAndNeverRepairsOrNormalizesText() {
        assertTrue(validAddress("🌙".repeat(80)))
        assertTrue(validAddress("  小雨🌙  "))
        assertTrue(validAddress("\ufeff"))
        for (s in
            listOf(
                "",
                "🌙".repeat(81),
                "\ud800",
                "\udfff",
                "x\n",
                "x\u007f",
                "\u0085\u3000",
            )) assertFalse(s.length.toString(), validAddress(s))
        val o = original()
        assertEquals(
            "sha256:c7ac2d5ee85c0ec7bcbf8073acb12d06964ced20e9f1967011159382afa7e121",
            o.fingerprint,
        )
        assertEquals(
            "sha256:7f446faa6f75a3350131c564fc61879b21b2802789248b83921471402ba92eca",
            codec.sourceHash("小雨🌙"),
        )
        assertFalse(o.toString().contains("小雨"))
    }

    @Test
    fun currentValidatesOwnerManifestWatermarkBodyAndNarrowView() {
        val c = current()
        assertEquals("小雨🌙", c.address?.text)
        assertEquals(1, c.revision)
        val base = WireJson.parse(fixture("AvailableCurrentProfiles")).jsonObject
        fun rejected(change: (MutableMap<String, JsonElement>) -> Unit) {
            val p = base.toMutableMap()
            change(p)
            assertThrows(ProtocolViolation::class.java) {
                codec.current(JsonObject(p).toString(), owner)
            }
        }
        rejected { it["profileRevision"] = JsonPrimitive(2) }
        rejected { it["availability"] = JsonPrimitive("not_initialized") }
        rejected { it["privatePersona"] = JsonPrimitive("secret") }
        assertThrows(ProtocolViolation::class.java) {
            codec.current(fixture("AvailableCurrentProfiles").replace("小雨🌙", "forged"), owner)
        }
        assertThrows(ProtocolViolation::class.java) {
            codec.current(fixture("AvailableCurrentProfiles"), Owner(id("principal", '1'), 1))
        }
    }

    @Test
    fun metadataReceiptCannotAcceptAnotherRequestOrInventBody() {
        val o = original()
        val raw = fixture("ExplicitPreferenceSettingReceipt")
        val receipt = codec.receipt(raw, o)
        assertEquals(1, receipt.revision)
        assertThrows(ProtocolViolation::class.java) {
            codec.receipt(raw.replace("address_setting_key_0001", "other-key"), o)
        }
        val p = WireJson.parse(raw).jsonObject.toMutableMap()
        p["value"] = JsonPrimitive("private")
        assertThrows(ProtocolViolation::class.java) { codec.receipt(JsonObject(p).toString(), o) }
    }

    @Test
    fun sourceDecoderBindsEveryGovernanceCounterAndDisallowsUnavailableBody() {
        val expected = current().address!!
        assertEquals(
            expected.text,
            codec.source(fixture("ExplicitPreferenceSourceAvailable"), expected)?.text,
        )
        val raw = fixture("ExplicitPreferenceSourceAvailable")
        for (counter in
            listOf(
                "scopeRevision",
                "sourceEpoch",
                "deletionEpoch",
                "suppressionEpoch",
                "purposeControlRevision",
                "permissionRevision",
            )) {
            val source = WireJson.parse(raw).jsonObject.toMutableMap()
            val ref = source.getValue("source").jsonObject.toMutableMap()
            val governance = ref.getValue("governanceRevision").jsonObject.toMutableMap()
            governance[counter] = JsonPrimitive(governance.getValue(counter).jsonPrimitive.long + 1)
            ref["governanceRevision"] = JsonObject(governance)
            source["source"] = JsonObject(ref)
            assertThrows(ProtocolViolation::class.java) {
                codec.source(JsonObject(source).toString(), expected)
            }
        }
        val unavailable =
            WireJson.parse(fixture("ExplicitPreferenceSourceUnavailable")).jsonObject.toMutableMap()
        unavailable["value"] = buildJsonObject {
            put("kind", "text")
            put("text", "hidden")
        }
        assertThrows(ProtocolViolation::class.java) {
            codec.source(JsonObject(unavailable).toString(), expected)
        }
    }

    @Test
    fun exactScalarCorpusRejectsLoneSurrogatesWithoutReplacementEncoding() {
        val corpus =
            WireJson.parse(
                    File(System.getProperty("dreamecho.repository"))
                        .resolve("contracts/examples/policies/ExplicitAddressValuePolicy.json")
                        .readText()
                )
                .jsonObject
        val cases = corpus.getValue("cases").jsonArray
        for (entry in cases) {
            val item = entry.jsonObject
            val hex = item.text("valueJsonUtf8Hex")
            val bytes = hex.chunked(2).map { part -> part.toInt(16).toByte() }.toByteArray()
            val valid =
                try {
                    val raw =
                        Charsets.UTF_8.newDecoder()
                            .decode(java.nio.ByteBuffer.wrap(bytes))
                            .toString()
                    val value = WireJson.parse(raw).jsonPrimitive
                    value.isString && validAddress(value.content)
                } catch (_: Exception) {
                    false
                }
            assertEquals(item.text("name"), item.getValue("valid").jsonPrimitive.boolean, valid)
        }
    }

    @Test
    fun addressV1WatermarkIsAnExactPersistedCommandEvent() {
        for (field in listOf("sourceSequence", "cutoffAt")) {
            val p = WireJson.parse(fixture("AvailableCurrentProfiles")).jsonObject.toMutableMap()
            val view = p.getValue("views").jsonArray.single().jsonObject.toMutableMap()
            val water = p.getValue("watermark").jsonObject.toMutableMap()
            water[field] =
                if (field == "cutoffAt") JsonPrimitive("2026-10-31T02:00:01Z") else JsonPrimitive(2)
            p["watermark"] = JsonObject(water)
            view["watermark"] = JsonObject(water)
            p["views"] = JsonArray(listOf(JsonObject(view)))
            assertThrows(field, ProtocolViolation::class.java) {
                codec.current(JsonObject(p).toString(), owner)
            }
        }
    }

    @Test
    fun unknownWriteKeepsOriginalAndCurrentCannotProveItsCommit() {
        val vault = vault()
        val port = TestPort()
        val app = PreferenceController(vault, port)
        app.refresh()
        app.save("小雨🌙")
        assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
        val first = port.sent.single()
        port.nextCurrent = current()
        app.refresh()
        assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
        assertThrows(ProtocolViolation::class.java) { app.save("another") }
        app.recover()
        assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
        assertEquals(first.key, port.inspected.single().key)
        assertEquals(first.fingerprint, port.inspected.single().fingerprint)
        assertNull(port.inspected.single().canonicalBody)
        port.located = codec.receipt(fixture("ExplicitPreferenceSettingReceipt"), first)
        app.recover()
        assertEquals(PreferencePhase.SAVED, app.view().phase)
        assertEquals(1, port.sent.size)
    }

    @Test
    fun replacedAccountDropsLateCurrentAndOldControllerCannotClearNewOwner() {
        val vault = vault()
        val entered = CountDownLatch(1)
        val finish = CountDownLatch(1)
        val port =
            object : TestPort() {
                override fun current(authorization: String): CurrentPreference {
                    entered.countDown()
                    assertTrue(finish.await(3, TimeUnit.SECONDS))
                    return current()
                }
            }
        val app = PreferenceController(vault, port)
        val thread = Thread {
            try {
                app.refresh()
            } catch (_: Exception) {}
        }
        thread.start()
        assertTrue(entered.await(3, TimeUnit.SECONDS))
        vault.switch(Credentials(id("principal", '1'), 2, "new-token"))
        finish.countDown()
        thread.join(3000)
        assertFalse(app.view().connected)
        assertNull(app.view().current)
        app.disconnect()
        assertEquals(id("principal", '1'), vault.capture().owner.principalId)
        assertTrue(port.closed)
    }

    @Test
    fun sourceRetirementUsesFullIdentityAndCannotRetireSameTextNewSource() {
        val vault = vault()
        val port = TestPort().apply { nextCurrent = current() }
        val app = PreferenceController(vault, port)
        app.refresh()
        val a = app.view().current!!.address!!
        port.sourceResult = null
        app.readSource()
        assertNull(app.view().current?.address)
        val b =
            a.copy(
                source =
                    a.source.copy(
                        sourceId = id("source", '1'),
                        governance = AccountGovernance(2, 2, 1, 1, 0, 0),
                    ),
                factId = id("fact", '1'),
                recordedAt = "2026-10-31T02:01:00Z",
            )
        port.nextCurrent =
            current()
                .copy(
                    revision = 2,
                    sourceSequence = 2,
                    governance = AccountGovernance(2, 2, 1, 1, 0, 0),
                    cutoffAt = b.recordedAt,
                    address = b,
                )
        app.refresh()
        assertEquals(b.text, app.view().current?.address?.text)
        assertNotEquals(a.source, b.source)
    }

    private fun vault() =
        SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }

    private open inner class TestPort : PreferencePort {
        var nextCurrent = codec.current(fixture("UninitializedCurrentProfiles"), owner)
        val sent = mutableListOf<OriginalPreference>()
        val inspected = mutableListOf<OriginalPreference>()
        var located: PreferenceReceipt? = null
        var sourceResult: AddressSource? = null
        var closed = false

        override fun current(authorization: String) = nextCurrent

        override fun prepareForget(owner: Owner, current: CurrentPreference, key: String) =
            codec.prepareForget(owner, current, key)

        override fun prepare(
            owner: Owner,
            current: CurrentPreference,
            text: String,
            correction: Boolean,
            key: String,
        ) = codec.prepare(owner, current, text, correction, "address_setting_key_0001")

        override fun submit(
            original: OriginalPreference,
            authorization: String,
        ): PreferenceReceipt {
            sent.add(original)
            throw java.io.IOException("lost ACK")
        }

        override fun recover(
            original: OriginalPreference,
            authorization: String,
        ): PreferenceReceipt? {
            inspected.add(original)
            return located
        }

        override fun source(address: AddressPreference, authorization: String) = sourceResult

        override fun close() {
            closed = true
        }
    }
}
