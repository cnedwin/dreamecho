package com.dreamecho.player.adapters

import com.dreamecho.player.application.WireJson
import com.dreamecho.player.domain.ProtocolViolation
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.lang.Thread
import java.nio.ByteBuffer
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Semaphore
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import okhttp3.Authenticator
import okhttp3.Call
import okhttp3.Callback
import okhttp3.ConnectionPool
import okhttp3.CookieJar
import okhttp3.Dispatcher
import okhttp3.MediaType
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.Response
import okio.BufferedSink

class CoreHttpFailure(val status: Int) :
    IllegalStateException("DreamEcho Core did not acknowledge the request")

/** One bounded original wire attempt; timeout is never evidence of business rollback. */
class HttpTransport(
    private val endpoint: Endpoint,
    private val requestTimeoutMillis: Long = 30_000,
    private val onResourceDenied: () -> Unit = {},
    private val onAccessDenied: () -> Unit = {},
) : AutoCloseable {
    private val closed = AtomicBoolean()
    private val active = ConcurrentHashMap.newKeySet<HttpCallBudget>()

    init {
        if (requestTimeoutMillis !in 100..30_000) throw ProtocolViolation()
    }

    fun request(
        method: String,
        path: String,
        body: String?,
        authorization: String,
        key: String? = null,
    ): String {
        val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(requestTimeoutMillis)
        if (
            closed.get() ||
                method !in setOf("GET", "POST") ||
                !path.startsWith("/api/dreamecho/v1/") ||
                path.contains("..") ||
                path.contains('?') ||
                path.contains('#') ||
                !authorization.startsWith("Bearer ") ||
                authorization.any { letter -> letter == '\r' || letter == '\n' } ||
                key?.any { letter -> letter.code < 32 } == true ||
                method == "GET" && body != null
        )
            throw ProtocolViolation()
        if (!capacity.tryAcquire()) throw IOException("DreamEcho network capacity is occupied")
        var bytes: ByteArray? = null
        var enrolled: HttpCallBudget? = null
        try {
            bytes = body?.let { value ->
                WireJson.parse(value)
                value.toByteArray(Charsets.UTF_8)
            }
            if (bytes != null && bytes.size > MAX_BYTES) throw ProtocolViolation()
            val attempted = AtomicBoolean()
            val client =
                baseClient
                    .newBuilder()
                    .callTimeout(requestTimeoutMillis, TimeUnit.MILLISECONDS)
                    .addNetworkInterceptor { chain ->
                        if (closed.get() || deadline - System.nanoTime() <= 0)
                            throw IOException(
                                "DreamEcho request is no longer authorized for dispatch"
                            )
                        if (!attempted.compareAndSet(false, true))
                            throw IOException("DreamEcho refuses automatic HTTP follow-ups")
                        chain.proceed(chain.request())
                    }
                    .build()
            val request =
                Request.Builder()
                    .url(endpoint.origin + path)
                    .header("Authorization", authorization)
                    .header("Accept", "application/json")
                    .header("Accept-Encoding", "identity")
                    .apply { if (key != null) this.header("Idempotency-Key", key) }
                    .method(
                        method,
                        if (method == "POST") OneShotBody(bytes ?: ByteArray(0)) else null,
                    )
                    .build()
            val call = client.newCall(request)
            lateinit var pending: HttpCallBudget
            pending =
                HttpCallBudget(call, bytes, cancellations) {
                    active.remove(pending)
                    capacity.release()
                }
            enrolled = pending
            active.add(pending)
            if (closed.get() || deadline - System.nanoTime() <= 0) {
                pending.abort()
                pending.networkFinished(null, IOException("DreamEcho request was not dispatched"))
            } else {
                try {
                    call.enqueue(
                        object : Callback {
                            override fun onFailure(call: Call, e: IOException) {
                                pending.networkFinished(null, e)
                            }

                            override fun onResponse(call: Call, response: Response) {
                                var value: String? = null
                                var error: Exception? = null
                                try {
                                    response.use { received ->
                                        if (closed.get() || deadline - System.nanoTime() <= 0)
                                            throw IOException("DreamEcho request deadline elapsed")
                                        if (received.code == 401) onAccessDenied()
                                        if (received.code in setOf(403, 404)) onResourceDenied()
                                        if (received.code !in 200..299) {
                                            if (received.code in setOf(400, 403, 409, 422))
                                                throw CoreHttpFailure(received.code)
                                            throw ProtocolViolation(
                                                "DreamEcho Core did not acknowledge the request"
                                            )
                                        }
                                        if (
                                            !received
                                                .header("Content-Type")
                                                ?.substringBefore(';')
                                                ?.trim()
                                                .equals("application/json", ignoreCase = true)
                                        )
                                            throw ProtocolViolation()
                                        val result =
                                            received.body.byteStream().use { stream ->
                                                val sink = ByteArrayOutputStream()
                                                val buffer = ByteArray(8192)
                                                try {
                                                    while (true) {
                                                        val count = stream.read(buffer)
                                                        if (count < 0) break
                                                        if (sink.size() + count > MAX_BYTES)
                                                            throw ProtocolViolation()
                                                        sink.write(buffer, 0, count)
                                                    }
                                                    sink.toByteArray()
                                                } finally {
                                                    buffer.fill(0)
                                                }
                                            }
                                        try {
                                            if (closed.get() || deadline - System.nanoTime() <= 0)
                                                throw IOException(
                                                    "DreamEcho request deadline elapsed"
                                                )
                                            value =
                                                Charsets.UTF_8.newDecoder()
                                                    .decode(ByteBuffer.wrap(result))
                                                    .toString()
                                                    .also { text -> WireJson.parse(text) }
                                        } finally {
                                            result.fill(0)
                                        }
                                    }
                                } catch (failure: Exception) {
                                    error = failure
                                } finally {
                                    pending.networkFinished(value, error)
                                }
                            }
                        }
                    )
                } catch (failure: Exception) {
                    pending.networkFinished(null, failure)
                }
            }
            return pending.awaitUntil(deadline)
        } finally {
            if (enrolled == null) {
                bytes?.fill(0)
                capacity.release()
            }
        }
    }

    override fun close() {
        if (closed.compareAndSet(false, true)) active.forEach { pending -> pending.abort() }
    }

    private class OneShotBody(private val bytes: ByteArray) : RequestBody() {
        private val written = AtomicBoolean()

        override fun contentType(): MediaType = "application/json".toMediaType()

        override fun contentLength(): Long = bytes.size.toLong()

        override fun isOneShot(): Boolean = true

        override fun writeTo(sink: BufferedSink) {
            if (!written.compareAndSet(false, true))
                throw IOException("DreamEcho body cannot be replayed")
            sink.write(bytes)
        }
    }

    companion object {
        private const val MAX_BYTES = 1_048_576
        private const val MAX_CALLS = 4
        private val capacity = Semaphore(MAX_CALLS)
        private val workers =
            ThreadPoolExecutor(
                    MAX_CALLS,
                    MAX_CALLS,
                    30,
                    TimeUnit.SECONDS,
                    ArrayBlockingQueue(MAX_CALLS),
                    { task -> Thread(task, "dreamecho-native-http").apply { isDaemon = true } },
                    ThreadPoolExecutor.AbortPolicy(),
                )
                .apply { this.allowCoreThreadTimeOut(true) }
        private val cancellations =
            ThreadPoolExecutor(
                    1,
                    1,
                    30,
                    TimeUnit.SECONDS,
                    ArrayBlockingQueue(MAX_CALLS),
                    { task ->
                        Thread(task, "dreamecho-native-http-cancel").apply { isDaemon = true }
                    },
                    ThreadPoolExecutor.AbortPolicy(),
                )
                .apply { this.allowCoreThreadTimeOut(true) }
        private val dispatcher =
            Dispatcher(workers).apply {
                maxRequests = MAX_CALLS
                maxRequestsPerHost = MAX_CALLS
            }
        private val baseClient =
            OkHttpClient.Builder()
                .dispatcher(dispatcher)
                .connectionPool(ConnectionPool(0, 1, TimeUnit.SECONDS))
                .connectTimeout(5, TimeUnit.SECONDS)
                .readTimeout(15, TimeUnit.SECONDS)
                .writeTimeout(15, TimeUnit.SECONDS)
                .retryOnConnectionFailure(false)
                .fastFallback(false)
                .followRedirects(false)
                .followSslRedirects(false)
                .authenticator(Authenticator.NONE)
                .proxyAuthenticator(Authenticator.NONE)
                .cookieJar(CookieJar.NO_COOKIES)
                .cache(null)
                .build()
    }
}
