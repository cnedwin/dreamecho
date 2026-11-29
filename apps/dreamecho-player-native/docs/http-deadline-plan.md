# Native HTTP whole-request deadline

The two real HTTP regressions first failed against the previous transport: a
server withholding response headers and a server sending body bytes every 10ms
both outlived the configured 250ms deadline. Evidence is retained under
`work/d1-native-http-deadline/red/`.

Use OkHttp 5.5.1 and Okio 3.18.2 with exact dependency locks and verification
hashes. The publisher's current website explicitly links the current repository
and declares the coordinates; the Maven POM independently identifies that
website and SCM repository. Published module SHA256/SHA512 match the fetched
JVM artifact. Okio's patch upgrade fixes its 3.18.1 base64 compatibility issue.

The business API remains synchronous, on its existing worker. Internally use
asynchronous calls with one monotonic caller deadline covering dispatch, DNS,
connect, TLS, headers and the complete bounded response body. Also configure
OkHttp's call/connect/read/write budgets. No interrupt is treated as reliable
network cancellation.

One shared hard budget bounds active work across sessions. A cancelled platform
resolver can retain a budget slot until it actually exits; fresh sessions cannot
create unbounded replacement workers. UI disposal invalidates outcomes and wakes
waiters immediately. A bounded cleanup executor invokes mature Call.cancel;
disposal does not wait for platform cleanup.

Disable connection-failure retries, redirects and both authentication follow-ups.
POST bodies are one-shot; a per-call network interceptor rejects a second wire
attempt, including HTTP status follow-ups. A timeout still leaves an original
write UNKNOWN and permits only its existing read-only recovery path.

Validation uses real local HTTP/TLS-handshake peers, existing protocol/session
regressions, native JVM/UI-source compilation, wire cases and the PSI gate. It
does not claim APK, Android initialization, emulator or device acceptance.

Primary references:
- https://square.github.io/ (official OkHttp project entry)
- https://lysine.dev/okhttp/ (version, coordinates, platform requirements and repository link)
- https://lysine.dev/okhttp/changelogs/changelog/
- https://lysine.dev/okio/changelog/
- https://repo.maven.apache.org/maven2/com/squareup/okhttp3/okhttp-jvm/5.5.1/okhttp-jvm-5.5.1.pom
