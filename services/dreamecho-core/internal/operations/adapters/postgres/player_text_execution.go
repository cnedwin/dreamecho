package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
)

var _ ports.PlayerTextExecutionStore = (*Store)(nil)

func (*Store) ReadPlayerTextAuthorization(ctx context.Context, scope domain.Scope, id string) (domain.PlayerTextRuntimeAuthorization, error) {
	var out domain.PlayerTextRuntimeAuthorization
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT authorization_id,revision,configuration_hash,physical_binding_hash,provider_identity,provider_profile_key,provider_model_key,execution_login::text,worker_id,writer_id,authority_identity_hash,max_output_tokens,supplier_upper_bound_minor,supplier_currency FROM dreamecho_operations.player_text_runtime_authorizations WHERE tenant_id=$1 AND region=$2 AND authorization_id=$3 AND is_current AND active AND execution_login::text=session_user::text FOR SHARE`, scope.TenantID, scope.Region, id).Scan(&out.Reference.AuthorizationID, &out.Reference.Revision, &out.Reference.ConfigurationHash, &out.PhysicalBindingHash, &out.ProviderIdentity, &out.ProviderProfileKey, &out.ProviderModelKey, &out.ExecutionLogin, &out.WorkerID, &out.WriterID, &out.AuthorityIdentityHash, &out.MaxOutputTokens, &out.SupplierUpperBoundMinor, &out.SupplierCurrency)
	return out, missing(e)
}
func (*Store) BindPlayerTextDispatch(ctx context.Context, scope domain.Scope, record domain.PlayerTextDispatchRecord) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var binding domain.PlayerTextDispatchBinding
	if json.Unmarshal(record.BindingJSON, &binding) != nil || domain.Scope(binding.Budget.Body.Scope) != scope {
		return domain.ErrInvalid
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.bind_player_text_dispatch($1,$2,$3,$4,$5,$6)`, string(record.BindingJSON), string(record.ContextPackJSON), record.ContextID, record.ContextHash, record.ManifestHash, string(record.ExecutionManifestJSON))
	return e
}
func (*Store) AppendPlayerTextObservation(ctx context.Context, scope domain.Scope, record domain.PlayerTextObservationRecord) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.player_text_runtime_observations(`+columns+`,dispatch_id,observation_json,observation_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,dreamecho_commerce.performance_account_raw_hash($9))`, args(scope, record.Identity.TurnID, record.Identity.RunID, record.DispatchID, string(record.CanonicalJSON))...)
	return e
}
