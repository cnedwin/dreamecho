package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"time"
)

var _ ports.ActorPrivateDispatchStore = (*Store)(nil)

func (*Store) ReadActorPrivatePolicyBinding(ctx context.Context, v domain.Scope, actor, releaseHash string) (domain.ActorPrivatePolicyBinding, error) {
	var out domain.ActorPrivatePolicyBinding
	e := platform.WithinObserver(ctx, actor, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT dreamecho_content.actor_private_policy_binding_v1($1,$2,$3,$4,$5,$6,$7)`, args(v, actor, releaseHash)...).Scan(&raw); e != nil {
			return e
		}
		if len(raw) == 0 || string(raw) == "null" {
			return domain.ErrActorPrivateUnavailable
		}
		if json.Unmarshal(raw, &out) != nil {
			return domain.ErrActorPrivateRejected
		}
		return nil
	})
	return out, e
}

func (*Store) ReadActorPrivateStageOptions(ctx context.Context, v domain.Scope, dispatch string) ([]domain.ActorPrivateOption, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT options_json FROM dreamecho_operations.actor_private_stages_v1 WHERE `+where+` AND dispatch_id=$6`, args(v, dispatch)...).Scan(&raw)
	if e != nil {
		return nil, missing(e)
	}
	var out []domain.ActorPrivateOption
	if json.Unmarshal(raw, &out) != nil {
		return nil, domain.ErrActorPrivateRejected
	}
	return out, nil
}

func (*Store) ReadActorPrivateRuntimeRoute(ctx context.Context, v domain.Scope, stage, routeHash string) (domain.ActorPrivateRuntimeRoute, error) {
	var out domain.ActorPrivateRuntimeRoute
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	a := &out.RuntimeAuthorization
	e = tx.QueryRow(ctx, `SELECT r.stage,r.model_key,r.route_hash,r.output_rights_hash,r.valid_until,a.authorization_id,a.revision,a.configuration_hash,a.physical_binding_hash,a.provider_identity,a.provider_profile_key,a.provider_model_key,a.execution_login::text,a.worker_id,a.writer_id,a.authority_identity_hash,a.max_output_tokens,a.supplier_upper_bound_minor,a.supplier_currency FROM dreamecho_operations.actor_private_runtime_routes_v1 r JOIN dreamecho_operations.player_text_runtime_authorizations a ON(a.tenant_id,a.region,a.authorization_id,a.revision)=(r.tenant_id,r.region,r.runtime_authorization_id,r.runtime_authorization_revision)WHERE(r.tenant_id,r.region,r.stage,r.route_hash)=($1,$2,$3,$4)AND r.active AND r.valid_until>clock_timestamp()AND a.active AND a.is_current AND a.execution_login::text=session_user::text FOR SHARE OF r,a`, v.TenantID, v.Region, stage, routeHash).Scan(&out.Stage, &out.ModelKey, &out.RouteHash, &out.OutputRightsHash, &out.ValidUntil, &a.Reference.AuthorizationID, &a.Reference.Revision, &a.Reference.ConfigurationHash, &a.PhysicalBindingHash, &a.ProviderIdentity, &a.ProviderProfileKey, &a.ProviderModelKey, &a.ExecutionLogin, &a.WorkerID, &a.WriterID, &a.AuthorityIdentityHash, &a.MaxOutputTokens, &a.SupplierUpperBoundMinor, &a.SupplierCurrency)
	return out, missing(e)
}

func (s *Store) ReadActorPrivateQuoteRuntimeRoute(ctx context.Context, v domain.Scope, stage, model string) (domain.ActorPrivateRuntimeRoute, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ActorPrivateRuntimeRoute{}, e
	}
	rows, e := tx.Query(ctx, `SELECT r.route_hash FROM dreamecho_operations.actor_private_runtime_routes_v1 r JOIN dreamecho_operations.player_text_runtime_authorizations a ON(a.tenant_id,a.region,a.authorization_id,a.revision)=(r.tenant_id,r.region,r.runtime_authorization_id,r.runtime_authorization_revision)WHERE(r.tenant_id,r.region,r.stage,r.model_key)=($1,$2,$3,$4)AND r.active AND r.valid_until>clock_timestamp()AND a.active AND a.is_current AND a.execution_login::text=session_user::text ORDER BY r.route_hash LIMIT 2 FOR SHARE OF r,a`, v.TenantID, v.Region, stage, model)
	if e != nil {
		return domain.ActorPrivateRuntimeRoute{}, e
	}
	hashes := []string{}
	for rows.Next() {
		var hash string
		if e = rows.Scan(&hash); e != nil {
			rows.Close()
			return domain.ActorPrivateRuntimeRoute{}, e
		}
		hashes = append(hashes, hash)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return domain.ActorPrivateRuntimeRoute{}, e
	}
	if len(hashes) != 1 {
		return domain.ActorPrivateRuntimeRoute{}, domain.ErrActorPrivateUnavailable
	}
	return s.ReadActorPrivateRuntimeRoute(ctx, v, stage, hashes[0])
}

func (*Store) ConsumeActorPrivateDispatch(ctx context.Context, c domain.ActorPrivateDispatchConsumption) (time.Time, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	job, e := json.Marshal(c.Job)
	if e != nil {
		return time.Time{}, e
	}
	var consumed time.Time
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.consume_actor_private_dispatch_v1($1,$2::jsonb,$3)`, string(c.DraftJSON), string(job), c.AttemptID).Scan(&consumed)
	return consumed, e
}

func (*Store) RecordActorPrivateDispatchOutcome(ctx context.Context, c domain.ActorPrivateOutcomeRecord) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.actor_private_dispatch_observations_v1(tenant_id,principal_id,region,dispatch_id,provider_call_id,request_hash,response_hash,status,selected_option_id,transport_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,''),$10::jsonb)`, c.Scope.TenantID, c.Scope.PrincipalID, c.Scope.Region, c.DispatchID, c.ProviderCallID, c.RequestHash, c.ResponseHash, c.Status, c.SelectedOptionID, string(c.Transport))
	return e
}
