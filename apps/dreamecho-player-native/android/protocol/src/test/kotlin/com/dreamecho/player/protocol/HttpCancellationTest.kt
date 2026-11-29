package com.dreamecho.player.protocol

import com.dreamecho.player.adapters.*
import com.dreamecho.player.application.*
import com.dreamecho.player.contracts.DreamEchoRoutes
import com.dreamecho.player.domain.*
import com.sun.net.httpserver.HttpServer
import java.io.File
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

class HttpCancellationTest {
    private fun endpoint(server: HttpServer) =
        Endpoint("http://127.0.0.1:${server.address.port}", true)

    @Test(timeout = 10000)
    fun networkCapacityIsSharedAndRetiredOnlyAfterActualCancellation() {
        val received = CountDownLatch(4)
        val release = CountDownLatch(1)
        val finished = CountDownLatch(4)
        val count = AtomicInteger()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val handlers =
            Executors.newFixedThreadPool(4) { task ->
                Thread(task, "dreamecho-capacity-peer").apply { isDaemon = true }
            }
        server.executor = handlers
        server.createContext("/api/dreamecho/v1/test") { exchange ->
            count.incrementAndGet()
            received.countDown()
            release.await(5, TimeUnit.SECONDS)
            exchange.close()
        }
        server.createContext("/api/dreamecho/v1/ready") { exchange ->
            exchange.responseHeaders.set("Content-Type", "application/json")
            exchange.sendResponseHeaders(200, 2)
            exchange.responseBody.use { stream -> stream.write("{}".toByteArray()) }
        }
        server.start()
        val transports = List(4) { HttpTransport(endpoint(server), 4000) }
        val workers = transports.map { transport ->
            Thread(
                    {
                        try {
                            transport.request(
                                "GET",
                                "/api/dreamecho/v1/test",
                                null,
                                "Bearer synthetic",
                            )
                        } catch (_: Exception) {} finally {
                            finished.countDown()
                        }
                    },
                    "dreamecho-capacity-client",
                )
                .apply { isDaemon = true }
        }
        val extra = HttpTransport(endpoint(server), 500)
        try {
            workers.forEach { worker -> worker.start() }
            assertTrue(received.await(2, TimeUnit.SECONDS))
            val started = System.nanoTime()
            assertThrows(java.io.IOException::class.java) {
                extra.request("GET", "/api/dreamecho/v1/test", null, "Bearer synthetic")
            }
            assertTrue(
                "A fifth session must fail fast, not allocate a replacement worker",
                System.nanoTime() - started < 200_000_000,
            )
            assertEquals(4, count.get())
            val closing = System.nanoTime()
            transports.forEach { transport -> transport.close() }
            assertTrue(System.nanoTime() - closing < 200_000_000)
            assertTrue(finished.await(1, TimeUnit.SECONDS))
            release.countDown()
            var ready: String? = null
            val until = System.nanoTime() + 2_000_000_000
            while (ready == null && until - System.nanoTime() > 0) {
                try {
                    ready =
                        extra.request("GET", "/api/dreamecho/v1/ready", null, "Bearer synthetic")
                } catch (_: java.io.IOException) {
                    Thread.sleep(10)
                }
            }
            assertEquals("Completed cancellation must return its budget slot", "{}", ready)
        } finally {
            release.countDown()
            transports.forEach { transport -> transport.close() }
            extra.close()
            server.stop(0)
            handlers.shutdownNow()
            workers.forEach { worker -> worker.join(1000) }
        }
    }

    @Test(timeout = 7000)
    fun accountSwitchCancelsPendingHeadersWithoutWaitingOnNetwork() {
        val received = CountDownLatch(1)
        val release = CountDownLatch(1)
        val finished = CountDownLatch(1)
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/dreamecho/v1/test") { exchange ->
            received.countDown()
            release.await(4, TimeUnit.SECONDS)
            exchange.close()
        }
        server.start()
        val transport = HttpTransport(endpoint(server), 4000)
        val vault = SessionVault()
        vault.switch(Credentials("de_principal_" + "0".repeat(26), 1, "synthetic-old"))
        vault.track(vault.capture()) { transport.close() }
        val error = AtomicReference<Throwable?>()
        val worker =
            Thread(
                    {
                        try {
                            transport.request(
                                "GET",
                                "/api/dreamecho/v1/test",
                                null,
                                "Bearer synthetic-old",
                            )
                        } catch (failure: Throwable) {
                            error.set(failure)
                        } finally {
                            finished.countDown()
                        }
                    },
                    "dreamecho-session-network-fixture",
                )
                .apply { isDaemon = true }
        try {
            worker.start()
            assertTrue(received.await(2, TimeUnit.SECONDS))
            val started = System.nanoTime()
            vault.switch(Credentials("de_principal_" + "1".repeat(26), 2, "synthetic-new"))
            assertTrue(
                "UI disposal must not wait for headers or socket cleanup",
                System.nanoTime() - started < 200_000_000,
            )
            assertTrue(finished.await(1, TimeUnit.SECONDS))
            assertNotNull(error.get())
            assertEquals(2L, vault.capture().owner.sessionEpoch)
        } finally {
            release.countDown()
            server.stop(0)
            transport.close()
            worker.join(1000)
        }
    }

    @Test(timeout = 7000)
    fun tlsHandshakeIsPartOfDeadlineAndActualPeerSocketIsClosed() {
        val listener = ServerSocket(0, 1, java.net.InetAddress.getByName("127.0.0.1"))
        val hello = CountDownLatch(1)
        val peerClosed = CountDownLatch(1)
        val finished = CountDownLatch(1)
        val socket = AtomicReference<Socket?>()
        val failure = AtomicReference<Throwable?>()
        val peer =
            Thread(
                    {
                        try {
                            listener.accept().use { accepted ->
                                socket.set(accepted)
                                accepted.soTimeout = 3000
                                val bytes = ByteArray(4096)
                                if (accepted.getInputStream().read(bytes) > 0) hello.countDown()
                                while (accepted.getInputStream().read(bytes) >= 0) {}
                                peerClosed.countDown()
                            }
                        } catch (_: Exception) {
                            peerClosed.countDown()
                        }
                    },
                    "dreamecho-tls-fixture",
                )
                .apply { isDaemon = true }
        val transport =
            HttpTransport(Endpoint("https://127.0.0.1:${listener.localPort}", false), 250)
        val worker =
            Thread(
                    {
                        try {
                            transport.request(
                                "GET",
                                "/api/dreamecho/v1/test",
                                null,
                                "Bearer synthetic",
                            )
                        } catch (error: Throwable) {
                            failure.set(error)
                        } finally {
                            finished.countDown()
                        }
                    },
                    "dreamecho-tls-client-fixture",
                )
                .apply { isDaemon = true }
        try {
            peer.start()
            worker.start()
            assertTrue(
                "The real TLS client must send ClientHello",
                hello.await(2, TimeUnit.SECONDS),
            )
            assertTrue(finished.await(1, TimeUnit.SECONDS))
            assertNotNull(failure.get())
            assertTrue(
                "Mature cancellation must close the actual connected socket",
                peerClosed.await(1, TimeUnit.SECONDS),
            )
        } finally {
            transport.close()
            socket.get()?.close()
            listener.close()
            worker.join(1000)
            peer.join(1000)
        }
    }

    @Test(timeout = 10000)
    fun statusFollowupsAndAuthenticationNeverReplayPostOrGet() {
        for (status in listOf(401, 408, 421, 503)) for (method in listOf("POST", "GET")) {
            val count = AtomicInteger()
            val denied = AtomicInteger()
            val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
            server.createContext("/api/dreamecho/v1/test") { exchange ->
                val attempt = count.incrementAndGet()
                exchange.requestBody.readBytes()
                exchange.responseHeaders.set("Retry-After", "0")
                exchange.responseHeaders.set("WWW-Authenticate", "Basic realm=\"fixture\"")
                exchange.responseHeaders.set("Content-Type", "application/json")
                exchange.sendResponseHeaders(if (attempt == 1) status else 200, 2)
                exchange.responseBody.use { stream -> stream.write("{}".toByteArray()) }
            }
            server.start()
            val transport = HttpTransport(endpoint(server), 2000) { denied.incrementAndGet() }
            try {
                assertThrows(Exception::class.java) {
                    transport.request(
                        method,
                        "/api/dreamecho/v1/test",
                        if (method == "POST") "{}" else null,
                        "Bearer synthetic",
                        "stable-key",
                    )
                }
                assertEquals("HTTP status must not purchase another wire attempt", 1, count.get())
                assertEquals(if (status == 401) 1 else 0, denied.get())
            } finally {
                transport.close()
                server.stop(0)
            }
        }
    }

    @Test(timeout = 10000)
    fun timedOutOriginalTurnRetainsIdentityAndRecoversOnlyByReadQuery() {
        val writes = AtomicInteger()
        val reads = CopyOnWriteArrayList<JsonObject>()
        val release = CountDownLatch(1)
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val handlers =
            Executors.newFixedThreadPool(2) { task ->
                Thread(task, "dreamecho-recovery-peer").apply { isDaemon = true }
            }
        server.executor = handlers
        val branch = "de_branch_" + "0".repeat(26)
        val originalKey = AtomicReference<String?>()
        server.createContext(DreamEchoRoutes.createTurn.path(mapOf("branchId" to branch))) {
            exchange ->
            writes.incrementAndGet()
            originalKey.set(exchange.requestHeaders.getFirst("Idempotency-Key"))
            exchange.requestBody.readBytes()
            release.await(5, TimeUnit.SECONDS)
            exchange.close()
        }
        server.createContext(DreamEchoRoutes.queryOperationRecovery.path()) { exchange ->
            reads.add(
                WireJson.parse(exchange.requestBody.readBytes().toString(Charsets.UTF_8)).jsonObject
            )
            val response = """{"kind":"not_located","resultIsNoncommitProof":false}""".toByteArray()
            exchange.responseHeaders.set("Content-Type", "application/json")
            exchange.sendResponseHeaders(200, response.size.toLong())
            exchange.responseBody.use { stream -> stream.write(response) }
        }
        server.start()
        val api = CoreHttpAdapter(HttpTransport(endpoint(server), 250))
        val vault = SessionVault()
        vault.switch(Credentials("de_principal_" + "0".repeat(26), 1, "synthetic"))
        val queue = OperationQueue(vault, api)
        try {
            val fixture =
                File(System.getProperty("dreamecho.repository"))
                    .resolve("contracts/examples/accepted/CreateTurnRequest.json")
                    .readText()
            val operation =
                queue.enqueue(
                    branch,
                    "original-timeout-key",
                    "de_clientmsg_" + "0".repeat(26),
                    fixture,
                )
            assertEquals(OperationState.UNKNOWN, queue.send(operation.localId).state)
            assertThrows(ProtocolViolation::class.java) { queue.send(operation.localId) }
            assertEquals(OperationState.UNKNOWN, queue.recover(operation.localId).state)
            assertEquals(OperationState.UNKNOWN, queue.recover(operation.localId).state)
            assertEquals(1, writes.get())
            assertEquals(2, reads.size)
            assertEquals(reads[0], reads[1])
            assertEquals(
                originalKey.get(),
                reads[0].getValue("originalIdempotencyKey").jsonPrimitive.content,
            )
            assertEquals(branch, reads[0].getValue("targetId").jsonPrimitive.content)
            assertFalse(reads[0].containsKey("newIdempotencyKey"))
        } finally {
            release.countDown()
            api.close()
            server.stop(0)
            handlers.shutdownNow()
        }
    }
}
