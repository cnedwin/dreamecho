package com.dreamecho.player.application

import com.dreamecho.player.domain.*

/** Credentials live only in memory; neither tokens nor full private bodies enter logs. */
class Credentials(val principalId: String, val sessionEpoch: Long, accessToken: String) {
    internal val token = accessToken

    init {
        Owner(principalId, sessionEpoch)
        if (
            accessToken.isBlank() ||
                accessToken.length > 8192 ||
                accessToken.any { it == '\r' || it == '\n' }
        )
            throw ProtocolViolation()
    }

    override fun toString() = "Credentials(redacted)"
}

class SessionBinding internal constructor(val owner: Owner)

interface SessionAccess {
    fun capture(): SessionBinding

    fun requireCurrent(value: SessionBinding)

    fun authorize(value: SessionBinding): String

    fun track(value: SessionBinding, dispose: () -> Unit)

    fun clearIfCurrent(expected: SessionBinding): Boolean
}

class SessionVault : SessionAccess {
    private var credentials: Credentials? = null
    private var binding: SessionBinding? = null
    private val disposals = mutableListOf<() -> Unit>()
    private val switching = Any()
    private var generation = 0L

    fun switch(next: Credentials?) =
        synchronized(switching) {
            val ticket: Long
            val cleanup: List<() -> Unit>
            synchronized(this) {
                ticket = ++generation
                credentials = null
                binding = null
                cleanup = disposals.toList()
                disposals.clear()
            }
            for (dispose in cleanup) try {
                dispose()
            } catch (_: Exception) {
                /* Release remaining owners even if one handle fails. */
            }
            synchronized(this) {
                if (ticket == generation && next != null) {
                    credentials = next
                    binding = SessionBinding(Owner(next.principalId, next.sessionEpoch))
                }
            }
        }

    @Synchronized
    override fun capture() = binding ?: throw ProtocolViolation("No active DreamEcho session")

    override fun clearIfCurrent(expected: SessionBinding): Boolean =
        synchronized(switching) {
            val matches = synchronized(this) { binding === expected }
            if (matches) switch(null)
            matches
        }

    @Synchronized
    override fun requireCurrent(value: SessionBinding) {
        if (binding !== value || credentials == null)
            throw ProtocolViolation("DreamEcho session changed")
    }

    @Synchronized
    override fun authorize(value: SessionBinding): String {
        requireCurrent(value)
        return "Bearer " + credentials!!.token
    }

    @Synchronized
    override fun track(value: SessionBinding, dispose: () -> Unit) {
        requireCurrent(value)
        disposals.add(dispose)
    }
}
