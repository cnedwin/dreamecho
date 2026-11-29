package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
)

var _ ports.ActorPrivatePlannerStore = (*Store)(nil)

func (s *Store) ReadActorPrivateStage(ctx context.Context, v domain.Scope, id string) (ports.ActorPrivateStageRecord, error) {
	out := ports.ActorPrivateStageRecord{Scope: v}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT turn_id,run_id,commit_key,input_fingerprint,observer_id,stage,plan_hash,dispatch_id,provider_call_id,context_hash,manifest_hash,coalesce(request_hash,''),fence,authority_generation,state,coalesce(options_hash,''),coalesce(selected_option_id,'') FROM dreamecho_operations.actor_private_stages_v1 WHERE `+where+` AND dispatch_id=$6`, args(v, id)...).Scan(&out.Identity.TurnID, &out.Identity.RunID, &out.Identity.CommitKey, &out.Identity.InputFingerprint, &out.ActorCharacterID, &out.Stage, &out.PlanHash, &out.DispatchID, &out.ProviderCallID, &out.ContextHash, &out.ManifestHash, &out.RequestHash, &out.Fence, &out.AuthorityGeneration, &out.State, &out.OptionsHash, &out.SelectedOptionID)
	return out, missing(e)
}
func (s *Store) PrepareActorPrivateStage(ctx context.Context, r ports.ActorPrivateStageRecord) error {
	if r.State != "PREPARED" || r.RequestHash != "" {
		return domain.ErrActorPrivateRejected
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.actor_private_stages_v1(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,input_fingerprint,observer_id,stage,plan_hash,dispatch_id,provider_call_id,context_hash,manifest_hash,fence,authority_generation)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`, args(r.Scope, r.Identity.TurnID, r.Identity.RunID, r.Identity.CommitKey, r.Identity.InputFingerprint, r.ActorCharacterID, r.Stage, r.PlanHash, r.DispatchID, r.ProviderCallID, r.ContextHash, r.ManifestHash, r.Fence, r.AuthorityGeneration)...)
	return e
}
func (s *Store) BindActorPrivateStageRequest(ctx context.Context, v domain.Scope, id, hash string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.actor_private_stages_v1 SET request_hash=$7 WHERE `+where+` AND dispatch_id=$6 AND state='PREPARED'AND request_hash IS NULL`, args(v, id, hash)...)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrActorPrivateStale
	}
	return nil
}
func (s *Store) BindActorPrivateStageOptions(ctx context.Context, v domain.Scope, id string, options []domain.ActorPrivateOption) error {
	if len(options) < 1 || len(options) > 32 {
		return domain.ErrActorPrivateRejected
	}
	raw, e := json.Marshal(options)
	if e != nil {
		return e
	}
	hash, e := wire.CanonicalHash(raw)
	if e != nil {
		return e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.actor_private_stages_v1 SET options_hash=$7,options_json=$8::jsonb WHERE `+where+` AND dispatch_id=$6 AND state='PREPARED'AND options_hash IS NULL AND request_hash IS NULL`, args(v, id, hash, raw)...)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrActorPrivateStale
	}
	return nil
}
func (s *Store) RecordActorPrivateSelection(ctx context.Context, v domain.Scope, id string, raw []byte) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var optionsRaw []byte
	e = tx.QueryRow(ctx, `SELECT options_json FROM dreamecho_operations.actor_private_stages_v1 WHERE `+where+` AND dispatch_id=$6 AND state='SENT'FOR UPDATE`, args(v, id)...).Scan(&optionsRaw)
	if e != nil {
		return missing(e)
	}
	var options []domain.ActorPrivateOption
	if json.Unmarshal(optionsRaw, &options) != nil {
		return domain.ErrActorPrivateRejected
	}
	selection, e := domain.DecodeActorPrivateSelection(raw, options)
	if e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.actor_private_stages_v1 SET selected_option_id=$7 WHERE `+where+` AND dispatch_id=$6 AND state='SENT'AND selected_option_id IS NULL`, args(v, id, selection.OptionIDs[0])...)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrActorPrivateStale
	}
	return nil
}
func (s *Store) TransitionActorPrivateStage(ctx context.Context, v domain.Scope, id, from, to string) error {
	if !domain.ActorPrivateStageTransition(from, to) {
		return domain.ErrActorPrivateStale
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.actor_private_stages_v1 SET state=$8 WHERE `+where+` AND dispatch_id=$6 AND state=$7`, args(v, id, from, to)...)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrActorPrivateStale
	}
	return nil
}
