# DreamEcho isolated Runtime

Runtime accepts Core-consumed actor dispatches and returns typed candidates. It
does not import database drivers, receive database credentials, or write business
state. The bundled deterministic provider is a development fixture and demonstrates
transport and admission behavior only.

## API and entry points

`POST /internal/dreamecho/v1/runtime-executions` accepts the complete canonical
`RuntimeExecutionRequest` and validates the response as `RuntimeExecutionResult`.
Each of the one to four serial steps contains `contextPack`,
`currentWorkingIntent`, `executionSourceManifest`, `capabilityGrants`,
`sentDispatch`, and `expectedWorldRevision`.

`currentWorkingIntent.intent` is a canonical `PlayerIntent`. It travels separately
as `ProviderRequest.working_intent_json`; it is never inserted into committed
world facts, evidence groups, or the ContextPack receipt. Its source content hash
is SHA256 of RFC8785 JCS bytes of that intent. Its turn, read scope, permissions,
audience, and governance must match the admitted actor context.

The execution source manifest is the exact union of committed context sources
and the working source, sorted by `sourceId`. Conflicting revisions, duplicates,
missing contributions, and orphan sources fail admission. Its manifest hash is
SHA256 JCS of exactly `{sources, governanceRevision}`. The dispatch manifest and
every capability's `sourceVersion` bind this combined manifest. Proposal roots
and generated dialogue preserve the combined contribution closure; the committed
ContextPack receipt remains unchanged.

`request_hash(context, dispatch, working_intent, execution_manifest)` binds
`contextPack`, `currentWorkingIntent`, `executionSourceManifest`, and the dispatch
with only `requestHash`, `status`, `authorizedAt`, `expiresAt`, and `sendBoundary`
omitted. The context-only Python API remains available for existing boundary unit
tests; the HTTP contract requires the working-input wrapper.

Python embedding uses `execution.http_server.create_server(config=..., provider=...,
validator=..., now=...)`. The clock argument is optional and defaults to UTC.
`ActorStep`, `RuntimeExecutor`, and `ExecutionResult` remain under `execution`.

## Authentication and failure behavior

Production requires an actual TLS handshake with a client certificate verified
against the configured client CA, plus a constant-time checked configured service
bearer. A forwarded certificate header does not establish a peer identity.
`X-DreamEcho-Capability` must equal the first body grant's proof; every body grant
is independently verified before any provider call.

`policy.authorization.HMACAuthorizationVerifier` takes a secret of at least 32
bytes, or reads `DREAMECHO_RUNTIME_HMAC_SECRET` through `from_environment`.
Capability `proof` is unpadded base64url of HMAC-SHA256 over JCS of the grant
without `proof`. Dispatch `sendBoundary.consumptionProofHash` is `sha256:` plus
lowercase HMAC hex over JCS of the entire dispatch with only that nested proof
field removed. Neither arbitrary JSON fields nor signature presence establish
authorization. No input, provider exception, bearer, key, or request body is logged.

`proposed` returns the complete candidate batch. `rejected`, `provider_failed`,
and `provider_unknown` always contain zero candidates. A later actor failure
discards earlier candidates. A provider timeout has unknown outcome; its late
result cannot become a proposal, and that run is blocked in its local guard.
Canonical protocol errors use redacted `ProblemDetails`; an active same-run
request gets HTTP 409 immediately. Responses include a valid
`X-DreamEcho-Request-Id`, echo a valid supplied `traceparent`, and disable caching.
This POST has no automatic retry or idempotency replay contract.

## Configuration and bounds

The module command is `python -m dreamecho_agent_runtime`. It refuses startup by
default. The CLI enables only `development-loopback` with the bundled fixture;
an actual production provider must be explicitly wired through `create_server`.

| Environment variable | Meaning / default |
| --- | --- |
| `DREAMECHO_RUNTIME_MODE` | `production`; explicit fixture CLI mode is `development-loopback` |
| `DREAMECHO_RUNTIME_HOST` | `127.0.0.1`; development accepts only literal `127.0.0.1` or `::1` |
| `DREAMECHO_RUNTIME_PORT` | `9090` |
| `DREAMECHO_RUNTIME_SERVICE_BEARER` | Required configured service secret, at least 32 UTF-8 bytes |
| `DREAMECHO_RUNTIME_HMAC_SECRET` | Required raw UTF-8 HMAC secret, at least 32 bytes; same key as Core |
| `DREAMECHO_RUNTIME_TLS_CERT` | Production server certificate file |
| `DREAMECHO_RUNTIME_TLS_KEY` | Production server key file |
| `DREAMECHO_RUNTIME_CLIENT_CA` | Production trusted client CA file |
| `DREAMECHO_RUNTIME_REQUEST_TIMEOUT_SECONDS` | Total request line/header/body deadline: 5 seconds, maximum 30 |
| `DREAMECHO_RUNTIME_PROVIDER_TIMEOUT_SECONDS` | Provider call deadline: 30 seconds, maximum 120 |

`RuntimeHTTPConfig` additionally bounds request bodies to at most 1 MiB, active
requests/provider workers to 16 (maximum 64), cached runs to 128 (maximum 1024),
inactive cache lifetime to 900 seconds (maximum 3600), and provider attempts per
cached run to 256 (maximum 1024). Chunked bodies, duplicate JSON keys, non-finite
numbers, duplicate length headers, and invalid canonical payloads are rejected.
The request deadline cannot be extended by sending bytes slowly.

Each cached run reuses one replay guard. Separate runs can execute concurrently.
A full cache refuses new runs instead of evicting an existing guard. Inactive
guards expire, and no local state survives a restart or moves across replicas.
**Core must enforce durable dispatch admission and unknown-outcome recovery
across cache expiration, restarts, replicas, and lost HTTP responses.** Do not
resubmit a consumed dispatch after any uncertain result. The cache is not durable
evidence and does not provide distributed exactly-once execution.

A timed-out adapter thread is bounded by the worker limit but cannot be forcibly
cancelled by Python. A real provider adapter must also implement its own network
timeouts and provider idempotency policy. No purchased model is configured here.

## Verification evidence

Tests were written before the wrapper/transport implementation. Initial working
input tests failed for the absent wrapper API; 13 initial transport tests failed
for the absent real HTTP/HMAC boundary. The slow-drip regression first reproduced
an extended request of about 0.58 seconds against a 0.12-second deadline, then
passed with one monotonic request deadline.

From the repository root, use the pinned Python environment with
`PYTHONPATH=services/dreamecho-agent-runtime/src` and run
`python -W error::ResourceWarning -m unittest discover -s services/dreamecho-agent-runtime/tests -v`.
The implementation run passed 60 tests, including actual loopback HTTP, real
synthetic mTLS handshakes, independent HMAC signatures, private-scope rejection,
source closure tampering, partial/unknown batch discard, timeouts, replay guards,
and cross-run concurrency. The certificate and private key under test fixtures
are public synthetic test material and must never be deployed.
