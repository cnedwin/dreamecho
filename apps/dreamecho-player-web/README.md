# DreamEcho Web player

Actual React/Vite Web adapter for the D1 story slice. The original public synthetic fixture uses local deterministic `PresentationController` playback; its admission is explicitly a preview fixture, never server authorization. The layered observatory and two character illustrations are original CSS/SVG assets with no imported legacy code or media.

From the repository root:

```powershell
pnpm --filter @dreamecho/player-web dev
pnpm --filter @dreamecho/player-web build
node --test apps/dreamecho-player-web/test/player.test.mjs
node node_modules/typescript/bin/tsc --noEmit
```

Direct equivalents are `node node_modules/vite/bin/vite.js apps/dreamecho-player-web` and `node node_modules/vite/bin/vite.js build apps/dreamecho-player-web`. Development binds `127.0.0.1:5173`; `/api` proxies to the local Core on `127.0.0.1:8080`. There is no arbitrary server URL input.

## Development connection

Without a trusted bootstrap, the app is a public presentation workbench and clearly labels itself **PUBLIC PREVIEW**. No account, tenant, world commit, balance, payment or relationship outcome is simulated.

A local trusted development host installs an in-memory object before the app loads as `window.__DREAMECHO_DEVELOPMENT__`, or calls `window.dreamEchoPlayer.connect(bootstrap)` after load. The typed bootstrap is `{ principalId, sessionEpoch, accessToken, contentHash }`. Credentials are never accepted from a URL or saved to local/session storage. Do not paste tokens into shared logs or screenshots.

The UI's Session menu requests a world using only `publishedContentVersion`, `locale`, and `clientCapabilities`. Core derives authorization and scope. User actions request a Core quote, then require explicit confirmation. Original turn requests use `OperationQueue`; unknown outcomes permit read-only inspection rather than another write. `RunEventReducer` and `SessionRunStream` own sequence/snapshot handling. Audio, automatic playback, private dialogue, references and in-flight work are disposed or cleared when the session changes.

The turn fingerprint is SHA256 of RFC8785 canonical JSON `{ fingerprintVersion: '1', operationType: 'turn.create', targetId: branchId, body: exactValidatedCreateTurnRequest }`. The shared canonicalizer rejects unsupported JSON, nonfinite numbers and invalid Unicode; it never trims or changes a request before fingerprinting. The trusted bridge may install a verified equivalent with `setFingerprintAdapter`.

An authorized host delivery adapter can call `installPresentation(plan, admission)`. It is accepted only for the current committed run, exact plan/run/turn/world/content binding, an available body and no required fresh snapshot. The common presentation controller checks capability compatibility. Revoked/erased/snapshot-required bodies clear local playback while retaining canonical settlement metadata.

The private development document can advertise one fixed, credential-free Studio navigation marker. **Open DreamEcho Studio** follows the same-origin `/_dreamecho/development/open-studio` route; the Host uses its configured Studio address, without guessing a port. The target is a scriptless, bootstrap-free landing page. A separate **Open author workspace** click enters that origin's independent AUTHOR session. No token or principal travels in the link. With no Studio configuration, no marker or only the raw public-preview document, there is no active Studio link. The private document's origin restrictions remain in force.

## Explicit account preferences

The story menu opens **Account preferences** for the current PLAYER session. It reads a real `user_preference` account view, Core's explicit `not_initialized` state, or its persisted `cleared` state after forgetting a name. A cleared profile keeps its identity and positive event revision; it does not reset to an uninitialized account. An unavailable service does not create a sample fact, profile ID or clock. Other profile views are not implemented by this panel.

- The first name uses `explicit-preference-settings`; correcting an existing name uses `profile-corrections` with the exact fact and profile revision. Input is preserved exactly: 1–80 Unicode scalar values, at most 320 UTF-8 bytes, no unpaired surrogates, C0/DEL or all-White_Space strings. There is no trimming or normalization.
- **Forget this name** sends `explicit-preference-erasures` for the observed active fact and revision, with no name/source body in its request. Its metadata receipt retires that exact old source and derived prefill while preserving independently edited input. The cleared view has an empty fact list/source manifest and real effect-based clocks. A later setting creates a new source, even when the text is identical; replaying an older forget receipt cannot remove it. This operation requires a proven, ready account with an active setting, rather than bypassing blocked governance.
- A write freezes its original operation type, key, fingerprint and complete request. Later typing remains local. Version conflicts preserve input and require an explicit current read before another save; counter exhaustion does not rekey or reset the profile.
- Unknown outcomes permit only the original metadata-receipt query to establish commitment. Reading the same current name or a cleared view is not proof of the original write. Setting, correction and forgetting use their dedicated command recovery contract, never turn `OperationQueue` or a fabricated `RunResult`. A `not_located` result does not unlock a new mutation.
- A committed receipt contains no name value. The current view is read separately and must not precede that known revision. At the same revision its exact fact/source/time and locally known submitted value must match. A later current revision remains independent of the older original receipt.
- **View this setting’s source** displays only the exact, currently authorized source for the user's explicit name. Source content hashes cover the raw UTF-8 name; business fingerprints cover the canonical request envelope. Retiring one fact and complete SourceRef never retires a new explicit source merely because its text/hash is identical.
- An exact-current unavailable proof, or the original receipt's precise supersession, also retires that immutable source ID/revision. A later governance certificate cannot revive it. Arbitrary wrong-reference results cannot create that permanent retirement, and read failures create no tombstone.
- Account identity and same-revision source metadata remain in a bodyless witness after a body is hidden. A newer clock cannot change the established tenant/profile identity. Long-lived command frames keep only the original query, predecessor metadata, expected revision and submitted value hash; temporary request bodies are released after dispatch rather than retained for recovery.
- That witness also keeps source, governance and forget-event counters. Later snapshots cannot move those counters backwards, invent forget events without retirements or reach a newer cleared state without another forget. Valid jumps across several remote setting/correction/forget commands remain readable; copied receipts do not invent a missing predecessor snapshot.
- Denied/unavailable reads hide matching server-origin bodies and prefilled text while preserving independently edited local text. A failed copied-source query leaves an unrelated current source intact. Fresh authorized reads may restore a source hidden by an ordinary read failure.
- Typed revision/inactive-fact conflicts and uncertain write outcomes hide only the old body still bound to that write frame. A late response cannot hide an independently refreshed successor. A member's forbidden write hides server-origin private display while preserving the session and local draft. These errors do not create an erasure tombstone or settle an unknown original command.
- Current reads, source reads and original-command reads share one controller flight. They exclude another read or new command while active; typing remains local. A write already sent may finish without clearing a separately active read. Admission, responses and errors are bound to the same original frame and session.
- The current name appears in the account interface. It does not rename a character, change story dialogue, alter a persona, enter actor/director context or authorize disclosure, model use or spending. No automatic profile inference is enabled.

Credentials, local input, source bodies and original references are disposed when the session changes, including credential replacement for the same principal/epoch. A current 401 clears account resources; a valid wrong-role 403 preserves local editing. Copied original references carry only operation type/key/fingerprint and can be inspected after reconnecting.

These client component checks and build results remain distinct from real PostgreSQL/HTTP, browser, Native/device and full profile acceptance. Complete memory browsing, general profile controls, automated learning, blocked-source administrative deletion and account-wide DAG/media/device/backup erasure are outside this panel.

## Scope and integration gaps

- Playback controls, story log and local committed checkpoint restoration do not create turns or charges. A local bookmark is neither a server save nor a cross-device save.
- Core world creation, quote, turn, run, original-operation recovery, SSE and authorized `presentation-read-queries` use canonical public routes. A committed receipt is never interpreted as an available body; the read query must return a compatible authorized plan.
- The slice uses static 2D and text-only fallbacks. Authorized asset retrieval, voice/music playback, Live2D, native app builds, notification/lifecycle integration and complete production acceptance remain separate work.
- A failed world-create request is not automatically replayed. Its uncertain outcome requires the host to inspect and supply an authorized existing world reference once that workflow is available.
- Production builds and unit tests are verified independently from browser and real Core/PostgreSQL integration. A passing build does not imply a live backend, payment, provider-model or native acceptance.
