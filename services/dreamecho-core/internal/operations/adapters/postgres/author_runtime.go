package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

const authorAdapterKey = "dreamecho_author_runtime_text_v1"
const authorAdapterVersion = "sha256:7d5886e5226cb4a19689c8b508fa371cb879104ae809178f7e137be99e1a10e0"

// Explicit constructor: legacy NewPerformanceRoutingStore remains fixture-only.
func NewAuthorRuntimeRoutingStore(v RoutingCanonicalValidator) (*PerformanceRoutingStore, error) {
	if v == nil || routingNil(v) {
		return nil, domain.ErrRoutingNotConfigured
	}
	return &PerformanceRoutingStore{validator: v, fixture: domain.RoutingFixtureAdapterDescriptor{AdapterKey: authorAdapterKey, AdapterVersion: authorAdapterVersion}}, nil
}

var _ ports.AuthorRuntimeStore = (*PerformanceRoutingStore)(nil)

func (s *PerformanceRoutingStore) ReadAuthorRuntimeDeployment(ctx context.Context, q domain.RoutingDeploymentLookup) (domain.AuthorRuntimeDeployment, error) {
	empty := domain.AuthorRuntimeDeployment{}
	if s == nil || s.fixture.AdapterKey != authorAdapterKey || q.AdapterKey != authorAdapterKey || q.AdapterVersion != authorAdapterVersion || q.Identity.Validate() != nil || q.Reference.Validate() != nil {
		return empty, domain.ErrRoutingNotConfigured
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return empty, e
	}
	var out domain.AuthorRuntimeDeployment
	e = tx.QueryRow(ctx, `SELECT a.provider_identity,a.max_output_tokens,a.supplier_currency,a.supplier_upper_bound_minor FROM dreamecho_operations.author_runtime_deployments a JOIN dreamecho_operations.performance_provider_deployments d ON d.tenant_id=a.tenant_id AND d.region=a.region AND d.deployment_id=a.deployment_id AND d.revision=a.deployment_revision WHERE a.tenant_id=$1 AND a.region=$2 AND a.deployment_id=$3 AND a.deployment_revision=$4 AND a.adapter_key=$5 AND a.adapter_version=$6 AND d.configuration_hash=$7 AND d.deployment_kind='provider'AND d.is_current AND d.active AND d.execution_login::text=session_user::text`, q.Identity.TenantID, q.Identity.Region, q.Identity.DeploymentID, q.Reference.Revision, q.AdapterKey, q.AdapterVersion, q.Reference.ConfigurationHash).Scan(&out.ProviderIdentity, &out.MaxOutputTokens, &out.SupplierCurrency, &out.SupplierUpperBoundMinor)
	if e != nil {
		return empty, routingDBError(e)
	}
	return out, nil
}
func (s *PerformanceRoutingStore) ConsumeAuthorRuntime(ctx context.Context, c domain.AuthorRuntimeConsumption) (bool, error) {
	if s == nil || s.fixture.AdapterKey != authorAdapterKey || len(c.CanonicalRequestJSON) > 1179648 || c.LeaseEpoch < 1 {
		return false, domain.ErrRoutingNotConfigured
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var inserted bool
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.author_runtime_consume($1,$2,$3)`, string(c.CanonicalRequestJSON), c.ClaimID, c.LeaseEpoch).Scan(&inserted)
	return inserted, routingDBError(e)
}
func (s *PerformanceRoutingStore) RecordAuthorRuntimeObservation(ctx context.Context, c domain.AuthorRuntimeObservationCommand) error {
	if s == nil || s.fixture.AdapterKey != authorAdapterKey || len(c.CanonicalObservationJSON) > 16384 {
		return domain.ErrRoutingNotConfigured
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.author_runtime_observations(tenant_id,principal_id,region,operation_id,observation_hash,observation_json,outcome)VALUES($1,$2,$3,$4,$5,$6,$7)`, c.Scope.TenantID, c.Scope.PrincipalID, c.Scope.Region, c.OperationID, routingRawHash(c.CanonicalObservationJSON), string(c.CanonicalObservationJSON), c.Outcome)
	return routingDBError(e)
}
