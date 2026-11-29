# @dreamecho/presentation

Deterministic presentation playback shared by Web and native adapters. All wire types are imported from the canonical generated SDK; this package performs no rendering, purchasing or autonomous turn generation.

## Public API

`new PresentationController(plan, clientCapabilities, compatibilityAdmission, options?)` checks schema/protocol versions, required cue kinds, selected renderer, decision semantics, admission expiry and approved fallback identity. Options include an injected `now`, the shared `session`, and a `currentWorldRevision` getter. Bind the session in actual apps so an account switch disposes playback and pending decisions.

- `advance(deltaMs)` and `autoplay(deltaMs)` consume due cues once in sequence. `snapshot` exposes scene/background, approved dialogue, finite expressions/gestures, audio references, transitions, camera and checkpoint state for a renderer adapter.
- `skip()` advances local presentation to the next unresolved decision and suppresses skipped audio. `replay()` resets local playback while retaining original decision attempts. `restoreCheckpoint(id)` rebuilds local state from the committed checkpoint and does not replay audio. These methods have no Core/network port and cannot create turns or charges.
- `submitDecision(decisionPointId, optionId, { identity, request }, corePort)` is the only explicit mutation boundary. The request is canonical `CreateTurnRequest`; it must select an available, unexpired option with the exact expected world revision and original idempotency key. The identity accepts `LocalPendingIdentity` before acknowledgment or canonical `OperationIdentity` when already identified by Core. The port receives the submission and AbortSignal and must submit through Core, preferably through `OperationQueue`. Repeated or concurrent submissions share the original outcome. An uncertain result keeps the original attempt bound and requires read-only Core recovery; a different key cannot replace it.
- `registerAudioHandle(stop)` registers a platform audio resource. `dispose()` aborts pending work, stops every registered handle and clears controller payloads. A late response cannot reopen it.

Static and lightweight renderers use the same approved scene/dialogue/expression semantics as other renderers. Reduced-motion and admitted fallbacks select static camera/cut transitions or text-only audio behavior. The controller exposes immutable asset references from the approved manifest; there are no model scripts, arbitrary resource URLs or renderer parameter maps.

Core must authenticate and bind the compatibility admission to its actual capabilities/requirements hashes, content version and current governance before delivering the plan. The controller checks the supported semantic fields but does not independently issue, sign or cryptographically verify an admission. Asset bytes, real audio, Live2D and platform rendering are adapter work, not validated by these pure-library tests.

## Verification

From repository root: `node --test packages/dreamecho-presentation/test/presentation.test.mjs`. Repository strict type checking: `node node_modules/typescript/bin/tsc --noEmit`.

Tests cover timed playback, static fallback, capability rejection, manifest identity, checkpoint/replay behavior, expired/stale decisions, idempotent choice races and account-switch cancellation before and after dispatch.
