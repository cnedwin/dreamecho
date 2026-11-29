# DreamEcho optional context query budget

Source-only increment; no original frozen design is modified.

- Only optional EvidenceGroup source and per-observer admission reads share a maximum 512 Query/QueryRow starts and 200 ms query-admission window per context compilation. A query already in flight remains governed by the existing statement timeout and entire Core transaction deadline. This is not a 200 ms latency claim.
- A budget miss happens before PostgreSQL execution. It neither cancels a server statement nor proves a COMMIT outcome. Only the exact budget sentinel may omit the entire current group and the remaining optional groups. Mandatory World/content/bootstrap, current authorization, complete lineage, final schema and manifest checks retain their existing fail-closed semantics.
- Exec is outside this read budget so the existing observer-narrowing helper can always attempt to restore its original observer. Any restoration error is joined with the prior error; it cannot be mistaken for the exact recoverable budget sentinel. No positive permission cache or new authorization authority is introduced.
- A group with more than 32 distinct sources is wholly excluded before body projection; conflicting versions of one source fail closed. This matches ContextSelection.sourceRefs rather than emitting a partial group.
- A source permission-revision query error must return immediately; it cannot be overwritten by a later suppression query.
- Delta additions are one RLS-filtered batch over the already authorized manifest IDs, retaining original sorted manifest order. Invalidation reads have a 129-row sentinel: over 128 fails the mandatory delta instead of silently truncating.

Scope: query admission and exact delta work only. This does not implement pgvector, semantic ranking, recall quality or a production latency benchmark. All new unit/real-PG test sources are NOT_RUN until concentrated verification.
