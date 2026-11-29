package com.dreamecho.player.adapters

import com.dreamecho.player.domain.ProtocolViolation
import java.net.URI

class Endpoint(raw: String, developmentLoopback: Boolean) {
    val origin: String

    init {
        val uri =
            try {
                URI(raw)
            } catch (_: Exception) {
                throw ProtocolViolation()
            }
        val loopback = uri.host in setOf("localhost", "127.0.0.1", "[::1]", "::1", "10.0.2.2")
        if (
            uri.host.isNullOrEmpty() ||
                uri.rawUserInfo != null ||
                uri.rawQuery != null ||
                uri.rawFragment != null ||
                uri.rawPath !in setOf("", "/") ||
                !(uri.scheme == "https" || developmentLoopback && uri.scheme == "http" && loopback)
        )
            throw ProtocolViolation()
        origin = URI(uri.scheme, null, uri.host, uri.port, null, null, null).toASCIIString()
    }
}
