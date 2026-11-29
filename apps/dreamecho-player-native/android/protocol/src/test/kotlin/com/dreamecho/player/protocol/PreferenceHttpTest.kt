package com.dreamecho.player.protocol

import com.dreamecho.player.adapters.*
import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import java.io.File
import java.net.InetSocketAddress
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

/**
 * Real loopback HTTP validates wire/cancellation; it does not prove Core database authorization.
 */
class PreferenceHttpTest {
    private val owner = Owner(id("principal"), 1)

    private fun id(kind: String, c: Char = '0') = "de_${kind}_" + c.toString().repeat(26)

    private fun fixture(name: String) =
        File(System.getProperty("dreamecho.repository"))
            .resolve("contracts/examples/accepted/$name.json")
            .readText()

    private fun reply(e: HttpExchange, status: Int, raw: String) {
        val bytes = raw.toByteArray(Charsets.UTF_8)
        e.responseHeaders.set("Content-Type", "application/json")
        e.sendResponseHeaders(status, bytes.size.toLong())
        e.responseBody.use { stream -> stream.write(bytes) }
    }

    @Test
    fun unknownExistingWriteHidesServerBodyPreservesOriginalAndOnlyOwnReceiptCanSettle() {
        for (mode in listOf("lost_ack", "unknown_503")) {
            val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
            val current = AtomicReference(fixture("AvailableCurrentProfiles"))
            val writes = AtomicInteger()
            val reads = AtomicInteger()
            val key = AtomicReference("")
            val fingerprint = AtomicReference("")
            val locate = AtomicBoolean()
            server.createContext("/api/dreamecho/v1/profiles/current") { e ->
                reply(e, 200, current.get())
            }
            server.createContext("/api/dreamecho/v1/explicit-preference-source-read-queries") { e ->
                e.requestBody.readBytes()
                reply(e, 200, fixture("ExplicitPreferenceSourceAvailable"))
            }
            server.createContext("/api/dreamecho/v1/profile-corrections") { e ->
                writes.incrementAndGet()
                key.set(e.requestHeaders.getFirst("Idempotency-Key"))
                val request = WireJson.parse(e.requestBody.readBytes().toString(Charsets.UTF_8))
                fingerprint.set(
                    WireJson.hash(
                        buildJsonObject {
                            put("kind", "dreamecho.profile.explicit_preference.correct.v1")
                            put("request", request)
                        }
                            .toString()
                    )
                )
                if (mode == "lost_ack") e.close()
                else reply(e, 503, """{"errorCode":"DREAMECHO_OPERATION_UNKNOWN_OUTCOME"}""")
            }
            server.createContext("/api/dreamecho/v1/explicit-preference-command-read-queries") { e
                ->
                reads.incrementAndGet()
                val query =
                    WireJson.parse(e.requestBody.readBytes().toString(Charsets.UTF_8)).objectValue()
                assertEquals(key.get(), query.text("idempotencyKey"))
                assertEquals(fingerprint.get(), query.text("requestFingerprint"))
                assertEquals("profile.correct", query.text("operationType"))
                assertNull(e.requestHeaders.getFirst("Idempotency-Key"))
                if (!locate.get()) reply(e, 200, fixture("ExplicitPreferenceCommandNotLocated"))
                else {
                    val receipt =
                        WireJson.parse(fixture("ProfileCorrectionReceipt"))
                            .objectValue()
                            .toMutableMap()
                    receipt["idempotencyKey"] = JsonPrimitive(key.get())
                    receipt["requestFingerprint"] = JsonPrimitive(fingerprint.get())
                    reply(
                        e,
                        200,
                        buildJsonObject {
                            put("kind", "located")
                            put("receipt", JsonObject(receipt))
                        }
                            .toString(),
                    )
                }
            }
            server.start()
            val vault =
                SessionVault().apply { switch(Credentials(owner.principalId, 1, "synthetic")) }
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
                app.readSource()
                assertNotNull(app.view().current?.address)
                assertNotNull(app.view().source)
                val edit = AccountEditGuard()
                val ticket = edit.capture()
                val draft = "Edwin"
                app.save(draft, true)
                assertEquals(mode, PreferencePhase.UNKNOWN, app.view().phase)
                assertNull(
                    "ambiguous write may already have retired the old source",
                    app.view().current,
                )
                assertNull(app.view().source)
                assertTrue(app.view().connected)
                assertSame(binding, vault.capture())
                assertFalse(edit.mayClear(ticket, app.view().phase == PreferencePhase.SAVED))
                assertEquals("Edwin", draft)
                assertThrows(ProtocolViolation::class.java) { app.save("new-key-forbidden", false) }
                current.set(fixture("UninitializedCurrentProfiles"))
                assertThrows(ProtocolViolation::class.java) { app.refresh() }
                assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
                current.set(fixture("AvailableCurrentProfiles"))
                app.refresh()
                assertNotNull(
                    "a verified fresh read is not permanently tombstoned",
                    app.view().current?.address,
                )
                assertEquals(
                    "latest projection is not original commit proof",
                    PreferencePhase.UNKNOWN,
                    app.view().phase,
                )
                app.recover()
                assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
                locate.set(true)
                app.recover()
                assertEquals(PreferencePhase.SAVED, app.view().phase)
                assertEquals(2L, app.view().receipt?.revision)
                assertEquals(1, writes.get())
                assertEquals(2, reads.get())
                app.disconnect()
            } finally {
                api.close()
                server.stop(0)
            }
        }
    }

    @Test
    fun validWrongRoleForbiddenDoesNotBecomeSessionExpiryOrUnknownWrite() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/dreamecho/v1/") { e ->
            e.requestBody.readBytes()
            reply(e, 403, "{}")
        }
        server.start()
        val vault =
            SessionVault().apply { switch(Credentials(owner.principalId, 1, "valid-author-only")) }
        val binding = vault.capture()
        val invalidations = AtomicInteger()
        val api =
            PreferenceHttpAdapter(
                HttpTransport(Endpoint("http://127.0.0.1:${server.address.port}", true)) {
                    invalidations.incrementAndGet()
                    vault.clearIfCurrent(binding)
                },
                owner,
            )
        try {
            assertThrows(Exception::class.java) { api.current("Bearer valid-author-only") }
            assertEquals(0, invalidations.get())
            assertEquals(owner, vault.capture().owner)
            val codec = PreferenceCodec()
            val initial = codec.current(fixture("UninitializedCurrentProfiles"), owner)
            val original = codec.prepare(owner, initial, "Edwin", false, "forbidden-original")
            assertThrows(PreferenceRejected::class.java) {
                api.submit(original, "Bearer valid-author-only")
            }
            assertEquals(0, invalidations.get())
        } finally {
            api.close()
            server.stop(0)
        }
    }

    @Test
    fun droppedWriteAckRecoversOnlyOriginalMetadataAndReadsOwnSourceSeparately() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val writes = AtomicInteger()
        val reads = AtomicInteger()
        var key = ""
        var body = ""
        var readBody = ""
        var sourceBody = ""
        server.createContext("/api/dreamecho/v1/profiles/current") { e ->
            assertEquals("GET", e.requestMethod)
            reply(
                e,
                200,
                fixture(
                    if (writes.get() == 0) "UninitializedCurrentProfiles"
                    else "AvailableCurrentProfiles"
                ),
            )
        }
        server.createContext("/api/dreamecho/v1/explicit-preference-settings") { e ->
            assertEquals("POST", e.requestMethod)
            writes.incrementAndGet()
            key = e.requestHeaders.getFirst("Idempotency-Key")
            body = e.requestBody.readBytes().toString(Charsets.UTF_8)
            e.close()
        }
        server.createContext("/api/dreamecho/v1/explicit-preference-command-read-queries") { e ->
            reads.incrementAndGet()
            assertNull(e.requestHeaders.getFirst("Idempotency-Key"))
            readBody = e.requestBody.readBytes().toString(Charsets.UTF_8)
            val receipt =
                WireJson.parse(fixture("ExplicitPreferenceSettingReceipt"))
                    .jsonObject
                    .toMutableMap()
            receipt["idempotencyKey"] = JsonPrimitive(key)
            reply(
                e,
                200,
                buildJsonObject {
                    put("kind", "located")
                    put("receipt", JsonObject(receipt))
                }
                    .toString(),
            )
        }
        server.createContext("/api/dreamecho/v1/explicit-preference-source-read-queries") { e ->
            assertNull(e.requestHeaders.getFirst("Idempotency-Key"))
            sourceBody = e.requestBody.readBytes().toString(Charsets.UTF_8)
            reply(e, 200, fixture("ExplicitPreferenceSourceAvailable"))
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
            app.save("小雨🌙")
            assertEquals(PreferencePhase.UNKNOWN, app.view().phase)
            assertThrows(ProtocolViolation::class.java) { app.save("new-key-forbidden") }
            app.recover()
            assertEquals(PreferencePhase.SAVED, app.view().phase)
            assertEquals(1, writes.get())
            assertEquals(1, reads.get())
            val sent = WireJson.parse(body).jsonObject
            assertEquals(setOf("facet", "value", "expectedProfileRevision"), sent.keys)
            assertFalse(body.contains("principalId"))
            assertFalse(body.contains("synthetic-private-token"))
            val query = WireJson.parse(readBody).jsonObject
            assertEquals(key, query.text("idempotencyKey"))
            assertEquals("profile.preference.set", query.text("operationType"))
            app.refresh()
            app.readSource()
            assertEquals("小雨🌙", app.view().source?.text)
            assertEquals(setOf("factId", "source"), WireJson.parse(sourceBody).jsonObject.keys)
            app.disconnect()
            assertNull(app.view().source)
        } finally {
            api.close()
            server.stop(0)
        }
    }

    @Test
    fun oldSessionUnauthorizedCallbackCannotDisconnectReplacementAccount() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val entered = CountDownLatch(1)
        val finish = CountDownLatch(1)
        server.createContext("/api/dreamecho/v1/profiles/current") { e ->
            entered.countDown()
            finish.await(3, TimeUnit.SECONDS)
            reply(e, 401, "{}")
        }
        server.start()
        val vault = SessionVault().apply { switch(Credentials(owner.principalId, 1, "old-token")) }
        val old = vault.capture()
        val api =
            PreferenceHttpAdapter(
                HttpTransport(Endpoint("http://127.0.0.1:${server.address.port}", true), 3000) {
                    vault.clearIfCurrent(old)
                },
                owner,
            )
        try {
            val thread = Thread {
                try {
                    api.current("Bearer old-token")
                } catch (_: Exception) {}
            }
            thread.start()
            assertTrue(entered.await(2, TimeUnit.SECONDS))
            vault.switch(Credentials(id("principal", '1'), 2, "new-token"))
            finish.countDown()
            thread.join(3000)
            assertFalse(thread.isAlive)
            assertEquals(id("principal", '1'), vault.capture().owner.principalId)
        } finally {
            finish.countDown()
            api.close()
            server.stop(0)
        }
    }
}
