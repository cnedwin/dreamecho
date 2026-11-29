package com.dreamecho.player.application

import com.dreamecho.player.domain.*
import java.security.MessageDigest
import kotlinx.serialization.json.*
import org.erdtman.jcs.JsonCanonicalizer

/**
 * RFC8785 identities use the reference Java implementation listed by the RFC. The bounded precheck
 * rejects duplicate keys and invalid Unicode before parsing.
 */
object WireJson {
    private val json = Json {
        isLenient = false
        ignoreUnknownKeys = false
        allowSpecialFloatingPointValues = false
    }

    fun parse(raw: String): JsonElement {
        try {
            if (raw.length > 1_048_576) throw ProtocolViolation()
            Scanner(raw).check()
            return json.parseToJsonElement(canonicalChecked(raw))
        } catch (_: Exception) {
            throw ProtocolViolation("Invalid DreamEcho JSON")
        }
    }

    fun canonical(raw: String): String {
        if (raw.length > 1_048_576) throw ProtocolViolation()
        Scanner(raw).check()
        return canonicalChecked(raw)
    }

    private fun canonicalChecked(raw: String): String =
        try {
            JsonCanonicalizer("[$raw]").encodedString.let { value ->
                value.substring(1, value.length - 1)
            }
        } catch (_: Exception) {
            throw ProtocolViolation("Invalid DreamEcho canonical JSON")
        }

    fun hash(raw: String) = hashUtf8(canonical(raw))

    /** Source body identities hash exact UTF-8 text, without JSON quoting or normalization. */
    fun hashUtf8(raw: String): String {
        if (raw.length > 1_048_576) throw ProtocolViolation()
        validUnicode(raw)
        return "sha256:" +
            MessageDigest.getInstance("SHA-256")
                .digest(raw.toByteArray(Charsets.UTF_8))
                .joinToString("") { "%02x".format(it) }
    }

    private fun validUnicode(s: String) {
        var n = 0
        while (n < s.length) {
            val c = s[n++]
            if (c.isHighSurrogate()) {
                if (n >= s.length || !s[n++].isLowSurrogate()) throw ProtocolViolation()
            } else if (c.isLowSurrogate()) throw ProtocolViolation()
        }
    }

    private class Scanner(private val raw: String) {
        private var p = 0
        private var nodes = 0

        fun check() {
            value(0)
            ws()
            if (p != raw.length) throw ProtocolViolation()
        }

        private fun ws() {
            while (p < raw.length && raw[p] in " \t\r\n") p++
        }

        private fun take(c: Char) {
            ws()
            if (p >= raw.length || raw[p++] != c) throw ProtocolViolation()
        }

        private fun string(): String {
            ws()
            val start = p
            take('"')
            var escaped = false
            while (p < raw.length) {
                val c = raw[p++]
                if (c == '"' && !escaped) {
                    val value =
                        json.parseToJsonElement(raw.substring(start, p)).jsonPrimitive.content
                    validUnicode(value)
                    return value
                }
                if (c.code < 32) throw ProtocolViolation()
                if (c == '\\' && !escaped) escaped = true else escaped = false
            }
            throw ProtocolViolation()
        }

        private fun value(depth: Int) {
            if (depth > 64 || ++nodes > 32768) throw ProtocolViolation()
            ws()
            if (p >= raw.length) throw ProtocolViolation()
            when (raw[p]) {
                '{' -> {
                    p++
                    ws()
                    val keys = mutableSetOf<String>()
                    if (p < raw.length && raw[p] == '}') {
                        p++
                        return
                    }
                    while (true) {
                        val key = string()
                        if (!keys.add(key)) throw ProtocolViolation()
                        take(':')
                        value(depth + 1)
                        ws()
                        if (p < raw.length && raw[p] == '}') {
                            p++
                            return
                        }
                        take(',')
                    }
                }
                '[' -> {
                    p++
                    ws()
                    if (p < raw.length && raw[p] == ']') {
                        p++
                        return
                    }
                    while (true) {
                        value(depth + 1)
                        ws()
                        if (p < raw.length && raw[p] == ']') {
                            p++
                            return
                        }
                        take(',')
                    }
                }
                '"' -> string()
                else -> {
                    val start = p
                    while (p < raw.length && raw[p] !in " \t\r\n,]}") p++
                    val atom = raw.substring(start, p)
                    if (
                        atom !in setOf("true", "false", "null") &&
                            !Regex("-?(0|[1-9][0-9]*)(\\.[0-9]+)?([eE][+-]?[0-9]+)?").matches(atom)
                    )
                        throw ProtocolViolation()
                }
            }
        }
    }
}

fun JsonElement.objectValue(): JsonObject = this as? JsonObject ?: throw ProtocolViolation()

fun JsonObject.exact(required: Set<String>, optional: Set<String> = emptySet()): JsonObject {
    if (!this.keys.containsAll(required) || this.keys.any { it !in required && it !in optional })
        throw ProtocolViolation()
    return this
}

fun JsonObject.text(key: String): String {
    val v = this[key] as? JsonPrimitive ?: throw ProtocolViolation()
    if (!v.isString) throw ProtocolViolation()
    return v.content
}

fun JsonObject.counter(key: String): Long {
    val v = this[key] as? JsonPrimitive ?: throw ProtocolViolation()
    if (v.isString) throw ProtocolViolation()
    return v.longOrNull?.takeIf(::validCounter) ?: throw ProtocolViolation()
}
