package com.dreamecho.player.protocol

import com.dreamecho.player.adapters.Endpoint
import com.dreamecho.player.adapters.HttpTransport
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.*
import org.junit.Test

/** Real local HTTP peers; these fixtures never claim business database acceptance. */
class HttpDeadlineTest {
    @Test(timeout = 7000)
    fun slowResponseHeadersCannotOutliveWholeRequestDeadline() = slowPeer(false)

    @Test(timeout = 7000)
    fun continuouslyProgressingBodyCannotResetWholeRequestDeadline() = slowPeer(true)

    private fun slowPeer(streamBody: Boolean) {
        val received = CountDownLatch(1)
        val release = CountDownLatch(1)
        val finished = CountDownLatch(1)
        val requests = AtomicInteger()
        val failure = AtomicReference<Throwable?>()
        val sentBytes = AtomicInteger()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/dreamecho/v1/test") { exchange ->
            try {
                requests.incrementAndGet()
                exchange.requestBody.readBytes()
                if (streamBody) {
                    exchange.responseHeaders.set("Content-Type", "application/json")
                    exchange.sendResponseHeaders(200, 0)
                    exchange.responseBody.write("{\"line\":\"".toByteArray())
                    exchange.responseBody.flush()
                    received.countDown()
                    repeat(300) {
                        if (release.count == 0L) return@repeat
                        exchange.responseBody.write('a'.code)
                        exchange.responseBody.flush()
                        sentBytes.incrementAndGet()
                        Thread.sleep(10)
                    }
                    exchange.responseBody.write("\"}".toByteArray())
                } else {
                    received.countDown()
                    release.await(4, TimeUnit.SECONDS)
                    exchange.responseHeaders.set("Content-Type", "application/json")
                    exchange.sendResponseHeaders(200, 2)
                    exchange.responseBody.write("{}".toByteArray())
                }
            } catch (_: Exception) {
                // A real socket close is expected after cancellation.
            } finally {
                exchange.close()
            }
        }
        server.start()
        val transport =
            HttpTransport(
                Endpoint("http://127.0.0.1:${server.address.port}", true),
                requestTimeoutMillis = 250,
            )
        val worker =
            Thread(
                    {
                        try {
                            transport.request(
                                "POST",
                                "/api/dreamecho/v1/test",
                                "{}",
                                "Bearer synthetic",
                                "original-key",
                            )
                        } catch (error: Throwable) {
                            failure.set(error)
                        } finally {
                            finished.countDown()
                        }
                    },
                    "dreamecho-deadline-fixture",
                )
                .apply { isDaemon = true }
        try {
            worker.start()
            assertTrue(
                "The real peer must receive the original request",
                received.await(2, TimeUnit.SECONDS),
            )
            assertTrue(
                "A progressing peer must not extend the 250ms whole-call deadline",
                finished.await(1000, TimeUnit.MILLISECONDS),
            )
            assertNotNull("The incomplete response cannot be admitted as success", failure.get())
            assertEquals("An unknown original write must not be replayed", 1, requests.get())
            if (streamBody) assertTrue(sentBytes.get() > 0)
        } finally {
            release.countDown()
            server.stop(0)
            transport.close()
            worker.join(1000)
        }
    }
}
