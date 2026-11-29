# DreamEcho Android slice implementation plan

The user authorized autonomous implementation and technical decisions. This incremental plan leaves frozen architecture documents intact.

Native Kotlin views consume the same versioned Core JSON as Web. A separate JVM protocol module owns session disposal, one original write, read-only recovery, quote acceptance and versioned presentation admission. Domain code owns no HTTP, Android, storage or database. The Android adapter owns network cancellation and visible resources.

- [ ] Observe failing tests for session replacement, late network response, unknown write recovery, identity mismatch, quote mutation and presentation revocation.
- [ ] Implement the smallest pure protocol state machine and typed DTOs; run actual JVM tests.
- [ ] Exercise the real HTTP adapter against a local HTTP server; label it transport evidence, not database acceptance.
- [ ] Add Android native views and a bounded executor adapter; no WebView, saved tokens, automatic write retries or future-device clients.
- [ ] Pin and verify build dependencies; build APK only with an available, authorized Android SDK.
- [ ] Independently review native boundaries and record build/runtime limits.

Decisions: JDK21, Gradle9.3.1, Kotlin2.4.10, AGP9.1.1, Android API36/minAPI26. Versions are pinned from official Gradle/Kotlin/Android compatibility documentation. Android is opt-in at Gradle configuration time so JVM verification remains usable without an SDK. SDK license acceptance has not been performed.

Native read capability must advertise the JCS identity of `contracts/examples/accepted/Static2DSemanticsPolicy.json`; a preview hash is never a business proof. Kotlin source is not yet parsed by the repository's architecture checker, so its result cannot certify native layering.
