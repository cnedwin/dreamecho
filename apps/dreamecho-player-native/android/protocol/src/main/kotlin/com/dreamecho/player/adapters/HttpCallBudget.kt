package com.dreamecho.player.adapters

import java.io.IOException
import java.io.InterruptedIOException
import java.lang.Thread
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executor
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import okhttp3.Call

/** Caller completion and actual network retirement are deliberately separate. */
internal class HttpCallBudget(
    private val call: Call,
    private val requestBytes: ByteArray?,
    private val cancellations: Executor,
    private val release: () -> Unit,
) {
    private val lock = Any()
    private val completed = CountDownLatch(1)
    private var outcomeReady = false
    private var value: String? = null
    private var failure: Exception? = null
    private var networkDone = false
    private var cancellationDone = true
    private var cancellationStarted = false
    private var released = false

    fun awaitUntil(deadline: Long): String {
        try {
            val remaining = deadline - System.nanoTime()
            if (remaining <= 0 || !completed.await(remaining, TimeUnit.NANOSECONDS)) abort()
        } catch (_: InterruptedException) {
            // Restore the caller's flag; cancellation uses Call.cancel, never interrupt.
            Thread.currentThread().interrupt()
            abort()
        }
        if (deadline - System.nanoTime() <= 0) abort()
        return synchronized(lock) {
            failure?.let { error -> throw error }
            value ?: throw IOException("DreamEcho request is unavailable")
        }
    }

    fun abort() {
        val cancel =
            synchronized(lock) {
                value = null
                failure =
                    InterruptedIOException("DreamEcho request expired or its session was disposed")
                outcomeReady = true
                requestBytes?.fill(0)
                if (!networkDone && !cancellationStarted) {
                    cancellationStarted = true
                    cancellationDone = false
                    true
                } else false
            }
        completed.countDown()
        if (cancel) {
            try {
                cancellations.execute {
                    try {
                        call.cancel()
                    } finally {
                        synchronized(lock) { cancellationDone = true }
                        retireIfComplete()
                    }
                }
            } catch (_: RejectedExecutionException) {
                // Keep the slot occupied if cleanup cannot be scheduled. Never
                // run a blocking cancellation on the UI or create a new worker.
            }
        }
    }

    fun networkFinished(result: String?, error: Exception?) {
        synchronized(lock) {
            networkDone = true
            requestBytes?.fill(0)
            if (!outcomeReady) {
                outcomeReady = true
                value = result
                failure = error
            }
        }
        completed.countDown()
        retireIfComplete()
    }

    private fun retireIfComplete() {
        val retire =
            synchronized(lock) {
                if (networkDone && cancellationDone && !released) {
                    released = true
                    true
                } else false
            }
        if (retire) release()
    }
}
