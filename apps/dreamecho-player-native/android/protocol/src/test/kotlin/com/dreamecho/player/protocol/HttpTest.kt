package com.dreamecho.player.protocol

import com.dreamecho.player.adapters.*
import com.dreamecho.player.domain.*
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.*
import org.junit.Test

class HttpTest {
    @Test
    fun forbiddenAndMissingResourceDoNotInvalidateAnOtherwiseCurrentSession() {
        for (code in listOf(403, 404)) {
            val invalidated = AtomicInteger()
            val denied = AtomicInteger()
            val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
            server.createContext("/api/dreamecho/v1/test") { e ->
                e.sendResponseHeaders(code, -1)
                e.close()
            }
            server.start()
            val transport =
                HttpTransport(
                    Endpoint("http://127.0.0.1:${server.address.port}", true),
                    onResourceDenied = { denied.incrementAndGet() },
                ) {
                    invalidated.incrementAndGet()
                }
            try {
                assertThrows(Exception::class.java) {
                    transport.request(
                        "GET",
                        "/api/dreamecho/v1/test",
                        null,
                        "Bearer current-valid-session",
                    )
                }
                assertEquals(1, denied.get())
                assertEquals(0, invalidated.get())
            } finally {
                transport.close()
                server.stop(0)
            }
        }
    }

    @Test
    fun authorizationFailureDisposesTheBoundSessionWithoutEchoingBody() {
        val denied = AtomicInteger()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/dreamecho/v1/test") { e ->
            e.sendResponseHeaders(401, -1)
            e.close()
        }
        server.start()
        try {
            val transport =
                HttpTransport(Endpoint("http://127.0.0.1:${server.address.port}", true)) {
                    denied.incrementAndGet()
                }
            assertThrows(ProtocolViolation::class.java) {
                transport.request("GET", "/api/dreamecho/v1/test", null, "Bearer synthetic")
            }
            assertEquals(1, denied.get())
            transport.close()
        } finally {
            server.stop(0)
        }
    }

    @Test
    fun realDroppedHttpResponseDoesNotReplayOriginalPost() {
        val count = AtomicInteger()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/dreamecho/v1/test") { exchange ->
            count.incrementAndGet()
            exchange.requestBody.readBytes()
            exchange.close()
        }
        server.start()
        try {
            val transport = HttpTransport(Endpoint("http://127.0.0.1:${server.address.port}", true))
            assertThrows(Exception::class.java) {
                transport.request(
                    "POST",
                    "/api/dreamecho/v1/test",
                    "{}",
                    "Bearer synthetic",
                    "original-key",
                )
            }
            assertEquals(1, count.get())
            transport.close()
        } finally {
            server.stop(0)
        }
    }

    @Test
    fun redirectDoesNotForwardAuthorizationOrReplayWrite() {
        val count = AtomicInteger()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/dreamecho/v1/test") { e ->
            e.requestBody.readBytes()
            e.responseHeaders.set("Location", "/api/dreamecho/v1/forbidden")
            e.sendResponseHeaders(307, -1)
            e.close()
        }
        server.createContext("/api/dreamecho/v1/forbidden") { e ->
            count.incrementAndGet()
            e.sendResponseHeaders(200, -1)
            e.close()
        }
        server.start()
        try {
            val transport = HttpTransport(Endpoint("http://127.0.0.1:${server.address.port}", true))
            assertThrows(ProtocolViolation::class.java) {
                transport.request(
                    "POST",
                    "/api/dreamecho/v1/test",
                    "{}",
                    "Bearer synthetic",
                    "original-key",
                )
            }
            assertEquals(0, count.get())
            transport.close()
        } finally {
            server.stop(0)
        }
    }
}
