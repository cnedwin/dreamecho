package com.dreamecho.player.protocol

import com.dreamecho.player.adapters.*
import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import com.dreamecho.player.ports.PreferencePort
import java.io.File
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

class PreferenceForgetTest {
    private val codec = PreferenceCodec()
    private val owner = Owner("de_principal_" + "0".repeat(26), 1)

    private fun fixture(name: String) =
        File(System.getProperty("dreamecho.repository"))
            .resolve("contracts/examples/accepted/$name.json")
            .readText()

    private fun id(kind: String) = "de_${kind}_" + "1".repeat(26)

    private fun current2(): CurrentPreference {
        val p = WireJson.parse(fixture("AvailableCurrentProfiles")).objectValue().toMutableMap()
        val gov = buildJsonObject {
            put("scopeRevision", 2)
            put("sourceEpoch", 2)
            put("deletionEpoch", 1)
            put("suppressionEpoch", 1)
            put("purposeControlRevision", 0)
            put("permissionRevision", 0)
        }
        val time = "2026-10-31T02:01:00Z"
        val water = buildJsonObject {
            put("sourceSequence", 2)
            put("profileRevision", 2)
            put("governanceRevision", gov)
            put("cutoffAt", time)
        }
        val source = buildJsonObject {
            put("sourceId", id("source"))
            put("sourceRevision", 1)
            put("contentHash", codec.sourceHash("Edwin"))
            put("governanceRevision", gov)
        }
        val view = p.getValue("views").jsonArray.single().objectValue().toMutableMap()
        val fact = view.getValue("facts").jsonArray.single().objectValue().toMutableMap()
        fact["factId"] = JsonPrimitive(id("fact"))
        fact["value"] = buildJsonObject {
            put("kind", "text")
            put("text", "Edwin")
        }
        fact["sourceRefs"] = JsonArray(listOf(source))
        fact["recordedAt"] = JsonPrimitive(time)
        fact["validPeriod"] = buildJsonObject { put("startsAt", time) }
        fact["deletionEpoch"] = JsonPrimitive(1)
        fact["governanceRevision"] = gov
        val scope = fact.getValue("scope").objectValue().toMutableMap()
        scope["governanceRevision"] = gov
        fact["scope"] = JsonObject(scope)
        val audience = fact.getValue("visibility").objectValue().toMutableMap()
        audience["audienceRevision"] = JsonPrimitive(2)
        fact["visibility"] = JsonObject(audience)
        val manifest = buildJsonObject {
            put("sources", JsonArray(listOf(source)))
            put("governanceRevision", gov)
        }
            .toMutableMap()
        manifest["manifestHash"] = JsonPrimitive(WireJson.hash(JsonObject(manifest).toString()))
        view["facts"] = JsonArray(listOf(JsonObject(fact)))
        view["sourceManifest"] = JsonObject(manifest)
        view["profileRevision"] = JsonPrimitive(2)
        view["watermark"] = water
        view["governanceRevision"] = gov
        p["views"] = JsonArray(listOf(JsonObject(view)))
        p["profileRevision"] = JsonPrimitive(2)
        p["watermark"] = water
        p["governanceRevision"] = gov
        return codec.current(JsonObject(p).toString(), owner)
    }

    @Test
    fun clearedKeepsProfileAndRealSourceSequenceWhileReassertedEventsExceedSources() {
        val cleared = codec.current(fixture("ClearedCurrentProfiles"), owner)
        val reasserted = codec.current(fixture("ReassertedAfterForgetCurrentProfiles"), owner)
        assertEquals("cleared", cleared.availability)
        assertEquals(3L, cleared.revision)
        assertEquals(2L, cleared.sourceSequence)
        assertNull(cleared.address)
        assertEquals(cleared.profileId, reasserted.profileId)
        assertEquals(4L, reasserted.revision)
        assertEquals(3L, reasserted.sourceSequence)
        assertEquals("Edwin", reasserted.address?.text)
    }

    @Test
    fun forgetUsesExactOriginalCasAndBodylessDiscriminatedReceipt() {
        val original = codec.prepareForget(owner, current2(), "address_forget_key_0001")
        assertEquals("profile.preference.forget", original.operationType)
        assertEquals(
            "sha256:3317777fce1be0b4d01d851c8e88d6914841f0110d4b4a4af83414979979aecf",
            original.fingerprint,
        )
        assertEquals(
            WireJson.canonical(fixture("ExplicitPreferenceForgetRequest")),
            original.canonicalBody,
        )
        val receipt =
            codec.commandReceipt(fixture("ExplicitPreferenceForgetReceipt"), original)
                as PreferenceForgetReceipt
        assertEquals(original.previousFactId, receipt.erasedFactId)
        assertEquals(original.previousSource?.sourceId, receipt.erasedSourceId)
        val bad =
            WireJson.parse(fixture("ExplicitPreferenceForgetReceipt")).objectValue().toMutableMap()
        bad["factId"] = JsonPrimitive(id("fact"))
        assertThrows(ProtocolViolation::class.java) {
            codec.commandReceipt(JsonObject(bad).toString(), original)
        }
        assertThrows(ProtocolViolation::class.java) {
            codec.prepareForget(
                owner,
                codec.current(fixture("ClearedCurrentProfiles"), owner),
                "another-forget",
            )
        }
    }

    @Test
    fun unknownForgetNeedsOriginalReceiptAndClearedDoesNotUnlockOrBecomeInitial() {
        val vault = SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }
        val port = Port()
        val app = PreferenceController(vault, port)
        app.refresh()
        app.forget()
        assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
        assertNull(app.view().current)
        val original = port.sent.single()
        port.current = codec.current(fixture("ClearedCurrentProfiles"), owner)
        app.refresh()
        assertEquals("cleared", app.view().current?.availability)
        assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
        assertThrows(ProtocolViolation::class.java) { app.save("Edwin") }
        app.recover()
        assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
        port.receipt = codec.commandReceipt(fixture("ExplicitPreferenceForgetReceipt"), original)
        app.recover()
        assertEquals(PreferencePhase.SAVED, app.view().phase)
        app.refresh()
        app.save("Edwin")
        val reasserted = port.sent.last()
        assertEquals(3L, reasserted.expectedRevision)
        assertNull(reasserted.previousFactId)
        assertNull(reasserted.previousSource)
        assertEquals(2, port.sent.size)
        app.disconnect()
    }

    @Test
    fun staleForgetConfirmationCannotEraseANewerSameTextSource() {
        val vault = SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }
        val port = Port()
        val app = PreferenceController(vault, port)
        app.refresh()
        val before = app.view().current!!
        val address = before.address!!
        val target = PreferenceForgetTarget(address.factId, before.revision, address.source)
        port.current = codec.current(fixture("ReassertedAfterForgetCurrentProfiles"), owner)
        app.refresh()
        assertEquals(address.text, app.view().current?.address?.text)
        assertThrows(ProtocolViolation::class.java) { app.forget(target) }
        assertTrue(port.sent.isEmpty())
        assertEquals(4L, app.view().current?.revision)
        app.disconnect()
    }

    @Test
    fun lateOriginalForgetReceiptKeepsNewerSameTextSourceAndSourceViewer() {
        val vault = SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }
        val port = Port()
        val app = PreferenceController(vault, port)
        app.refresh()
        app.forget()
        val original = port.sent.single()
        port.current = codec.current(fixture("ReassertedAfterForgetCurrentProfiles"), owner)
        app.refresh()
        app.readSource()
        val successor = app.view().current
        val source = app.view().source
        port.receipt = codec.commandReceipt(fixture("ExplicitPreferenceForgetReceipt"), original)
        app.recover()
        assertEquals(PreferencePhase.SAVED, app.view().phase)
        assertEquals(successor, app.view().current)
        assertEquals(source, app.view().source)
        assertNotEquals(original.previousSource, successor?.address?.source)
        app.disconnect()
    }

    @Test
    fun impossibleClearedClockAndFalseEmptyManifestCannotBeAdmitted() {
        fun cleared(e: Long, s: Long, d: Long): String {
            val p = WireJson.parse(fixture("ClearedCurrentProfiles")).objectValue().toMutableMap()
            val gov = buildJsonObject {
                put("scopeRevision", e)
                put("sourceEpoch", e)
                put("deletionEpoch", d)
                put("suppressionEpoch", d)
                put("purposeControlRevision", 0)
                put("permissionRevision", 0)
            }
            val water = p.getValue("watermark").objectValue().toMutableMap()
            water["profileRevision"] = JsonPrimitive(e)
            water["sourceSequence"] = JsonPrimitive(s)
            water["governanceRevision"] = gov
            val view = p.getValue("views").jsonArray.single().objectValue().toMutableMap()
            val manifest = buildJsonObject {
                put("sources", JsonArray(emptyList()))
                put("governanceRevision", gov)
            }
                .toMutableMap()
            manifest["manifestHash"] = JsonPrimitive(WireJson.hash(JsonObject(manifest).toString()))
            view["sourceManifest"] = JsonObject(manifest)
            view["governanceRevision"] = gov
            view["profileRevision"] = JsonPrimitive(e)
            view["watermark"] = JsonObject(water)
            p["views"] = JsonArray(listOf(JsonObject(view)))
            p["governanceRevision"] = gov
            p["profileRevision"] = JsonPrimitive(e)
            p["watermark"] = JsonObject(water)
            return JsonObject(p).toString()
        }
        assertEquals(
            9007199254740991L,
            codec
                .current(cleared(9007199254740991L, 9007199254740990L, 9007199254740990L), owner)
                .revision,
        )
        for ((e, s, d) in
            listOf(
                Triple(3L, 1L, 1L),
                Triple(2L, 2L, 2L),
                Triple(2L, 3L, 3L),
                Triple(3L, 2L, 1L),
            )) assertThrows(ProtocolViolation::class.java) {
            codec.current(cleared(e, s, d), owner)
        }
        val falseHash =
            fixture("ClearedCurrentProfiles")
                .replace(
                    "sha256:49e707e2e8ed354fd1a65adb3be67220718ad5f87f359d3f458a5823037a891f",
                    "sha256:" + "0".repeat(64),
                )
        assertThrows(ProtocolViolation::class.java) { codec.current(falseHash, owner) }
    }

    @Test
    fun forgetCountWitnessDoesNotRegressEvenAfterBodiesAreHidden() {
        for (hidden in listOf(false, true)) {
            val vault =
                SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }
            val port = Port()
            val app = PreferenceController(vault, port)
            fun at(e: Long, s: Long): CurrentPreference {
                val old = current2()
                val gov = AccountGovernance(e, e, s - 1, s - 1, 0, 0)
                val time = "2026-10-31T02:0${e}:00Z"
                val address = old.address!!
                return old.copy(
                    revision = e,
                    sourceSequence = s,
                    governance = gov,
                    cutoffAt = time,
                    address =
                        address.copy(
                            factId = "de_fact_" + e.toString().repeat(26),
                            source =
                                address.source.copy(
                                    sourceId = "de_source_" + e.toString().repeat(26),
                                    governance = gov,
                                ),
                            recordedAt = time,
                        ),
                )
            }
            port.current = at(7, 6)
            app.refresh()
            if (hidden) {
                app.save("independent draft")
                assertNull(app.view().current)
                assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
            }
            port.current = at(8, 8)
            assertThrows("F=E-S must not fall from 1 to 0", ProtocolViolation::class.java) {
                app.refresh()
            }
            assertNull(app.view().current)
            assertTrue(app.view().connected)
            port.current = at(8, 7)
            app.refresh()
            assertEquals(7L, app.view().current?.sourceSequence)
            if (hidden) assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
            app.disconnect()
        }
    }

    @Test
    fun sharedIntervalCorpusRejectsUnreachableSnapshotsWithAndWithoutVisibleBodies() {
        val corpus =
            WireJson.parse(
                    File(System.getProperty("dreamecho.repository"))
                        .resolve("contracts/examples/policies/ExplicitPreferenceEventPolicy.json")
                        .readText()
                )
                .objectValue()
        val failed = mutableListOf<String>()
        for (row in corpus.getValue("intervals").jsonArray) for (hidden in listOf(false, true)) {
            val item = row.objectValue()
            val vault =
                SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }
            val port = Port()
            val app = PreferenceController(vault, port)
            fun at(value: JsonElement): CurrentPreference {
                val v = value.objectValue()
                val e = v.counter("E")
                val s = v.counter("S")
                val d = v.counter("D")
                val availability = v.text("availability")
                val base = current2()
                val g = AccountGovernance(e, e, d, d, 0, 0)
                val time = "2026-10-31T03:00:00Z"
                val digit = (e % 10).toString().repeat(26)
                val address = base.address!!
                return base.copy(
                    revision = e,
                    sourceSequence = s,
                    governance = g,
                    cutoffAt = time,
                    availability = availability,
                    address =
                        if (availability == "cleared") null
                        else
                            address.copy(
                                factId = "de_fact_" + digit,
                                source =
                                    address.source.copy(
                                        sourceId = "de_source_" + digit,
                                        governance = g,
                                    ),
                                recordedAt = time,
                            ),
                )
            }
            port.current = at(item.getValue("previous"))
            app.refresh()
            if (hidden) app.denyResource()
            port.current = at(item.getValue("next"))
            val accepted =
                try {
                    app.refresh()
                    true
                } catch (_: ProtocolViolation) {
                    false
                }
            if (accepted != item.getValue("valid").jsonPrimitive.boolean)
                failed.add(item.text("name") + "/hidden=" + hidden)
            app.disconnect()
        }
        assertTrue(failed.toString(), failed.isEmpty())
    }

    @Test
    fun forgottenImmutableSourceCannotReturnUnderANewGovernanceProjection() {
        val vault = SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }
        val port = Port()
        val app = PreferenceController(vault, port)
        app.refresh()
        app.forget()
        val original = port.sent.single()
        port.receipt = codec.commandReceipt(fixture("ExplicitPreferenceForgetReceipt"), original)
        app.recover()
        val raw =
            WireJson.parse(fixture("ReassertedAfterForgetCurrentProfiles"))
                .objectValue()
                .toMutableMap()
        val view = raw.getValue("views").jsonArray.single().objectValue().toMutableMap()
        val fact = view.getValue("facts").jsonArray.single().objectValue().toMutableMap()
        val source = fact.getValue("sourceRefs").jsonArray.single().objectValue().toMutableMap()
        source["sourceId"] = JsonPrimitive(original.previousSource!!.sourceId)
        fact["sourceRefs"] = JsonArray(listOf(JsonObject(source)))
        view["facts"] = JsonArray(listOf(JsonObject(fact)))
        val manifest = view.getValue("sourceManifest").objectValue().toMutableMap()
        manifest["sources"] = JsonArray(listOf(JsonObject(source)))
        manifest.remove("manifestHash")
        manifest["manifestHash"] = JsonPrimitive(WireJson.hash(JsonObject(manifest).toString()))
        view["sourceManifest"] = JsonObject(manifest)
        raw["views"] = JsonArray(listOf(JsonObject(view)))
        port.current = codec.current(JsonObject(raw).toString(), owner)
        assertThrows(ProtocolViolation::class.java) { app.refresh() }
        assertNull(app.view().current)
        port.current = codec.current(fixture("ReassertedAfterForgetCurrentProfiles"), owner)
        app.refresh()
        assertEquals("Edwin", app.view().current?.address?.text)
        assertNotEquals(
            original.previousSource.sourceId,
            app.view().current?.address?.source?.sourceId,
        )
        app.disconnect()
    }

    @Test
    fun resourceDenialHidesBodyWithoutPermanentlyRetiringItsSource() {
        val vault = SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }
        val port = Port()
        val app = PreferenceController(vault, port)
        app.refresh()
        val before = app.view().current
        app.denyResource()
        assertNull(app.view().current)
        assertTrue(app.view().connected)
        app.refresh()
        assertEquals(before, app.view().current)
        app.disconnect()
    }

    @Test
    fun unavailableForANoLongerLoadedReferenceDoesNotRetireAFreshlyReadableSource() {
        val vault = SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }
        val port = Port()
        val app = PreferenceController(vault, port)
        app.refresh()
        val before = app.view().current
        port.sourceUnavailable = true
        port.beforeSourceResult = { app.denyResource() }
        app.readSource()
        assertNull(app.view().current)
        port.sourceUnavailable = false
        port.beforeSourceResult = null
        app.refresh()
        assertEquals(before, app.view().current)
        app.disconnect()
    }

    private inner class Port : PreferencePort {
        var current = current2()
        val sent = mutableListOf<OriginalPreference>()
        var receipt: PreferenceCommandReceipt? = null
        var sourceUnavailable = false
        var beforeSourceResult: (() -> Unit)? = null

        override fun current(authorization: String) = current

        override fun prepare(
            owner: Owner,
            current: CurrentPreference,
            text: String,
            correction: Boolean,
            key: String,
        ) = codec.prepare(owner, current, text, correction, key)

        override fun prepareForget(owner: Owner, current: CurrentPreference, key: String) =
            codec.prepareForget(owner, current, "address_forget_key_0001")

        override fun submit(
            original: OriginalPreference,
            authorization: String,
        ): PreferenceCommandReceipt {
            sent.add(original)
            throw java.io.IOException("lost ACK")
        }

        override fun recover(original: OriginalPreference, authorization: String) = receipt

        override fun source(address: AddressPreference, authorization: String): AddressSource? {
            beforeSourceResult?.invoke()
            return if (sourceUnavailable) null
            else AddressSource(address.factId, address.source, address.text, address.recordedAt)
        }

        override fun close() {}
    }
}
