package com.dreamecho.player.protocol

import com.dreamecho.player.adapters.*
import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import java.io.File
import org.junit.Assert.*
import org.junit.Test

class WireTest {
    @Test
    fun businessJsonBindsEveryFieldAndRejectsAmbiguity() {
        assertEquals("{\"a\":1,\"z\":\"探索 <>&\"}", WireJson.canonical("""{"z":"探索 <>&","a":1}"""))
        for (raw in
            listOf(
                """{"a":1,"a":2}""",
                """{"a":1}{}""",
                """{"a":NaN}""",
            )) {
            assertThrows(ProtocolViolation::class.java) { WireJson.canonical(raw) }
        }
        assertNotEquals(
            WireJson.hash("""{"intent":{"type":"say","text":"hello"},"locale":"en-US"}"""),
            WireJson.hash("""{"intent":{"type":"say","text":"hello"},"locale":"ja-JP"}"""),
        )
        assertThrows(ProtocolViolation::class.java) {
            WireJson.parse("""{"a":9007199254740992}""").objectValue().counter("a")
        }
    }

    @Test
    fun rfc8785NormalizesValidNumericRepresentationsAcrossPlatforms() {
        assertEquals("{\"n\":1,\"zero\":0}", WireJson.canonical("""{"zero":-0.0,"n":1.0}"""))
        assertEquals(
            "{\"n\":1e+30,\"small\":0.002}",
            WireJson.canonical("""{"small":2e-3,"n":1E30}"""),
        )
        assertEquals(1L, WireJson.parse("""{"a":1.0}""").objectValue().counter("a"))
    }

    @Test
    fun nativeSemanticIdentityMatchesActualCanonicalPolicy() {
        val root = File(System.getProperty("dreamecho.repository"))
        val actual =
            WireJson.hash(
                root.resolve("contracts/examples/accepted/Static2DSemanticsPolicy.json").readText()
            )
        assertEquals(NativeCapabilities.semanticIdentity, actual)
    }

    @Test
    fun endpointAdmissionNeverSendsCredentialsToAnInsecureProductionOrigin() {
        Endpoint("https://core.example.test", false)
        Endpoint("http://10.0.2.2:8080", true)
        for (url in
            listOf(
                "http://core.example.test",
                "http://127.0.0.1:8080",
                "https://user:secret@core.example.test",
                "https://core.example.test/?token=secret",
                "https://core.example.test/path",
            )) {
            assertThrows(ProtocolViolation::class.java) { Endpoint(url, false) }
        }
        assertThrows(ProtocolViolation::class.java) {
            Endpoint("http://remote.example.test:8080", true)
        }
    }
}
