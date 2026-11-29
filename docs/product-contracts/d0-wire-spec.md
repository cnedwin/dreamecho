# DreamEcho D0 canonical wire specification

Status: executable contract baseline, not implemented product behavior. This is a **new additive D0 specification**. The frozen `outputs/DreamEcho-Architecture-20261030/` files are authoritative design inputs and are not edited by this work. The decisions below resolve their wire-level ambiguities without claiming production, client, Runtime, HA or model acceptance.

## Canonical ownership and inventory

`contracts/json-schema/dreamecho.schema.json` is the only definition owner: JSON Schema Draft 2020-12, identity `urn:dreamecho:schema:root:v1`, PascalCase `$defs`, local `#/$defs/Name` references. Every object is closed. Dynamic state patches, arbitrary JSON maps and executable presentation payloads are absent. The only general metadata structure is a bounded closed `BoundedMetadata` with three named string fields.

The two OpenAPI 3.1.1 documents expose all 21 public operations listed in frozen 04 and nine internal control operations. Their schema components reference the canonical file, never copies. The root generator creates self-contained validation bundles and language types from these sources. The event wrappers use the absolute canonical URN so that a relative file reference is never resolved against an opaque URN identity.

`contracts/examples/index.json` binds each fixture to one canonical schema and an expected valid/invalid result. Its `file` is relative to `contracts/examples/`. All example IDs, hashes, objects and receipts are synthetic; they are not runtime evidence or real approvals.

## NEW D0-01: precise scalar and naming rules

- IDs are opaque `de_<kind>_<26 lower-case Crockford characters>`. The alphabet is `[0-9a-hjkmnp-tv-z]`; a TurnId cannot satisfy RunId. IDs confer no permissions or ordering.
- Hashes are `sha256:` followed by 64 lower-case hex digits. Timestamps are valid RFC 3339 UTC strings ending `Z`; offsets are rejected on the wire. Core stores UTC and clients choose display locale/timezone.
- Sequence/revision/count/fence values are integers from zero through `9007199254740991`. Credit amounts are decimal strings matching `0|[1-9][0-9]{0,17}`, never JSON numbers, negative values, exponent notation or leading zeros. Money, provider cost and player credits keep separate units.
- JSON names are camelCase. Wire status values are lower-case. The explicit business mapping is `open -> OPEN`, `committed -> COMMITTED`, `aborted -> ABORTED` in authoritative storage. Execution and delivery fields do not replace that business outcome. `Run.status=committed` accompanies the committed result; terminal abort reasons use `failed`, `conflicted`, `cancelled`, `expired` or `rejected`.

## NEW D0-02: exact unions and authoritative identities

`Run` is an exact union of `OpenRun`, `CommittedRun` and `AbortedRun`. A committed receipt cannot accompany an aborted business outcome. `PreparedCommit` keeps immutable candidate/source identity, expected world revision, fence, authority generation and the stable commit key. Its state does not grant a new provider call.

`CommitReceipt` and `AbortDecisionReceipt` are different contracts. Both contain minimal identity/accounting metadata, not private conversation text. The abort receipt fixes captured and held units at `"0"`; the commit receipt fixes held units at `"0"`. Arithmetic closure, stable settlement uniqueness, atomic world/ledger/outbox effects and mutually exclusive receipt ownership are database/Core invariants, not claims inferred from JSON validation.

Original inspection and resolution are separate internal operations. An absent receipt returns `still_reconciling`; it does not authorize release, a new commit key, or another provider call. `ResolveCommitOutcomeRequest` binds a decision identity, original fingerprint, control version and persisted probe-cycle/budget identity. The decision records predecessor/successor control effects so a legal later cancellation or commit can supersede an old decision without making it corrupt.

Operation recovery is a closed union addressed by operation ID, original idempotency key, or client message ID, always with original operation type, target and payload hash. A query with no stable original identity is invalid. `not_located` explicitly carries `resultIsNoncommitProof=false`.

## NEW D0-03: event ordering and opaque recovery cursors

Frozen 04 mentions `(run, attempt, sequence)` uniqueness. D0 deliberately strengthens this to **run-wide strictly increasing sequence and unique `(runId, sequence)`**. `attempt` labels generation within the same run and never restarts the sequence. Retrying/replanning preserves turn, run and commit key. Provider calls use their own `providerCallId/callAttempt` identities.

The SSE event names are `generation.progress`, `turn.committed`, `run.failed`, `run.cancelled` and `media.ready`, each with an exact payload. Progress has no unapproved generated dialogue. Domain outbox events have namespaced types such as `dreamecho.world.event_committed.v1`; the SSE transport names are not a second business writer.

SSE `id`/`Last-Event-ID` is an opaque authenticated cursor, distinct from the event's opaque `eventId`. Its server-side binding includes tenant/principal/session epoch, run, last run-wide sequence, audience/permission/deletion revisions and expiry. The cursor is not caller-editable JSON and confers no read permission. Every connection/resumption reauthorizes. Retention gaps, changed governance scopes or expired bindings return the explicit `SnapshotRequired` variant. The client fetches the authorized run snapshot and must not treat a gap as an empty stream.

## NEW D0-04: authority, dispatch and supplier finality

`AuthorityContinuity` has distinct ready-same-authority, ready-preserved-authority and unavailable variants. `recovered_history_unproven` cannot be ready. Ready variants require old-writer isolation and governance readiness. Evidence binds database/incarnation/generation, all potentially committed history, prepared identities, dispatch markers, provider identities, consumed budgets, cost responsibility and governance recovery. Boolean fields and hashes describe required evidence; a caller setting them is not proof, and deployment/HA validation remains required.

`DispatchAuthorization` is an exact union: `authorized` forbids a send boundary; `sent/succeeded/failed/unknown` require one. The persisted boundary is consumed once under current fence/authority. Core identity checks, SQL transitions and permission checks decide who may consume it. Runtime never treats an unknown response as a reusable dispatch authorization. The normal pool is at most four calls and the shared extra pool at most one per logical turn; these D0 ceilings do not reset on retries, child steps, new plans or takeover. A configured limit may be lower or zero.

`ProviderUsageReceipt` separates unknown/reconciling liability, known nonfinal usage and known final usage. Unknown usage carries a cost upper bound rather than an asserted zero usage/cost. Final usage requires finality evidence. Provider/item identity and raw receipt hash support deduplication and disputes. Supplier finality neither authorizes charging the player nor blocks closure of a locally proven aborted turn. Late conflicting bills remain a platform reconciliation responsibility.

## NEW D0-05: five independent information boundaries

`ReadScope`, `KnowledgeAcquisition`, `OutputAudience`, `DisclosureGrant` and `ErasureDependencies` are separate types. A grant to read does not establish actual acquisition. Acquisition does not authorize public expression. A disclosure grant records the principal, purpose, expiry and newly disclosed Observation. An audience declaration does not grant access, and a capability is not part of any context pack.

`CapabilityGrant` is a separate short-lived service authorization bound to run/action, role, audience, source version, budget, fence, authority and expiry. It distinguishes Runtime from the Core egress capability. The internal API requires service identity, mTLS and this capability. Public principal tokens cannot call internal commit/control surfaces. Cost reconciliation capabilities do not grant private-body access or world writes.

`DirectorContextPack` accepts only public-scene scope, public audience/perception/evidence groups and finite presentation preferences. It has no private profile slice, memory collection, free-text private hints or capability field. Its `PublicContextDelta` cannot carry fact IDs or generic private added-source fields.

`ActorContextPack` is an exact union. A public actor receives public perception/evidence and typed presentation preferences only. A private actor receives one character scope/audience, actual acquisition records and scoped memory/profile projections. Public actors cannot receive the private payload and private actors cannot select a public output audience. Core still checks that every nested observer, branch, principal and source grant agrees with the enclosing scope; equality across arbitrary IDs cannot be established by JSON Schema alone.

## NEW D0-06: source closure, evidence completeness and bounded lineage

Each `SourceRef` binds the exact source revision, hash and **dependency-specific** governance certificate. Top-level governance revisions are admission fences. Original-result recovery rechecks its actual contributing closure; unrelated new memory/profile facts or an unrelated scope revision do not invalidate an old receipt or authorize repurchase. Revocation, correction, deletion or audience/purpose loss affecting an actual dependency still blocks its body.

`EvidenceGroup.components` always includes the claim, corrections, negations, conditions, counter-evidence, subject binding and temporal limits, with distinct role-typed statements. Empty arrays state that no such component exists; omitting a category or declaring a partial group is invalid. Core's compiler must include every applicable source component and verify the manifest/hash; a syntactically complete but dishonest empty array is not evidence. If the complete group cannot fit, exclude the whole group or refuse the dependent generation.

`SourceManifest` contains at most 256 source dependencies, matching the D0 SQL lineage node ceiling. `LineageBudget.maxNodes` is bounded at 256. Depth, edge/fanout/read-byte/work ceilings remain explicit operation budgets; SQL enforces the applicable source graph bound. Traversal may not truncate a closure and continue. More expansive DAGs require an explicit versioned change or a complete governed sharding strategy.

Context packs and receipts record the exact source manifest, governance revision, source/profile watermark and authorized delta. Receipts record identities, reasons and hashes, not copied private bodies. Erasure dependencies cover memory/profile/context, deliveries, stream bodies, translations, voice/images, checkpoints, assets, indexes and caches. Erasure intake fixes its cutoff; suppression separately governs future learning.

## NEW D0-07: memory/profile control and presentation authority

`MemoryRecord` has exactly five variants: working, session, episodic, semantic and relationship. There is no sixth master-profile layer. Profiles are an exact union of user preference, story persona and one character's perspective. Their fact variants bind real-user facts to principal scope, story facts to story scope and perspective facts to an observer. Explicit/confirmed/observed/inferred/conflicted/expired/revoked evidence statuses remain distinguishable.

`ProfileSuppression` distinguishes forgetting a conclusion, excluding sources, disabling future learning and closing a purpose. It keeps minimal scope/facet/source/policy/cutoff/epoch metadata. Rebuilds, templates, old jobs and resumed tasks must check current controls; keeping the old conversation does not permit recreating a suppressed inference. Profile controls never grant payment authority or alter deterministic world rules.

`AgentProposal` accepts a bounded list of typed dialogue, proposed world actions, memory/profile candidates or finite presentation intents. It cannot submit arbitrary state patches, wallet writes, tool code or executable plugins. Core validates and commits, and only then emits the approved `PresentationPlan`.

The plan has scene/background/dialogue/expression/gesture/voice/sound/transition/camera/interaction/checkpoint cues, exact asset references, audience, decision points and committed checkpoints. Model scripts, arbitrary URLs and renderer parameter maps have no contract variant. Options return to Core with world revision and idempotency identity. Playback, skipping, replay and device fallback only change presentation progress. `ClientCapabilities` supports the current Web/native scope; it negotiates rendering/input/audio and grants neither authorization nor price changes. D0 creates no future-client contract implementation.

`CompatibilityRequirements` belongs to content, publication and presentation plans: minimum reader protocol, schema version, required cue vocabulary, `core_validated_idempotent_v1` decision semantics and the approved fallback's semantic identity. Admission binds the exact requirements/capability hashes and selects only an approved fallback that preserves committed dialogue, choices and server validation. Core must check compatibility before creating a paid reservation or consuming dispatch authorization. D0 defines only protocol v1; an N/N−1 policy cannot invent a tested v0 reader. Future adjacent-version support requires explicit fixtures and real reader evidence. An `upgrade_required` response is a distinct rejected union variant and cannot carry an admitted renderer.

## NEW D0-07a: bounded egress admission and revocation

`EgressAdmissionRequest` asks Core's EgressGate to recheck the current principal/session, read scope, output audience and actual source dependency closure immediately before release. The internal `POST /internal/dreamecho/v1/egress-admissions` requires `EgressCapabilityGrant` with audience `dreamecho-core-egress` and action `egress.admit`; a Runtime capability cannot issue a permit. Core produces a `DeliveryPermit` with a unique one-use identity, proof, expiry, governance certificate and exact admitted bounds.

Bounds are an exact union of a run-wide event-sequence batch (at most 128 events/64 KiB), a delivery-text slice (at most 16,384 characters/64 KiB), an immutable asset chunk (at most 1 MiB), or a checkpoint response (at most 64 KiB). A permit lasts at most 15 seconds and admits only its specified object/batch/chunk; it is not a reusable asset URL, subscription or wildcard body grant. Core's gate atomically consumes the permit once and rechecks expiry/governance at the send boundary. Bounds ordering, scope equality, signatures, non-reuse and the exact issued/expiry duration require Core/storage verification beyond schema validation.

Revocation/deletion blocks all new permits and subsequent chunks, including historical replays. An already admitted/transmitted chunk is bounded but cannot be remotely recalled after the recipient receives it. A permit issued before revocation must be rechecked and rejected if it has not crossed its final send boundary. This is an explicit bounded egress design, not a claim that D0 has implemented a live streaming revocation barrier or instantly erased downloaded bytes.

## NEW D0-08: API preconditions, authoring and reproducibility

Every mutation requires `Idempotency-Key`, scoped by authenticated owner and operation type; changing the normalized business fingerprint yields 409. Read-only recovery POSTs are explicitly marked and perform no generation, reservation or release. Tenant/principal/region come from trusted access context, not player input. Quoted/spending/free-rule price acceptance is a tagged union; the server-free rule identifier is rechecked by Core and is never a caller assertion that an operation costs zero.

`ProfileControlRequest.scope` is a `ProfileControlTarget` selector: current principal (kind only), story (instance/branch), or character (instance/branch/observer). It cannot contain tenant/principal identity, permissions, governance revisions or grants. `purpose` selects the requested controlled use and never grants that use. Internal `ReadScope` is Core-built authority context and is unreachable from every public request schema. Object selectors always undergo independent current access checks.

Problem Details uses the finite `DREAMECHO_*` error code set and exact typed details. Responses carry `X-DreamEcho-Request-Id` and support standard `traceparent`. Missing required mutation preconditions are 428; stale world revisions are 409 and stale `If-Match` is 412. Publication requires `If-Match` plus the reviewed exact draft, source/asset, route and test identities. Errors do not disclose another principal's resource existence. Retryability always preserves original principal, operation and key; account switches change session epoch.

Authoring candidates retain their accepted operation, baseline revision/hash and typed per-field diff. Adoption, save and publication remain separate commands. Playtest reports bind exact content, source, assets, policy/route, capability and execution mode, and retain pass/fail/not_run/not_applicable per assertion. A mock test or a schema-valid report does not establish model or player acceptance. Skill definitions declare bounded schemas/actions/depth/deadline/budget ownership and cannot install executable code.

`ContractBuildManifest` binds canonical inputs, generated outputs, tooling pins, frozen design byte hashes and a complete ordered migration plan. File entries use repository-relative paths, exact byte counts and prefixed SHA-256 values. The root generator fixes `generatedAt` from `DREAMECHO_BUILD_TIMESTAMP` (an explicit UTC timestamp; default `2026-10-31T00:00:00Z`) and derives `buildId` without self-hashing. It does not read `SOURCE_DATE_EPOCH`. Input/output/frozen inventories are sorted; migration order is preserved. The build plan uses logical `dreamecho-disposable-d0`; it is not permission to migrate a production target. Actual target identity and state require separate execution-time verification.

The required `compatibility` field is a closed `ContractCompatibility`: `publicApiVersion="1"`, `internalApiVersion="1"`, `presentationSchemaVersions=["1"]`, `clientProtocolVersions=["1"]`, `jsonSchemaDialect="2020-12"` and positive `databaseMigrationCount`. The generator derives that count from the complete canonical migration inventory. These are supported contract versions, not evidence that any client has been implemented or accepted.

## Validation and limits

The contract tests first failed because the canonical schema did not exist. They then validate the dialect, local refs, closed objects, 21+9 operation inventory, security/idempotency declarations, event wrappers, scalar boundaries, accepted fixtures, rejected mutations and undeclared-field rejection. Run them with `work/d0-venv/Scripts/python.exe -m unittest discover -s tests/contracts -v`. The root contract checker additionally validates generated OpenAPI bundles and manifests, and the root selfcheck tests reproducibility.

JSON Schema verifies shape and bounded vocabulary, not authorization authenticity, matching nested identities, arithmetic equality, increasing sequence across records, evidence honesty, DAG acyclicity, atomic commits, real erasure, signature validation, old-writer fencing or actual client rendering. Those are separately owned Core/database/runtime/client/deployment obligations and remain subject to their own evidence. No schema test is an end-to-end product pass.
