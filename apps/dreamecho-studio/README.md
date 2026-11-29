# DreamEcho Studio

Studio saves private content through an independent AUTHOR development session. Each new package retains its immutable creation snapshot at revision 1. A separate working draft supports explicit version updates with a strong-tag precondition, exact historical reads and original-update inspection. Current bounded flows also include author generation, private playtest and review/publication where Core configuration permits them; OPERATOR review and PLAYER interaction keep their own identities and permissions.

See the [2026-11-07 project review](../../docs/product-requirements/2026-11-07-project-review.md) for current scope and dated evidence. AUTHOR publication is not the complete PLAYER-facing UGC product, and these flows do not grant direct player-wallet, memory or run-administration authority.

## Run and verify

```powershell
pnpm --filter @dreamecho/studio dev
pnpm --filter @dreamecho/studio build
node --test apps/dreamecho-studio/test/authoring.test.mjs
pnpm typecheck
```

The Vite page on `127.0.0.1:5174` is an unconnected local rehearsal. It does not proxy or borrow a PLAYER session. The owned development launcher can serve the production build from a separate trusted Studio host, normally `127.0.0.1:8081`, using its explicit `--with-studio` option. The Player host remains separate.

The connected Studio preview link uses a fixed same-origin host route. The host resolves the actual paired Player address, including custom nonadjacent ports. It opens the public Player fixture without a PLAYER bootstrap; it does not run the private draft or carry either session token into the other page.

## Working draft versions

- **Load current draft** and **Read historical revision** inspect an exact package/revision. They stage an authorized result without replacing text. **Use loaded revision as baseline** explicitly chooses its definition and strong tag. Reading a head or history is never proof of an unknown update.
- **Save this package as a new version** freezes the package, original strong tag, key, complete request and fingerprint. Later typing stays in the editor when the ACK arrives. The separate **Save as a new package snapshot** action keeps the original immutable-create behavior.
- A stale-tag 412 preserves local text and the original baseline. There is no automatic merge, replacement, tag refresh or key change. The user must explicitly adopt a loaded revision before another update. The finite revision-limit rejection is a readable terminal refusal; it never starts a replacement update.
- An unknown update can be resolved only by its own read-only recovery. Head and history reads remain available for inspection; they cannot establish the original outcome. Both update and new-package writes stay blocked while either kind of original is unknown. Copied update references use the original package/key/fingerprint; no generic turn recovery is involved.
- All creation-receipt, update-receipt, head and history reads share one controller read flight. While it is active, another read, explicit baseline/definition replacement and either new write are rejected. Typing remains local. A write already sent may complete during an erasure read, without clearing that read's guard or discarding its erasure facts.
- A write owns its admission before asynchronous fingerprinting and rechecks the session, selected target and frozen original before dispatch. A later reference import cannot create a competing unknown operation during that interval. Replies and transport errors from an older write cannot change a newer original or a separately adopted target; a valid old erased proof still retires its matching bodies.
- Update receipts bind the exact predecessor, result revision, original tag and full-request fingerprint. History cannot substitute latest, and the head cannot substitute the original receipt. Required response ETags are checked against the body.
- Erasure retires matching cached bodies and local sources without inventing an original update result from another same-hash package. Only the original matching update receipt closes its unknown state. A late available ACK cannot restore a retired body or reopen a known erased receipt.

These are private authoring components, not isolated playtest or publication acceptance. Local cue rehearsal remains outside both creation and version-update requests.

## Snapshot behavior

- **Save as a new package snapshot** freezes the complete original `{definition, locale}`, one idempotency key and one RFC 8785 request fingerprint before the first network write. Later local typing remains unsaved after the ACK; a successful save allows an explicit new snapshot for changed content.
- Unknown outcomes permit **Inspect original save** only. The read-only original-request route never replays the POST. A not-located answer does not establish noncommit or unlock another write.
- **Load original revision** uses `GET /content-packages/{packageId}`. An in-flight load cannot replace newer local edits; **Use loaded original definition** applies that loaded body explicitly when needed.
- Available snapshots and committed-erased proofs have separate states. Original-key HTTP 410 is decoded as an immutable committed-erased receipt; it is never called failed. Erasure retires observed cached bodies and blocks a late available ACK/read for that content hash. New-key suppression 422 has no former receipt and cannot resend unchanged content under another key.
- Snapshot receipts, metadata, locale, original request fingerprint, definition hash and ETag are checked before adoption. Cue rehearsal is a separate local state: **local cue edits are not included in a content definition snapshot**, and remain UNSAVED after create, GET or recovery.
- A valid wrong-role session receives 403 and preserves its editor. Expired/revoked/stale identity receives 401 and clears credentials, draft bodies, original request references and account inputs before another session renders. Late responses cannot populate the replacement account.

The private-draft first slice accepts reference-free text: empty source and asset manifests with their real empty-payload seals, no initial knowledge references, avatar/background references or runtime decision points. Storage does not grant publication, source adoption, rendering or playable-world authority. The original public local cue preview remains clearly separate.

## Trusted development connection

Only the Studio host injects `window.__DREAMECHO_STUDIO_DEVELOPMENT__ = { kind: 'authoring', principalId, sessionEpoch, accessToken }` into memory. The page consumes and deletes it once. `window.dreamEchoStudio.connect(bootstrap)` uses the same strict shape; a Player bootstrap is rejected. The frontend kind prevents accidental wiring; signed credentials and current Core membership decide authorization.

No URL token, localStorage, shared Player SessionManager or simulated login is used. The host uses literal loopback, exact Host/Origin checks, no-store and nonce CSP. A copied original reference contains only the key and fingerprint and can be pasted for a read after reconnecting; private bodies and tokens are not exported by this workflow.

Component tests and a production build are distinct from real PostgreSQL/HTTP, browser, device, provider and full product acceptance. Observed client tombstones prevent local re-admission after an erased proof; they do not certify external exports or backups.
