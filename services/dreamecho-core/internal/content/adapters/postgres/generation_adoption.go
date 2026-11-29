package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

var _ ports.GenerationAdoptionStore = (*Store)(nil)

func (st *Store) LockGenerationAdoptionKey(ctx context.Context, s domain.Scope, key string) error {
	if !domain.ValidKey(key) {
		return domain.ErrInvalid
	}
	if e := lockOwner(ctx, s); e != nil {
		return e
	}
	tx, e := executor(ctx, s)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.content.generation.adopt.v1',$1::text,$2::text,$3::text,$4::text)::text,0))`, args(s, key)...)
	return e
}

// LockGenerationAdoptionSource acquires the same operation advisory used by
// cancellation before the caller can retain a shared mutable-control lock.
// It validates the actual owner/actor and retains Content governance first.
func (st *Store) LockGenerationAdoptionSource(ctx context.Context, actor domain.GenerationSourceActor, source domain.GenerationAdoptionSourceQuery) error {
	if actor.Validate() != nil || actor.Purpose != "author_result_read" || source.Validate() != nil {
		return domain.ErrInvalid
	}
	raw, e := generationCanonical(map[string]any{"tenantId": actor.Scope.TenantID, "principalId": actor.Scope.PrincipalID, "region": actor.Scope.Region})
	if e != nil || generationRawHash(raw) != source.OwnerScopeHash {
		return domain.ErrInvalid
	}
	governance, e := NewGenerationStore().LockGenerationGovernance(ctx, actor, domain.GenerationWriteLock)
	if e != nil {
		return e
	}
	if governance.OwnerScopeHash != source.OwnerScopeHash {
		return domain.ErrInvalid
	}
	tx, _, e := generationExecutor(ctx, actor)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('dreamecho.performance.operation.v1:'||dreamecho_commerce.performance_owner_scope_hash($1,$2,$3)||':'||$4,0))`, actor.Scope.TenantID, actor.Scope.PrincipalID, actor.Scope.Region, source.OperationID)
	return e
}

func (st *Store) InspectGenerationAdoption(ctx context.Context, s domain.Scope, q domain.GenerationAdoptionOriginalQuery) (domain.StoredGenerationAdoption, error) {
	var out domain.StoredGenerationAdoption
	if !domain.ValidKey(q.IdempotencyKey) || !domain.ValidHash(q.RequestFingerprint) {
		return out, domain.ErrInvalid
	}
	tx, e := executor(ctx, s)
	if e != nil {
		return out, e
	}
	var raw, fp string
	e = tx.QueryRow(ctx, `SELECT receipt_json,request_fingerprint FROM dreamecho_content.generation_adoptions WHERE `+ownerWhere+` AND idempotency_key=$4`, args(s, q.IdempotencyKey)...).Scan(&raw, &fp)
	if e != nil {
		return out, classify(e)
	}
	if fp != q.RequestFingerprint {
		return out, domain.ErrConflict
	}
	if len(raw) > 16384 || json.Unmarshal([]byte(raw), &out.Receipt) != nil || out.Receipt.OwnerScopeHash != q.OwnerScopeHash || out.Receipt.IdempotencyKey != q.IdempotencyKey || out.Receipt.RequestFingerprint != fp {
		return out, domain.ErrInvalid
	}
	out.CanonicalReceiptJSON = bytes.Clone([]byte(raw))
	out.Replayed = true
	return out, nil
}
func (st *Store) PrepareGenerationAdoption(ctx context.Context, p domain.PreparedGenerationAdoption) error {
	c := p.Command
	if c.Actor.Validate() != nil || c.Actor.Purpose != "author_result_read" || c.Request.Validate() != nil || c.ResultSource.Validate() != nil || generationRawHash(p.CanonicalDefinitionJSON) != p.DefinitionHash || !bytes.Equal(p.CanonicalDefinitionJSON, c.Request.Definition) {
		return domain.ErrInvalid
	}
	actor, e := generationActorJSON(c.Actor)
	if e != nil {
		return e
	}
	raw, e := generationCanonical(map[string]any{"operationId": c.OperationID, "idempotencyKey": c.IdempotencyKey, "requestFingerprint": c.RequestFingerprint, "actor": json.RawMessage(actor), "request": c.Request, "resultSource": c.ResultSource, "definitionHash": p.DefinitionHash, "definitionJSON": string(p.CanonicalDefinitionJSON)})
	if e != nil || len(raw) > 2228224 {
		return domain.ErrInvalid
	}
	tx, e := executor(ctx, c.Actor.Scope)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT set_config('dreamecho.content.adoption',$1,true)`, string(raw))
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_content.require_generation_adoption($1,$2,$3)`, args(c.Actor.Scope)...)
	return e
}
func (st *Store) AppendGenerationAdoption(ctx context.Context, s domain.Scope, r domain.GenerationAdoptionReceipt) (domain.StoredGenerationAdoption, error) {
	var out domain.StoredGenerationAdoption
	tx, e := executor(ctx, s)
	if e != nil {
		return out, e
	}
	var at time.Time
	if r.Previous.Kind == "character_asset" {
		e = tx.QueryRow(ctx, `SELECT created_at FROM dreamecho_content.character_revisions WHERE `+ownerWhere+` AND operation_id=$4`, args(s, r.OperationID)...).Scan(&at)
	} else {
		e = tx.QueryRow(ctx, `SELECT created_at FROM dreamecho_content.draft_revisions WHERE `+ownerWhere+` AND operation_id=$4`, args(s, r.OperationID)...).Scan(&at)
	}
	if e != nil {
		return out, classify(e)
	}
	r.CreatedAt = at.UTC().Format(time.RFC3339Nano)
	raw, e := generationCanonical(r)
	if e != nil || len(raw) > 16384 {
		return out, domain.ErrInvalid
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.generation_adoptions(tenant_id,principal_id,region,operation_id,idempotency_key,request_fingerprint,receipt_json)VALUES($1,$2,$3,$4,$5,$6,$7)`, args(s, r.OperationID, r.IdempotencyKey, r.RequestFingerprint, string(raw))...)
	if e != nil {
		return out, classify(e)
	}
	out, e = st.InspectGenerationAdoption(ctx, s, domain.GenerationAdoptionOriginalQuery{OwnerScopeHash: r.OwnerScopeHash, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: r.RequestFingerprint})
	out.Replayed = false
	return out, e
}
