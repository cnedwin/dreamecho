package com.dreamecho.player.protocol

import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import com.dreamecho.player.ports.*
import org.junit.Assert.*
import org.junit.Test

class ProtocolTest {
    @Test
    fun failedDisposalEnrollmentPublishesNoOperationAndRetainsNoKey() {
        val vault = SessionVault()
        vault.switch(credentials())
        var switchOnce = true
        val raced =
            object : SessionAccess by vault {
                override fun track(value: SessionBinding, dispose: () -> Unit) {
                    if (switchOnce) {
                        switchOnce = false
                        vault.switch(credentials('1'))
                    }
                    vault.track(value, dispose)
                }
            }
        val queue =
            OperationQueue(
                raced,
                object : OperationPort {
                    override fun createTurn(
                        request: OriginalTurn,
                        authorization: String,
                    ): AcceptedTurn = throw AssertionError("No write permitted")

                    override fun recover(request: RecoveryQuery, authorization: String): Recovery =
                        throw AssertionError("No read expected")
                },
            )
        assertThrows(ProtocolViolation::class.java) {
            queue.enqueue(id("branch"), "original-key", id("clientmsg"), "{}")
        }
        assertThrows(ProtocolViolation::class.java) { queue.view("dreamecho-local-1") }
        vault.switch(credentials())
        assertEquals(
            OperationState.QUEUED,
            queue.enqueue(id("branch"), "original-key", id("clientmsg"), "{}").state,
        )
    }

    private fun id(kind: String, c: Char = '0') = "de_${kind}_" + c.toString().repeat(26)

    private fun credentials(c: Char = '0') = Credentials(id("principal", c), 1, "secret-token-$c")

    @Test
    fun switchingSessionDisposesAllResourcesAndRejectsOldBinding() {
        val vault = SessionVault()
        vault.switch(credentials())
        val old = vault.capture()
        var disposed = 0
        val bytes = byteArrayOf(1, 2, 3)
        vault.track(old) {
            disposed++
            throw IllegalStateException("one bad handle")
        }
        vault.track(old) {
            disposed++
            bytes.fill(0)
        }
        vault.switch(credentials('1'))
        assertEquals(2, disposed)
        assertArrayEquals(byteArrayOf(0, 0, 0), bytes)
        assertThrows(ProtocolViolation::class.java) { vault.authorize(old) }
    }

    @Test
    fun unknownWriteCanOnlyInspectOriginalAndCannotResend() {
        val vault = SessionVault()
        vault.switch(credentials())
        var writes = 0
        var inspections = 0
        val queue =
            OperationQueue(
                vault,
                object : OperationPort {
                    override fun createTurn(
                        request: OriginalTurn,
                        authorization: String,
                    ): AcceptedTurn {
                        writes++
                        throw java.io.IOException("lost ACK")
                    }

                    override fun recover(request: RecoveryQuery, authorization: String): Recovery {
                        inspections++
                        return Recovery.NotLocated
                    }
                },
            )
        val pending =
            queue.enqueue(id("branch"), "original-key", id("clientmsg"), """{"locale":"en-US"}""")
        assertEquals(OperationState.UNKNOWN, queue.send(pending.localId).state)
        assertThrows(ProtocolViolation::class.java) { queue.send(pending.localId) }
        assertEquals(OperationState.UNKNOWN, queue.recover(pending.localId).state)
        assertEquals(1, writes)
        assertEquals(1, inspections)
        assertThrows(ProtocolViolation::class.java) {
            queue.enqueue(id("branch"), "new-key", id("clientmsg", '1'), "{}")
        }
    }

    @Test
    fun lateAckAfterAccountSwitchNeverBindsServerIdentity() {
        val vault = SessionVault()
        vault.switch(credentials())
        val queue =
            OperationQueue(
                vault,
                object : OperationPort {
                    override fun createTurn(
                        request: OriginalTurn,
                        authorization: String,
                    ): AcceptedTurn {
                        vault.switch(credentials('1'))
                        return AcceptedTurn(id("operation"), id("run"), id("turn"))
                    }

                    override fun recover(request: RecoveryQuery, authorization: String) =
                        Recovery.NotLocated
                },
            )
        val pending = queue.enqueue(id("branch"), "original-key", id("clientmsg"), "{}")
        assertEquals(OperationState.DISPOSED, queue.send(pending.localId).state)
        assertNull(queue.view(pending.localId).accepted)
    }

    @Test
    fun quoteIsBoundToExactIntentOwnerAndRevision() {
        val owner = Owner(id("principal"), 1)
        val quote =
            QuoteAcceptance(
                owner,
                id("branch"),
                2,
                "sha256:" + "a".repeat(64),
                id("quote"),
                "1",
                2000,
            )
        quote.requireMatch(owner, id("branch"), 2, "sha256:" + "a".repeat(64), 1000)
        assertThrows(ProtocolViolation::class.java) {
            quote.requireMatch(owner, id("branch"), 3, "sha256:" + "a".repeat(64), 1000)
        }
        assertThrows(ProtocolViolation::class.java) {
            quote.requireMatch(
                Owner(id("principal", '1'), 1),
                id("branch"),
                2,
                "sha256:" + "a".repeat(64),
                1000,
            )
        }
        assertThrows(ProtocolViolation::class.java) {
            quote.requireMatch(owner, id("branch"), 2, "sha256:" + "b".repeat(64), 1000)
        }
        assertThrows(ProtocolViolation::class.java) {
            quote.requireMatch(owner, id("branch"), 2, "sha256:" + "a".repeat(64), 2000)
        }
    }
}
