package com.dreamecho.player.application

/** Tracks UI edit ownership without retaining any account text. */
class AccountEditTicket
internal constructor(internal val owner: AccountEditGuard, internal val generation: Long)

class AccountEditGuard {
    private var generation = 0L
    private var disposed = false

    fun changed() {
        if (!disposed) generation++
    }

    fun capture() = AccountEditTicket(this, generation)

    fun mayClear(ticket: AccountEditTicket, saved: Boolean) =
        saved && !disposed && ticket.owner === this && ticket.generation == generation

    fun dispose() {
        disposed = true
        generation++
    }
}
