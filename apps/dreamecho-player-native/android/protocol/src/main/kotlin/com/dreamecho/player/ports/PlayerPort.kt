package com.dreamecho.player.ports

import com.dreamecho.player.domain.*

interface PlayerPort : OperationPort, AutoCloseable {
    fun worldRequest(contentVersion: String): String

    fun worldFingerprint(rawRequest: String): String

    fun createWorld(rawRequest: String, key: String, authorization: String): WorldSession

    fun inspectWorld(key: String, fingerprint: String, authorization: String): WorldSession?

    fun quote(
        owner: Owner,
        world: WorldSession,
        text: String,
        key: String,
        authorization: String,
    ): QuoteOffer

    fun quoteRequestFingerprint(world: WorldSession, text: String): String

    fun inspectQuote(
        owner: Owner,
        world: WorldSession,
        text: String,
        key: String,
        fingerprint: String,
        authorization: String,
    ): QuoteOffer?

    fun turnBody(
        world: WorldSession,
        text: String,
        quote: QuoteOffer,
        clientMessageId: String,
    ): String

    fun actionFingerprint(world: WorldSession, text: String): String

    fun readRun(runId: String, authorization: String): RunSnapshot

    fun presentation(proof: RunProof, authorization: String): Pair<String, String>?
}
