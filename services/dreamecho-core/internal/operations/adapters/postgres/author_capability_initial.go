package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"fmt"
	"sort"
)

func (s *AuthorCapabilityExecutionStore) ReadAuthorCapabilityInitial(ctx context.Context, l domain.AuthorExecutionLease) (domain.AuthorCapabilityInitialData, error) {
	var out domain.AuthorCapabilityInitialData
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	if e = NewAuthorExecutionStore().BindClaim(ctx, l); e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.require_author_execution_claim($1,$2,$3,$4)`, visualOwnerArgs(l.Scope, l.OperationID)...)
	if e != nil {
		return out, e
	}
	var quoteID, offer string
	var config []byte
	var consumed bool
	e = tx.QueryRow(ctx, `SELECT a.quote_id,j.configuration_json,a.admission_json::jsonb->'binding'->'task'->'selection'->>'offerKey',EXISTS(SELECT 1 FROM dreamecho_operations.performance_route_attempts x WHERE(x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id))FROM dreamecho_operations.author_execution_tasks j JOIN dreamecho_commerce.performance_admissions a USING(tenant_id,principal_id,region,operation_id)WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.operation_id=$4 AND j.task_id=$5 AND j.claim_id=$6 AND j.lease_epoch=$7 AND j.assigned_service_login::text=session_user::text FOR UPDATE OF j`, visualOwnerArgs(l.Scope, l.OperationID, l.TaskID, l.ClaimID, l.LeaseEpoch)...).Scan(&quoteID, &config, &offer, &consumed)
	if e != nil {
		return out, e
	}
	if consumed {
		return out, domain.ErrRoutingOriginalConflict
	}
	out.Frozen, e = s.ReadAuthorCapabilityQuote(ctx, l.Scope, quoteID)
	if e != nil {
		return out, fmt.Errorf("author initial frozen quote: %w", e)
	}
	var cfg struct {
		SourcePolicy domain.PerformancePolicyMetadata
		Offers       []struct {
			Offer  domain.PerformanceOfferV1
			Route  domain.PerformanceRouteV1
			Models []domain.PerformanceModelV1
		}
	}
	if json.Unmarshal(config, &cfg) != nil {
		return out, domain.ErrRoutingInvalid
	}
	out.SourcePolicy = domain.RoutingPolicyReference{PolicyID: cfg.SourcePolicy.PolicyID, Revision: cfg.SourcePolicy.Revision, ContentHash: cfg.SourcePolicy.ContentHash}
	var models []domain.PerformanceModelV1
	for _, entry := range cfg.Offers {
		if entry.Offer.Key == offer {
			if models != nil {
				return out, domain.ErrRoutingInvalid
			}
			out.Route = entry.Route
			models = entry.Models
		}
	}
	if len(models) < 1 || len(models) > 3 || !routingEqual(out.Route, out.Frozen.Plan.CircuitPolicy) || out.SourcePolicy.ContentHash != out.Frozen.Plan.PolicyHash {
		return out, fmt.Errorf("author initial frozen route binding: %w", domain.ErrCapabilityProcurementInvalid)
	}
	for i, m := range models {
		b, e := s.ReadAuthorCapabilityBackend(ctx, l.Scope, m, out.Frozen.Plan.Capability)
		if e != nil {
			return out, e
		}
		if i < len(out.Frozen.Plan.Models) && !routingEqual(b.Model, out.Frozen.Plan.Models[i]) {
			return out, fmt.Errorf("author initial frozen model binding: %w", domain.ErrCapabilityProcurementInvalid)
		}
		var raw []byte
		e = tx.QueryRow(ctx, `SELECT registry_json FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=$1 AND region=$2 AND deployment_id=$3 AND revision=$4 AND active AND is_current AND execution_login::text=session_user::text`, l.Scope.TenantID, l.Scope.Region, b.Model.DeploymentID, b.Model.DeploymentRevision).Scan(&raw)
		if e != nil {
			return out, e
		}
		var d domain.RoutingProviderDeployment
		if s.decodeVisual("RoutingProviderDeploymentV1", raw, &d) != nil || routingRegistryHashes(raw, d) != nil {
			return out, domain.ErrRoutingInvalid
		}
		identity := domain.RoutingHealthIdentity{TenantID: l.Scope.TenantID, Region: l.Scope.Region, Capability: domain.RoutingAuthorCapability(out.Frozen.Plan.Capability), DeploymentID: d.Reference.DeploymentID}
		w := domain.RoutingDeploymentWitness{Identity: identity, Deployment: d, AdapterKey: authorAdapterKey, AdapterVersion: authorAdapterVersion}
		out.Models = append(out.Models, domain.RoutingRouteModel{Model: m, Deployment: w})
		lock := domain.RoutingHealthLock{Identity: identity}
		e = tx.QueryRow(ctx, `SELECT revision,circuit_generation FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1 AND region=$2 AND capability=$3 AND deployment_id=$4`, identity.TenantID, identity.Region, identity.Capability, identity.DeploymentID).Scan(&lock.ExpectedRevision, &lock.ExpectedCircuitGeneration)
		if e != nil {
			return out, e
		}
		out.HealthLocks = append(out.HealthLocks, lock)
	}
	sort.Slice(out.HealthLocks, func(i, j int) bool {
		return out.HealthLocks[i].Identity.DeploymentID < out.HealthLocks[j].Identity.DeploymentID
	})
	return out, nil
}

// Only immutable actual dispatch metadata determines the cancellation path.
func (s *AuthorCapabilityExecutionStore) HasAuthorCapabilityInitialDispatch(ctx context.Context, l domain.AuthorExecutionLocator) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var found bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id,d.task_id)=($1,$2,$3,$4,$5)) OR EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id,d.task_id)=($1,$2,$3,$4,$5))`, visualOwnerArgs(l.Scope, l.OperationID, l.TaskID)...).Scan(&found)
	return found, e
}
