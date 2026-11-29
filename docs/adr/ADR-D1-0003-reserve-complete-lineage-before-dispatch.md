# ADR-D1-0003: Reserve complete lineage before the first model dispatch

Status: accepted and implemented. Real PostgreSQL Core regression `20261030T202305_9eac877c` passed 184 tests and 343 subtests with no skips; independent graph and boundary review is recorded separately. These are component checks, not full product acceptance.

## Problem

The immutable D0 dependency guard bounds a branch graph at 256 participating nodes, 1024 edges, 32 outgoing edges per parent and 32 edges per path. Previously the engine discovered these limits while writing candidate or delivery dependencies, after external calls. With 254 existing graph nodes and a new working input, candidate materialization fits but delivery would introduce node 257. A real PostgreSQL regression reproduced two Runtime calls before this rejection.

## Decision

Compile every actor's authorized pre-turn projection before any model call. Freeze each context receipt, the exact complete source union, governance revision and deterministic candidate/delivery source identities. Actors remain separate: no actor receives another actor's private projection or this turn's uncommitted proposal.

An internal Memory lineage plan binds tenant/principal/region/instance/branch, original turn/run/commit key, fence, authority generation, plan revision, context binding hash and complete SourceRef metadata. It contains no private body. The reserved topology is exactly:

- Every original source to candidate.
- Every original source to delivery.
- Candidate to delivery.

Reserve that topology under the branch mutex in the same short transaction that consumes the first DispatchAuthorization. Validate the set union of real dependencies and all ACTIVE planned edges, including the new plan, against all four existing limits and cycle prohibition. No network call occurs under these locks. An unknown COMMIT produces no send permit and preserves the original identity for inspection.

Every dependency insertion, including direct SQL and asynchronous memory work, uses the same database guard over the complete virtual graph. Real and reserved copies of an edge count once. A competing writer cannot consume capacity promised to an active plan. The graph limits remain unchanged; no lineage is truncated and no fake Source, empty-body hash or broader read grant is introduced.

Write paths acquire shared governance, branch, then Source / projection-clock locks. Scoped BEFORE STATEMENT guards establish that order for permission and source mutations before PostgreSQL takes row locks. Plain bodyless inspection and ordinary reads do not acquire a branch write lock. The existing NOLOGIN erasure owner has only the scoped branch policy needed by its already-authorized erasure function.

Prepare must match the reserved candidate source, exact source union and context binding. Commit must match the reserved delivery source. Existing plans cannot be ignored by submitting a command without a plan. Duplicate workers cannot replace a frozen plan with new contexts or acquire a second logical dispatch.

## Closure and recovery

A known capacity rejection before any dispatch may close the original turn only through a private failure guard. The abort transaction rechecks the original fence/generation, absence of Prepared/RECONCILING state and zero consumed call counters under the same control locks. A concurrent dispatcher that already consumed authorization blocks this cleanup path. A persisted abort receipt and user-reservation release remain atomic.

COMMITTED lineage closure requires the original committed business receipt and every reserved edge to exist as a real dependency. ABORTED closure requires the original abort proof. Both occur inside the business terminal transaction; actual dependency rows are never removed. Original pre-terminal fence identity is retained for checking an abort that advances the execution fence.

SENT/UNKNOWN, Prepared and unknown local COMMIT have no time-based capacity release. Missing receipts never establish noncommit. Source erasure or governance blocking must still permit bodyless plan inspection and known abort closure; cleanup must not require a now-revoked source-body read.

## Validation and limits

Required real PostgreSQL experiments cover each exact capacity boundary and one-over rejection, candidate-admissible/delivery-inadmissible graphs, two workers, asynchronous capacity competition, precise materialization, forged closure, atomic refund and lost COMMIT replies. Component tests do not accept a complete A/P/U/L scenario.

This reservation prevents deterministic capacity failure after a model purchase. The D0 whole-branch graph still has a finite lifetime. A separate design and real erase/rebuild experiments are required for scalable segmented lineage; raising constants or deleting historical edges is not an acceptable substitute.
