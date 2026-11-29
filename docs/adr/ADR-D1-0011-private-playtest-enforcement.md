# ADR-D1-0011: Private playtest enforcement and retirement

Status: implemented as an opt-in local development slice; full product acceptance is not certified. The frozen architecture baseline is unchanged.

## Authority and transaction boundaries

An exact saved Content revision produces an immutable, public-only projection. A fixed, independent AUTHOR/PLAYER assignment and both real Identity witnesses bind its grant. Operations verifies the actual attached authority for each principal; witness metadata alone is insufficient. Invalid metadata and absent external continuity remain unavailable with HTTP 503. An explicit, coherent inactive Identity parent is a known closed gate.

Core takes the Content admission barrier before Memory and branch locks for active execution, then rechecks database time at the transaction tail. Prepare/Commit inspect immutable terminal metadata first. Original receipts, provider transport evidence and a controlled negative-proof closure retain their own paths. Grant loss does not prove rollback, reset dispatch or authorize another model purchase.

The HTTP guarded unit of work also reauthorizes the genuine Subject after a successful callback. Its initial locks cannot prevent passive JWT or membership expiry during a later lock wait. The independent worker and cleanup unit of work keep their service authority; an expired HTTP token is never substituted with another user's token.

The Core composition always installs an entry discriminator. With the feature disabled it admits only persisted development fixtures and rejects existing private entries across generic quotation, turn admission, dispatch and body presentation paths. Turning off the seven private endpoints alone is insufficient. Original metadata inspection keeps its independent path; an anchored retirement worker also remains active while the feature is off.

## Original identities and unknown acknowledgement

All world creations share the owner/region/idempotency-key uniqueness domain, including `world.create` and `playtest.world.create`. A changed operation or target conflicts; it cannot create a second world. One private grant adopts at most one root world. The original launch receipt remains at initial revision zero; current progress comes from the entry view.

A real write COMMIT with a lost acknowledgement returns the actual original operation identity for read-only inspection. An unresolved read acknowledgement returns no prepared result, negative lookup or invented write identity. SENT/UNKNOWN dispatch authorization remains consumed. An immutable PREPARED record cannot mint a new commit permit.

## Display and version binding

Preflight and final compilation obtain the content version from the persisted world entry binding. A private entry cannot use a global starter version. Its capability policy retains the four supported cue kinds even when a particular turn emits no expression or gesture.

The entry lease and the presentation compatibility lease are bounded by 15 seconds, the original grant, the current PLAYER token and both participants' known membership and proof deadlines. The complete source manifest remains the original committed evidence. A fresh entry may carry newer governance certificates; joining it to a plan requires the exact scope, scene, roster, content version and actual ingress source identity.

The plan's audience revision refers to the accepted pre-turn world; the entry view refers to the current world. Their scene, scope and roster agree while `plan.audience.audienceRevision + 1 == plan.worldRevision == entry.worldRevision` for the current turn. No client rewrites the original plan or creation receipt to make these values equal.

Source certificates and scope fences share a wire shape but are different clock domains. A source-local revision/epoch of one can coexist with a scope fence of zero after initial ingress. Clients retain all six counters and validate the full manifest hash, but never compare a source certificate with a scope fence. A plan-to-entry comparison uses scope fence against scope fence and the same exact ingress certificate against its current ingress certificate; it cannot manufacture a higher Core waterline to satisfy a client assumption.

## Memory and cleanup

A private entry freezes the saved source locale for quotation, turn admission, capabilities and presentation reads. Interface language is separate and never rewrites an unknown original request or its fingerprint.

The actual PLAYER ingress has its own source, Content origin, initial acquisition, read grants and disclosure grants. Complete public projection bytes enter the existing `PlaytestContextProjection` field. They are mandatory as a whole and include the actual root in every derived manifest; they are not truncated into an evidence component.

Source readability follows both materialized dependencies and active reserved lineage. Revocation closes body access immediately while a separate, non-turn cleanup job removes derived bodies. A genuine service lease identifies one immutable grant/root, deadline and fence; it grants no arbitrary-principal API and no access to erased plaintext. Cleanup leaves original turn, dispatch, commerce and source identity metadata intact. Its durable completion receipt alone reclaims unfinished-grant quota.

Retirement must survive the later lawful closure of a reserved plan. The exact cleared source identities therefore remain permanently suppressed even when a reserved edge no longer appears in the live graph. Independent user input outside that actual descendant closure remains independent.

An orphan cleanup claim may wait behind an admitted launch. Completion rechecks the actual entry after acquiring the grant barrier; a newly committed root produces a typed transaction rollback and keeps quota occupied. One explicit retry under the same still-valid lease derives the real root. If cleanup completes first, later launch is denied. Neither ordering leaves a live ingress hidden behind an orphan completion receipt.

## Budgets and verification scope

The first private slice supports two public actors, one scene, a 64 KiB complete projection, a 600-second grant, a 15-second maximum display lease and 16 accepted turns. Accepted turns continue to count after cancellation. The application checks the turn budget under the branch lock; an independent PostgreSQL invoker trigger enforces it if the application counter is omitted or incorrect.

The executed PostgreSQL/HTTP/Python fixture checks are component evidence. Deterministic local model replies and test credits do not establish paid-provider cost reconciliation, native-client acceptance, backup recovery or all 59 architecture scenarios. Browser, cleanup and final source-stable gate evidence are recorded separately under `outputs/dreamecho-d1/private-playtest-bridge-20261031/`. The executable 59-case matrix keeps every full scenario at NOT_RUN; exact passing component identities only extend its partial evidence.

Test fixtures must connect both migration and actual business pools to the same fresh child database and verify `current_database()`. Mutating a parsed pgx configuration does not update its retained original `ConnString()`. The integration fixtures construct the child DSN explicitly, check the real nonowner pool, and drop only the owned child after verifying its OID.
