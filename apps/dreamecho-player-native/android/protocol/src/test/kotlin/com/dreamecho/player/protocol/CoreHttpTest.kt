package com.dreamecho.player.protocol

import com.dreamecho.player.adapters.*
import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import com.sun.net.httpserver.HttpServer
import java.io.File
import java.net.InetSocketAddress
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

class CoreHttpTest {
    @Test
    fun canonicalWorldAndTurnBodiesUseContractAndNeverIncludeCredentials() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        var request = ""
        val root = File(System.getProperty("dreamecho.repository"))
        server.createContext("/api/dreamecho/v1/world-instances") { e ->
            request = e.requestBody.readBytes().toString(Charsets.UTF_8)
            val response =
                WireJson.parse(
                        root
                            .resolve("contracts/examples/accepted/CreateWorldInstanceResponse.json")
                            .readText()
                    )
                    .jsonObject
                    .toMutableMap()
            val admission = response.getValue("compatibility").jsonObject.toMutableMap()
            admission["clientKind"] = JsonPrimitive("native")
            admission["capabilitiesHash"] =
                JsonPrimitive(WireJson.hash(NativeCapabilities.json().toString()))
            admission["approvedFallbackSemanticIdentity"] =
                JsonPrimitive(NativeCapabilities.semanticIdentity)
            admission["expiresAt"] = JsonPrimitive("2099-01-01T00:00:00Z")
            response["compatibility"] = JsonObject(admission)
            val body = JsonObject(response).toString().toByteArray()
            e.responseHeaders.set("Content-Type", "application/json")
            e.sendResponseHeaders(201, body.size.toLong())
            e.responseBody.use { it.write(body) }
        }
        server.start()
        try {
            val api =
                CoreHttpAdapter(
                    HttpTransport(Endpoint("http://127.0.0.1:${server.address.port}", true))
                )
            val body = api.worldRequest("sha256:" + "a".repeat(64))
            api.createWorld(body, "original-world", "Bearer synthetic-private-token")
            val decoded = WireJson.parse(request).jsonObject
            assertEquals(
                setOf("publishedContentVersion", "locale", "clientCapabilities"),
                decoded.keys,
            )
            assertFalse(request.contains("synthetic-private-token"))
            assertFalse(request.contains("principalId"))
            assertEquals(
                "native",
                decoded
                    .getValue("clientCapabilities")
                    .jsonObject
                    .getValue("clientKind")
                    .jsonPrimitive
                    .content,
            )
            assertEquals(api.worldFingerprint(body), api.worldFingerprint(WireJson.canonical(body)))
            api.close()
        } finally {
            server.stop(0)
        }
    }

    @Test
    fun privateOrWrongIdentityOutputCannotBecomeAcceptedTurn() {
        val root = File(System.getProperty("dreamecho.repository"))
        val spec =
            WireJson.parse(root.resolve("contracts/openapi/public.openapi.json").readText())
                .jsonObject
        val path =
            spec
                .getValue("paths")
                .jsonObject
                .entries
                .single { (_, item) ->
                    item.jsonObject["post"]
                        ?.jsonObject
                        ?.get("operationId")
                        ?.jsonPrimitive
                        ?.content == "createTurn"
                }
                .key
                .replace("{branchId}", "de_branch_" + "0".repeat(26))
        val calls = AtomicInteger()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext(path) { e ->
            calls.incrementAndGet()
            e.requestBody.readBytes()
            val body = """{"secret":"private profile"}""".toByteArray()
            e.responseHeaders.set("Content-Type", "application/json")
            e.sendResponseHeaders(202, body.size.toLong())
            e.responseBody.use { it.write(body) }
        }
        server.start()
        try {
            val api =
                CoreHttpAdapter(
                    HttpTransport(Endpoint("http://127.0.0.1:${server.address.port}", true))
                )
            val request =
                OriginalTurn(
                    "local",
                    Owner("de_principal_" + "0".repeat(26), 1),
                    "de_branch_" + "0".repeat(26),
                    "original-key",
                    "de_clientmsg_" + "0".repeat(26),
                    "sha256:" + "a".repeat(64),
                    "{}",
                )
            assertThrows(ProtocolViolation::class.java) {
                api.createTurn(request, "Bearer synthetic")
            }
            assertEquals(
                "Native transport must contact the canonical createTurn route",
                1,
                calls.get(),
            )
            api.close()
        } finally {
            server.stop(0)
        }
    }
}
