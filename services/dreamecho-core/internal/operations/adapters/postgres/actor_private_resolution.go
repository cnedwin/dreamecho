package postgres

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
)

var _ ports.ActorPrivateResolutionStore = (*Store)(nil)

// Stored verified evidence is an immutable original fact, even after the audit
// envelope expires. Its past verification is not a new send authorization.
func (s *Store) ReadActorPrivateResolutionOriginal(ctx context.Context, v domain.Scope, id domain.Identity, call string) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var found bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_execution_resolutions_v1 x JOIN dreamecho_operations.actor_private_dispatch_consumptions_v1 d USING(provider_call_id)JOIN dreamecho_operations.actor_private_stages_v1 s USING(dispatch_id)WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id,s.commit_key,s.input_fingerprint,x.provider_call_id)=($1,$2,$3,$4,$5,$6,$7,$8,$9,$10))`, args(v, id.TurnID, id.RunID, id.CommitKey, id.InputFingerprint, call)...).Scan(&found)
	return found, e
}

func (s *Store) ReadActorPrivateResolutionLookup(ctx context.Context, v domain.Scope, id domain.Identity, call string) (domain.ActorPrivateResolutionLookup, error) {
	out := domain.ActorPrivateResolutionLookup{Scope: v}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	a := &out.Authority
	e = tx.QueryRow(ctx, `SELECT a.authority_id,a.revision,a.configuration_hash,a.endpoint_binding_hash,a.issuer,a.key_id,a.public_key_hash,a.public_key,a.provider_identity,a.valid_from,a.valid_until,dreamecho_operations.actor_private_resolution_binding_v1(d,q.plan_json::jsonb->>'scopeHash')FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 d JOIN dreamecho_operations.actor_private_stages_v1 s USING(dispatch_id)JOIN dreamecho_operations.actor_private_cast_quotes_v1 q ON(q.tenant_id,q.principal_id,q.region,q.quote_id,q.plan_hash)=(d.tenant_id,d.principal_id,d.region,d.quote_id,d.plan_hash)JOIN dreamecho_operations.player_text_runtime_authorizations rt ON(rt.tenant_id,rt.region,rt.authorization_id,rt.revision)=(d.tenant_id,d.region,d.runtime_authorization_id,d.runtime_authorization_revision)JOIN dreamecho_operations.capability_resolution_authorities a ON(a.tenant_id,a.region,a.provider_identity)=(d.tenant_id,d.region,d.provider_identity)WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id,s.commit_key,s.input_fingerprint,d.provider_call_id)=($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)AND rt.execution_login::text=session_user::text AND a.active AND a.is_current AND a.valid_from<=clock_timestamp()AND a.valid_until>clock_timestamp()AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_observations_v1 o WHERE o.provider_call_id=d.provider_call_id AND(o.status='proposed'OR o.transport_json->>'outputState'IN('partial','complete')))`, args(v, id.TurnID, id.RunID, id.CommitKey, id.InputFingerprint, call)...).Scan(&a.AuthorityID, &a.Revision, &a.ConfigurationHash, &a.EndpointBindingHash, &a.Issuer, &a.KeyID, &a.PublicKeyHash, &a.PublicKey, &a.ProviderIdentity, &a.ValidFrom, &a.ValidUntil, &raw)
	if e != nil {
		return out, missing(e)
	}
	if json.Unmarshal(raw, &out.Binding) != nil {
		return out, domain.ErrActorPrivateRejected
	}
	return out, nil
}
func (s *Store) RecordActorPrivateResolution(ctx context.Context, v domain.Scope, proof domain.VerifiedActorPrivateResolution) error {
	raw := proof.Envelope()
	if len(raw) < 2 || len(raw) > 16384 {
		return domain.ErrActorPrivateRejected
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	evidence := proof.Evidence()
	b := evidence.Binding
	if b.InstanceID != v.InstanceID || b.BranchID != v.BranchID {
		return domain.ErrActorPrivateRejected
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.actor_private_execution_resolutions_v1(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,provider_call_id,authority_id,authority_revision,configuration_hash,evidence_hash,envelope_json,outcome)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)ON CONFLICT(provider_call_id)DO NOTHING`, args(v, b.TurnID, b.RunID, b.ProviderCallID, proof.AuthorityID(), proof.AuthorityRevision(), proof.ConfigurationHash(), proof.Hash(), string(raw), evidence.Outcome)...)
	if e != nil {
		return e
	}
	var saved []byte
	e = tx.QueryRow(ctx, `SELECT envelope_json FROM dreamecho_operations.actor_private_execution_resolutions_v1 WHERE `+where+` AND provider_call_id=$6`, args(v, b.ProviderCallID)...).Scan(&saved)
	if e != nil {
		return e
	}
	if !bytes.Equal(raw, saved) {
		return domain.ErrActorPrivateStale
	}
	return nil
}
