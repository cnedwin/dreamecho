package com.dreamecho.player.protocol

import com.dreamecho.player.adapters.*
import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import java.io.File
import java.net.InetSocketAddress
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

/** Actual loopback transport evidence, not database erasure or Android lifecycle acceptance. */
class PreferenceForgetHttpTest {
    private val codec = PreferenceCodec()
    private val owner = Owner("de_principal_" + "0".repeat(26), 1)

    private fun fixture(name: String) =
        File(System.getProperty("dreamecho.repository"))
            .resolve("contracts/examples/accepted/$name.json")
            .readText()

    private fun id(kind: String) = "de_${kind}_" + "0".repeat(26)

    private fun reply(e: HttpExchange, status: Int, value: JsonObject) {
        val raw = value.toString().toByteArray(Charsets.UTF_8)
        e.responseHeaders.set("Content-Type", "application/json")
        e.sendResponseHeaders(status, raw.size.toLong())
        e.responseBody.use { stream -> stream.write(raw) }
    }

    private fun projection(cleared: Boolean, e: Long, s: Long, d: Long, at: String): JsonObject {
        val gov = buildJsonObject {
            put("scopeRevision", e)
            put("sourceEpoch", e)
            put("deletionEpoch", d)
            put("suppressionEpoch", d)
            put("purposeControlRevision", 0)
            put("permissionRevision", 0)
        }
        fun rewrite(value: JsonElement): JsonElement =
            when (value) {
                is JsonArray -> JsonArray(value.map { entry -> rewrite(entry) })
                is JsonObject -> {
                    if (value.keys == gov.keys) gov
                    else
                        JsonObject(
                            value.mapValues { entry ->
                                when (entry.key) {
                                    "profileRevision",
                                    "audienceRevision" -> JsonPrimitive(e)
                                    "sourceSequence" -> JsonPrimitive(s)
                                    "deletionEpoch" -> JsonPrimitive(d)
                                    "cutoffAt",
                                    "recordedAt",
                                    "startsAt" -> JsonPrimitive(at)
                                    "sourceId" -> JsonPrimitive("de_source_" + "1".repeat(26))
                                    "factId" -> JsonPrimitive("de_fact_" + "1".repeat(26))
                                    else -> rewrite(entry.value)
                                }
                            }
                        )
                }
                else -> value
            }
        val p =
            rewrite(
                    WireJson.parse(
                        fixture(
                            if (cleared) "ClearedCurrentProfiles" else "AvailableCurrentProfiles"
                        )
                    )
                )
                .objectValue()
                .toMutableMap()
        val view = p.getValue("views").jsonArray.single().objectValue().toMutableMap()
        val manifest = view.getValue("sourceManifest").objectValue().toMutableMap()
        manifest.remove("manifestHash")
        manifest["manifestHash"] = JsonPrimitive(WireJson.hash(JsonObject(manifest).toString()))
        view["sourceManifest"] = JsonObject(manifest)
        p["views"] = JsonArray(listOf(JsonObject(view)))
        return JsonObject(p)
    }

    @Test
    fun forgottenAckLossUsesReadOnlyOriginalThenAllowsNewSameTextSource() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val current =
            AtomicReference(WireJson.parse(fixture("AvailableCurrentProfiles")).objectValue())
        val erased = projection(true, 2, 1, 1, "2026-10-31T02:01:00Z")
        val reasserted = projection(false, 3, 2, 1, "2026-10-31T02:02:00Z")
        val forgetReceipt = AtomicReference<JsonObject>()
        val forgetKey = AtomicReference("")
        val forgetWrites = AtomicInteger()
        val setWrites = AtomicInteger()
        val recoveryReads = AtomicInteger()
        server.createContext("/api/dreamecho/v1/profiles/current") { e ->
            reply(e, 200, current.get())
        }
        server.createContext("/api/dreamecho/v1/explicit-preference-erasures") { e ->
            forgetWrites.incrementAndGet()
            val key = e.requestHeaders.getFirst("Idempotency-Key")
            forgetKey.set(key)
            val request =
                WireJson.parse(e.requestBody.readBytes().toString(Charsets.UTF_8)).objectValue()
            assertEquals(setOf("factId", "expectedProfileRevision", "reason"), request.keys)
            assertEquals(id("fact"), request.text("factId"))
            assertEquals(1L, request.counter("expectedProfileRevision"))
            assertEquals("user_requested", request.text("reason"))
            val fp =
                WireJson.hash(
                    buildJsonObject {
                        put("kind", "dreamecho.profile.explicit_preference.forget.v1")
                        put("request", request)
                    }
                        .toString()
                )
            val receipt =
                WireJson.parse(fixture("ExplicitPreferenceForgetReceipt"))
                    .objectValue()
                    .toMutableMap()
            receipt["idempotencyKey"] = JsonPrimitive(key)
            receipt["requestFingerprint"] = JsonPrimitive(fp)
            receipt["previousProfileRevision"] = JsonPrimitive(1)
            receipt["profileRevision"] = JsonPrimitive(2)
            receipt["erasedFactId"] = JsonPrimitive(id("fact"))
            receipt["erasedSourceId"] = JsonPrimitive(id("source"))
            receipt["createdAt"] = JsonPrimitive("2026-10-31T02:01:00Z")
            forgetReceipt.set(JsonObject(receipt))
            current.set(erased)
            e.close()
        }
        server.createContext("/api/dreamecho/v1/explicit-preference-command-read-queries") { e ->
            recoveryReads.incrementAndGet()
            assertNull(e.requestHeaders.getFirst("Idempotency-Key"))
            val query =
                WireJson.parse(e.requestBody.readBytes().toString(Charsets.UTF_8)).objectValue()
            assertEquals("profile.preference.forget", query.text("operationType"))
            assertEquals(forgetKey.get(), query.text("idempotencyKey"))
            assertEquals(
                forgetReceipt.get().text("requestFingerprint"),
                query.text("requestFingerprint"),
            )
            reply(
                e,
                200,
                buildJsonObject {
                    put("kind", "located")
                    put("receipt", forgetReceipt.get())
                },
            )
        }
        server.createContext("/api/dreamecho/v1/explicit-preference-settings") { e ->
            setWrites.incrementAndGet()
            val key = e.requestHeaders.getFirst("Idempotency-Key")
            val request =
                WireJson.parse(e.requestBody.readBytes().toString(Charsets.UTF_8)).objectValue()
            assertEquals(2L, request.counter("expectedProfileRevision"))
            val receipt =
                WireJson.parse(fixture("SettingAfterClearedReceipt")).objectValue().toMutableMap()
            val fp =
                WireJson.hash(
                    buildJsonObject {
                        put("kind", "dreamecho.profile.explicit_preference.set.v1")
                        put("request", request)
                    }
                        .toString()
                )
            receipt["idempotencyKey"] = JsonPrimitive(key)
            receipt["requestFingerprint"] = JsonPrimitive(fp)
            receipt["previousProfileRevision"] = JsonPrimitive(2)
            receipt["profileRevision"] = JsonPrimitive(3)
            receipt["factId"] = JsonPrimitive("de_fact_" + "1".repeat(26))
            receipt["sourceId"] = JsonPrimitive("de_source_" + "1".repeat(26))
            receipt["createdAt"] = JsonPrimitive("2026-10-31T02:02:00Z")
            current.set(reasserted)
            reply(e, 201, JsonObject(receipt))
        }
        server.start()
        val vault =
            SessionVault().apply {
                switch(Credentials(owner.principalId, 1, "synthetic-private-token"))
            }
        val binding = vault.capture()
        val api =
            PreferenceHttpAdapter(
                HttpTransport(Endpoint("http://127.0.0.1:${server.address.port}", true), 2000) {
                    vault.clearIfCurrent(binding)
                },
                owner,
            )
        try {
            val app = PreferenceController(vault, api)
            app.refresh()
            val originalCurrent = app.view().current!!
            val oldSource = originalCurrent.address!!.source
            app.forget()
            assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
            assertNull(app.view().current)
            app.refresh()
            assertEquals("cleared", app.view().current?.availability)
            assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
            assertThrows(ProtocolViolation::class.java) {
                app.save("new identity before original receipt")
            }
            app.recover()
            val originalReceipt = app.view().receipt
            assertTrue(originalReceipt is PreferenceForgetReceipt)
            assertEquals(PreferencePhase.SAVED, app.view().phase)
            assertEquals(2L, app.view().current?.revision)
            app.save("小雨🌙")
            assertEquals(PreferencePhase.SAVED, app.view().phase)
            app.refresh()
            val successor = app.view().current!!.address!!
            assertEquals(originalCurrent.address.text, successor.text)
            assertEquals(oldSource.contentHash, successor.source.contentHash)
            assertNotEquals(oldSource.sourceId, successor.source.sourceId)
            val original = codec.prepareForget(owner, originalCurrent, forgetKey.get())
            assertEquals(originalReceipt, api.recover(original, vault.authorize(binding)))
            assertEquals(successor, app.view().current?.address)
            assertEquals(1, forgetWrites.get())
            assertEquals(1, setWrites.get())
            assertEquals(2, recoveryReads.get())
            app.disconnect()
        } finally {
            api.close()
            server.stop(0)
        }
    }
}
