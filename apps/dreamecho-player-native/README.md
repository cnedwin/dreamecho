# DreamEcho native player

Android is the first native adapter. Kotlin application code owns account-bound operations and display-only presentation; Android Views provide the scene, dialogue, quote confirmation and original-operation inspection. No WebView or direct business database is used.

`android/protocol` contains domain values, session resource disposal, exactly one original turn write, read-only recovery, immutable quote acceptance, governed presentation leases and the HTTP adapter. Routes are generated from the canonical public OpenAPI. RFC8785 fingerprints use the Java reference implementation listed by the RFC. Contract fixtures are emitted by the actual native encoders and checked against the repository's JSON Schema and Python JCS implementation.

HTTP uses pinned OkHttp 5.5.1 / Okio 3.18.2 with a 30-second monotonic whole-request ceiling, bounded response bodies and a shared four-call budget. Each original request permits one HTTP wire attempt; redirects, authentication follow-ups and connection-failure retries are disabled. Session disposal wakes callers immediately and schedules socket cancellation on a bounded worker. Timeouts retain UNKNOWN operations and their existing read-only recovery identity. Platform DNS cannot be forcibly terminated: an unfinished resolver retains its budget slot, preventing unlimited replacement work across accounts. No thread interrupt is treated as reliable network cancellation.

Publisher coordinates and JVM artifact SHA256/SHA512 are recorded in `toolchain.native.json`, dependency locks and Gradle verification metadata. The publisher website, repository, Maven POM SCM and published module digests were cross-checked. JVM tests include real slow headers, progressing bodies, stalled TLS handshakes, account replacement, shared capacity and HTTP follow-up attempts. Android initialization and Android platform artifact packaging remain part of the unverified APK/device work.

Run component verification with installed Java/Gradle and the repository Python environment:

```powershell
python apps/dreamecho-player-native/tools/verify_native.py --java-home <JDK-directory> --gradle <Gradle-executable> --gradle-cache <cache-directory>
```

The command first runs the real Kotlin PSI architecture gate, then runs JVM tests, compiles Android View sources against the published AOSP Android 14 API, validates native wire cases, and records immutable evidence under `work/d1-native-verification/`. It performs no business mutations. `android/gradle/verification-metadata.xml`, dependency locks and the Gradle wrapper checksum pin the resolved build inputs. An explicit `--kotlin-cache` may select the separately prepared parser cache; otherwise `--gradle-cache` is used.

The explicit `:protocol:nativeSmoke` diagnostic uses a trusted local development Core fixture for two confirmed turns. Its bootstrap is passed only in process memory through `DREAMECHO_NATIVE_SMOKE_BOOTSTRAP_JSON`; it is never written to a file or included in output. The diagnostic is a separate source set and is not packaged in the application.

The Android APK target is opt-in: `gradlew -PdreamechoAndroid=true :app:assembleDebug`. It requires an installed, authorized Android SDK. SDK license acceptance has not been performed. AOSP API compilation is not an APK build, emulator test, device test or rendered UI acceptance. iOS is not implemented.

Current reader capabilities are public scenes, plain dialogue, static expression/gesture fallback and text input. Audio, downloadable assets, private-character playback, interactive decision cues, background processing and a persistent pending-operation journal are not implemented. Tokens and private bodies remain in memory; foreground exit clears them. After process death, recovery of pending metadata still needs the future encrypted journal. A production sign-in adapter is not configured; manual connection is available only in debuggable builds.

The repository dependency checker parses production Kotlin with the locked compiler PSI and enforces scoped dependency resolution, native layer direction and prohibited capabilities. Missing tools and unknown qualified roots fail closed. Installation and explicit CI environment configuration are described in `scripts/kotlin/README.md`. PSI is a conservative syntax gate, not complete FIR type inference, runtime authorization or an Android device test. The native component gate does not count as passing any complete A/P/U/L acceptance group.

Pinned toolchain rationale: [Android Gradle plugin 9.1.1](https://developer.android.com/build/releases/agp-9-1-0-release-notes), [Kotlin compatibility](https://kotlinlang.org/docs/gradle-configure-project.html), [Gradle checksums](https://gradle.org/release-checksums/), [RFC8785 Java implementation](https://github.com/erdtman/java-json-canonicalization), [Robolectric AOSP API builds](https://github.com/robolectric/robolectric).
