# @dreamecho/ui

Shared small React components, original public preview assets, a typed canonical Core fetch port and the D1 RFC8785 turn fingerprint adapter. No UI framework or new runtime dependency is required beyond the root-pinned React packages.

`FetchDreamEchoApi` implements `DreamEchoApi`, accepts a `SessionManager` plus fixed same-origin `NetworkPort`, rejects redirects, uses in-memory Bearer authorization, aborts account-scoped resources and checks the session again before exposing response bodies. Authentication, permission, conflict, unavailable and malformed response states stay distinct. Core remains responsible for complete schema and business validation.

`readDevelopmentBootstrap` accepts only the trusted host’s in-memory credentials and published content hash. No route or component reads tokens from the URL or browser storage.

`canonicalJson` serializes validated closed JSON with RFC8785 ordering and ECMAScript number/string rules. `turnFingerprint` binds the exact body, branch, operation type and fingerprint version. Undefined/nonfinite/invalid-Unicode/nonplain values are rejected rather than silently rewritten.

From the repository root:

```powershell
node --test packages/dreamecho-ui/test/api.test.mjs packages/dreamecho-ui/test/fingerprint.test.mjs
node node_modules/typescript/bin/tsc --noEmit
```

Browser rendering, actual Core and PostgreSQL integration, approved asset/audio retrieval and native adapters require separate verification.
