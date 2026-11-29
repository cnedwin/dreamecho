package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
)

func (s *ImageVideoExecutionStore) ReadResolutionLookup(ctx context.Context, scope domain.Scope, call string) (domain.CapabilityExecutionResolutionLookup, error) {
	out := domain.CapabilityExecutionResolutionLookup{Scope: scope}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT a.authority_id,a.revision,a.configuration_hash,a.endpoint_binding_hash,a.issuer,a.key_id,a.public_key_hash,a.public_key,a.provider_identity,a.valid_from,a.valid_until,jsonb_build_object('ownerScopeHash',d.request_json::jsonb->'authorization'->>'ownerScopeHash','providerCallId',d.provider_call_id,'dispatchId',d.dispatch_id,'requestHash',d.request_hash,'providerIdentity',d.provider_identity,'providerIdempotencyKey',d.provider_idempotency_key,'deploymentId',d.deployment_id,'deploymentRevision',d.deployment_revision,'physicalBindingHash',d.physical_binding_hash,'consumedAt',to_char(d.consumed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'))FROM dreamecho_operations.capability_resolution_calls d JOIN dreamecho_operations.capability_resolution_authorities a ON(a.tenant_id,a.region,a.provider_identity)=(d.tenant_id,d.region,d.provider_identity)JOIN dreamecho_commerce.performance_operation_controls c ON(c.tenant_id,c.principal_id,c.region,c.operation_id)=(d.tenant_id,d.principal_id,d.region,d.operation_id)WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.provider_call_id=$4 AND c.assigned_service_login::text=session_user::text AND a.active AND a.is_current AND a.valid_from<=clock_timestamp()AND a.valid_until>clock_timestamp()AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=d.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o WHERE o.provider_call_id=d.provider_call_id AND o.outcome IN('pending','proposed'))AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_observations o WHERE(o.tenant_id,o.principal_id,o.region,o.operation_id)=(d.tenant_id,d.principal_id,d.region,d.operation_id)AND d.source_kind='author_text_first'AND o.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_observations o WHERE o.provider_call_id=d.provider_call_id AND o.outcome='proposed')`, visualOwnerArgs(scope, call)...).Scan(&out.Authority.AuthorityID, &out.Authority.Revision, &out.Authority.ConfigurationHash, &out.Authority.EndpointBindingHash, &out.Authority.Issuer, &out.Authority.KeyID, &out.Authority.PublicKeyHash, &out.Authority.PublicKey, &out.Authority.ProviderIdentity, &out.Authority.ValidFrom, &out.Authority.ValidUntil, &raw)
	if e != nil {
		return out, visualStoreError(e)
	}
	if s.decodeVisual("CapabilityExecutionResolutionBindingV2", raw, &out.Binding) != nil {
		return out, domain.ErrCapabilityFallbackUnproven
	}
	return out, nil
}
func (s *ImageVideoExecutionStore) RecordExecutionResolution(ctx context.Context, scope domain.Scope, v domain.VerifiedCapabilityExecutionResolution) error {
	raw := v.Envelope()
	if len(raw) < 2 || s.validator.Validate("#/$defs/CapabilityExecutionResolutionEnvelopeV2", raw) != nil || domain.PerformancePolicyRawHash(raw) != v.Hash() {
		return domain.ErrCapabilityFallbackUnproven
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.capability_execution_resolutions(tenant_id,principal_id,region,provider_call_id,authority_id,authority_revision,configuration_hash,evidence_hash,envelope_json,outcome,call_origin)VALUES($1::text,$2::text,$3::text,$4::text,$5,$6,$7,$8,$9,$10,(SELECT CASE WHEN source_kind='author_text_first'THEN'author_first'ELSE'capability_execution'END FROM dreamecho_operations.capability_resolution_calls WHERE tenant_id=$1::text AND principal_id=$2::text AND region=$3::text AND provider_call_id=$4::text))ON CONFLICT(provider_call_id)DO NOTHING`, visualOwnerArgs(scope, v.Evidence().Binding.ProviderCallID, v.AuthorityID(), v.AuthorityRevision(), v.AuthorityConfigurationHash(), v.Hash(), string(raw), v.Evidence().Outcome)...)
	if e != nil {
		return e
	}
	var stored json.RawMessage
	e = tx.QueryRow(ctx, `SELECT envelope_json FROM dreamecho_operations.capability_execution_resolutions WHERE `+visualOwnerWhere+` AND provider_call_id=$4`, visualOwnerArgs(scope, v.Evidence().Binding.ProviderCallID)...).Scan(&stored)
	if e != nil {
		return e
	}
	if string(stored) != string(raw) {
		return domain.ErrImageVideoConflict
	}
	return nil
}
