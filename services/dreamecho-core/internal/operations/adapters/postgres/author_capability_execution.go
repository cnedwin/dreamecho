package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"errors"
	"github.com/jackc/pgx/v5"
	"sort"
	"time"
)

type AuthorCapabilityExecutionStore struct{ *ImageVideoExecutionStore }

var _ ports.AuthorCapabilityStore = (*AuthorCapabilityExecutionStore)(nil)

func (s *AuthorCapabilityExecutionStore) ReadAuthorCapabilityInitialDeployment(ctx context.Context, scope domain.Scope, m domain.CapabilityProcurementModel) (domain.AuthorRuntimeDeployment, error) {
	var out domain.AuthorRuntimeDeployment
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT a.provider_identity,a.max_output_tokens,a.supplier_currency,a.supplier_upper_bound_minor FROM dreamecho_operations.author_runtime_deployments a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)WHERE(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)=($1,$2,$3,$4)AND d.active AND d.is_current AND d.deployment_kind='provider'AND d.configuration_hash=$5 AND d.physical_binding_hash=$6 AND d.registry_json::jsonb->>'workerId'=$7`, scope.TenantID, scope.Region, m.DeploymentID, m.DeploymentRevision, m.ConfigurationHash, m.PhysicalBindingHash, s.workerID).Scan(&out.ProviderIdentity, &out.MaxOutputTokens, &out.SupplierCurrency, &out.SupplierUpperBoundMinor)
	if e != nil {
		return out, visualStoreError(e)
	}
	if out.ProviderIdentity != m.ProviderIdentity || out.SupplierCurrency != m.SupplierCurrency || out.SupplierUpperBoundMinor != m.UpperBoundMinor {
		return out, domain.ErrCapabilityProcurementInvalid
	}
	return out, nil
}

func (s *AuthorCapabilityExecutionStore) ReadAuthorCapabilityQuote(ctx context.Context, scope domain.Scope, quoteID string) (domain.AuthorCapabilityFrozenQuote, error) {
	var out domain.AuthorCapabilityFrozenQuote
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT frozen_json FROM dreamecho_operations.capability_execution_quotes WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND quote_id=$4 FOR SHARE`, visualOwnerArgs(scope, quoteID)...).Scan(&raw)
	if e != nil {
		return out, visualStoreError(e)
	}
	if s.decodeVisual("AuthorCapabilityFrozenQuoteV2", raw, &out) != nil || out.Scope != scope || out.Plan.QuoteID != quoteID || out.Plan.Validate() != nil {
		return out, domain.ErrCapabilityProcurementInvalid
	}
	return out, nil
}

func NewAuthorCapabilityExecutionStore(worker string, validator *wire.Validator) (*AuthorCapabilityExecutionStore, error) {
	s, e := NewImageVideoExecutionStore(worker, validator)
	if e != nil {
		return nil, e
	}
	return &AuthorCapabilityExecutionStore{s}, nil
}

func (s *AuthorCapabilityExecutionStore) ReadAuthorCapabilityBackend(ctx context.Context, scope domain.Scope, model domain.PerformanceModelV1, capability string) (domain.AuthorCapabilityBackend, error) {
	var out domain.AuthorCapabilityBackend
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT b.backend_json FROM dreamecho_operations.author_capability_backends b JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(b.tenant_id,b.region,b.deployment_id,b.deployment_revision)WHERE b.tenant_id=$1 AND b.region=$2 AND b.capability=$3 AND b.logical_model_key=$4 AND b.provider_profile_key=$5 AND b.provider_model_key=$6 AND b.active AND b.is_current AND b.valid_until>clock_timestamp() AND d.active AND d.is_current AND d.registry_json::jsonb->>'workerId'=$7`, scope.TenantID, scope.Region, capability, model.Key, model.ProviderProfileKey, model.ProviderModelKey, s.workerID).Scan(&raw)
	if e != nil {
		return out, visualStoreError(e)
	}
	if s.decodeVisual("AuthorCapabilityBackendV2", raw, &out) != nil || out.MaxCallsPerMinute < 1 || out.MaxOutputTokens < 1 {
		return out, domain.ErrRoutingNotConfigured
	}
	return out, nil
}

func (s *AuthorCapabilityExecutionStore) StoreAuthorCapabilityQuote(ctx context.Context, q domain.AuthorCapabilityFrozenQuote) error {
	if q.Plan.Validate() != nil || q.Plan.RequiredRole != "AUTHOR" {
		return domain.ErrCapabilityProcurementInvalid
	}
	plan, e := s.encodeVisual("CapabilityProcurementPlanV2", q.Plan)
	if e != nil {
		return e
	}
	frozen, e := s.encodeVisual("AuthorCapabilityFrozenQuoteV2", q)
	if e != nil {
		return e
	}
	if domain.PerformancePolicyRawHash([]byte(plan)) != q.PlanHash {
		return domain.ErrCapabilityProcurementInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.capability_execution_quotes(tenant_id,principal_id,region,quote_id,plan_hash,plan_json,frozen_json)VALUES($1,$2,$3,$4,$5,$6,$7)ON CONFLICT(tenant_id,principal_id,region,quote_id)DO NOTHING`, visualOwnerArgs(q.Scope, q.Plan.QuoteID, q.PlanHash, plan, frozen)...)
	if e != nil {
		return e
	}
	var actual string
	e = tx.QueryRow(ctx, `SELECT frozen_json FROM dreamecho_operations.capability_execution_quotes WHERE `+visualOwnerWhere+` AND quote_id=$4`, visualOwnerArgs(q.Scope, q.Plan.QuoteID)...).Scan(&actual)
	if e != nil {
		return e
	}
	if actual != frozen {
		return domain.ErrRoutingOriginalConflict
	}
	return nil
}

func (s *AuthorCapabilityExecutionStore) LockAuthorCapability(ctx context.Context, lease domain.AuthorExecutionLease) (domain.AuthorCapabilitySnapshot, error) {
	var out domain.AuthorCapabilitySnapshot
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	if e = NewAuthorExecutionStore().BindClaim(ctx, lease); e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.require_author_execution_claim($1,$2,$3,$4)`, visualOwnerArgs(lease.Scope, lease.OperationID)...)
	if e != nil {
		return out, e
	}
	var frozenRaw, authorization []byte
	var first domain.AuthorCapabilityFirstDispatch
	first.OperationID, first.TaskID = lease.OperationID, lease.TaskID
	e = tx.QueryRow(ctx, `SELECT q.frozen_json,d.authorization_json,d.attempt_id,d.dispatch_id,d.provider_call_id,d.request_hash,d.authorization_json::jsonb->>'providerIdentity',d.authorization_json::jsonb->>'providerIdempotencyKey',d.authorized_at,clock_timestamp()FROM dreamecho_operations.author_execution_tasks j JOIN dreamecho_commerce.performance_admissions a USING(tenant_id,principal_id,region,operation_id)JOIN dreamecho_operations.capability_execution_quotes q ON(q.tenant_id,q.principal_id,q.region,q.quote_id)=(a.tenant_id,a.principal_id,a.region,a.quote_id)JOIN dreamecho_operations.author_runtime_dispatches d ON(d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.operation_id=$4 AND j.task_id=$5 AND j.claim_id=$6 AND j.lease_epoch=$7 AND j.assigned_service_login::text=session_user::text FOR UPDATE OF j`, visualOwnerArgs(lease.Scope, lease.OperationID, lease.TaskID, lease.ClaimID, lease.LeaseEpoch)...).Scan(&frozenRaw, &authorization, &first.AttemptID, &first.DispatchID, &first.ProviderCallID, &first.RequestHash, &first.ProviderIdentity, &first.ProviderIdempotencyKey, &first.AuthorizedAt, &out.ClockAt)
	if e != nil {
		return out, visualStoreError(e)
	}
	var frozen domain.AuthorCapabilityFrozenQuote
	if s.decodeVisual("AuthorCapabilityFrozenQuoteV2", frozenRaw, &frozen) != nil || frozen.Scope != lease.Scope {
		return out, domain.ErrCapabilityFallbackUnproven
	}
	out.Plan, out.PlanHash, out.Backends, out.First, out.FirstAuthorizationJSON = frozen.Plan, frozen.PlanHash, frozen.Backends, first, authorization
	rows, e := tx.Query(ctx, `SELECT d.attempt_id,d.dispatch_id,d.provider_call_id,d.authorization_json::jsonb->>'providerIdempotencyKey',d.request_hash,0,'normal',d.supplier_upper_bound_minor,d.authorized_at,coalesce(o.outcome,'unknown'),coalesce(o.observation_hash,d.request_hash),coalesce(o.observed_at,d.authorized_at),coalesce(x.outcome,''),coalesce(x.evidence_hash,''),x.verified_at,1 FROM dreamecho_operations.author_runtime_dispatches d LEFT JOIN dreamecho_operations.author_runtime_observations o USING(tenant_id,principal_id,region,operation_id)LEFT JOIN dreamecho_operations.capability_execution_resolutions x USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=($1,$2,$3,$4)
 UNION ALL SELECT d.attempt_id,d.dispatch_id,d.provider_call_id,d.provider_idempotency_key,d.request_hash,d.model_index,d.budget_kind,d.supplier_upper_bound_minor,d.consumed_at,coalesce(o.outcome,'unknown'),coalesce(o.observation_hash,d.request_hash),coalesce(o.observed_at,d.consumed_at),coalesce(x.outcome,''),coalesce(x.evidence_hash,''),x.verified_at,d.attempt_number FROM dreamecho_operations.capability_execution_dispatches d LEFT JOIN dreamecho_operations.author_capability_observations o USING(tenant_id,principal_id,region,provider_call_id)LEFT JOIN dreamecho_operations.capability_execution_resolutions x USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=($1,$2,$3,$4)AND d.source_kind='author_text'ORDER BY 16`, visualOwnerArgs(lease.Scope, lease.OperationID)...)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var h domain.CapabilityAttemptHistory
		var observed, resolved, proof string
		var resolutionTime *time.Time
		var ordinal uint32
		if e = rows.Scan(&h.AttemptID, &h.DispatchID, &h.ProviderCallID, &h.ProviderIdempotencyKey, &h.RequestHash, &h.ModelIndex, &h.BudgetKind, &h.UpperBoundMinor, &h.ConsumedAt, &observed, &h.EvidenceHash, &h.RecordedAt, &resolved, &proof, &resolutionTime, &ordinal); e != nil {
			rows.Close()
			return out, e
		}
		h.PlanHash = out.PlanHash
		h.Execution = "unknown"
		h.OutputState = "none"
		if ordinal != uint32(len(out.History)+1) {
			rows.Close()
			return out, domain.ErrCapabilityFallbackUnproven
		}
		if observed == "proposed" {
			h.Execution = "complete"
			h.OutputState = "complete"
		}
		if resolved != "" {
			if observed == "proposed" || resolutionTime == nil || (resolved != "not_sent" && resolved != "rejected_not_executed") {
				rows.Close()
				return out, domain.ErrCapabilityFallbackUnproven
			}
			h.Execution = resolved
			h.IndependentExclusionHash = proof
			h.RecordedAt = *resolutionTime
		}
		out.History = append(out.History, h)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	order := make([]int, len(out.Plan.Models))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		return out.Plan.Models[order[i]].DeploymentID < out.Plan.Models[order[j]].DeploymentID
	})
	out.Health = make([]domain.CapabilityHealthState, len(order))
	for _, i := range order {
		m := out.Plan.Models[i]
		h := domain.CapabilityHealthState{Identity: domain.CapabilityHealthIdentity{TenantID: lease.Scope.TenantID, Region: lease.Scope.Region, Capability: out.Plan.Capability, ProviderProfileKey: m.ProviderProfileKey, DeploymentID: m.DeploymentID}, Revision: 1, Generation: 1, State: "closed", FailureTimes: []time.Time{}}
		raw, e := s.encodeVisual("CapabilityHealthStateV2", h)
		if e != nil {
			return out, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.capability_execution_health(tenant_id,region,capability,provider_profile_key,deployment_id,revision,health_json)VALUES($1,$2,$3,$4,$5,1,$6)ON CONFLICT DO NOTHING`, lease.Scope.TenantID, lease.Scope.Region, out.Plan.Capability, m.ProviderProfileKey, m.DeploymentID, raw)
		if e != nil {
			return out, e
		}
		var actual []byte
		e = tx.QueryRow(ctx, `SELECT health_json FROM dreamecho_operations.capability_execution_health WHERE tenant_id=$1 AND region=$2 AND capability=$3 AND provider_profile_key=$4 AND deployment_id=$5 FOR UPDATE`, lease.Scope.TenantID, lease.Scope.Region, out.Plan.Capability, m.ProviderProfileKey, m.DeploymentID).Scan(&actual)
		if e != nil {
			return out, e
		}
		if s.decodeVisual("CapabilityHealthStateV2", actual, &out.Health[i]) != nil {
			return out, domain.ErrCapabilityFallbackUnproven
		}
	}
	return out, nil
}

func (s *AuthorCapabilityExecutionStore) ConsumeAuthorCapability(ctx context.Context, c domain.AuthorCapabilityConsumption) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	health, e := s.encodeVisual("CapabilityHealthStateV2", c.Health)
	if e != nil {
		return false, e
	}
	var inserted bool
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.consume_author_capability($1,$2,$3,$4)`, string(c.CanonicalRequestJSON), health, c.Lease.ClaimID, c.Lease.LeaseEpoch).Scan(&inserted)
	return inserted, e
}
func (s *AuthorCapabilityExecutionStore) ObserveAuthorCapability(ctx context.Context, c domain.AuthorCapabilityObservation) error {
	if s.validator.Validate("#/$defs/AuthorCapabilityObservationV2", c.CanonicalObservationJSON) != nil {
		return domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.author_capability_observations(tenant_id,principal_id,region,operation_id,provider_call_id,outcome,observation_json,observation_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, visualOwnerArgs(c.Lease.Scope, c.Lease.OperationID, c.ProviderCallID, c.Outcome, string(c.CanonicalObservationJSON), domain.PerformancePolicyRawHash(c.CanonicalObservationJSON))...)
	return e
}
func (s *AuthorCapabilityExecutionStore) StageAuthorCapabilityCompletion(ctx context.Context, c domain.AuthorCapabilityCompletion) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.stage_author_capability_completion($1,$2,$3,$4,$5,$6)`, visualOwnerArgs(c.Lease.Scope, c.Lease.OperationID, c.RequestHash, c.CandidateHash)...)
	return e
}
func (s *AuthorCapabilityExecutionStore) FinishAuthorCapabilityCompletion(ctx context.Context, c domain.AuthorCapabilityCompletion) (domain.AuthorExecutionTask, error) {
	var out domain.AuthorExecutionTask
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	if e = s.StageAuthorCapabilityCompletion(ctx, c); e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.author_capability_completions(tenant_id,principal_id,region,operation_id,provider_call_id,request_hash,candidate_hash,result_source_id,terminal_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, visualOwnerArgs(c.Lease.Scope, c.Lease.OperationID, c.ProviderCallID, c.RequestHash, c.CandidateHash, c.ResultSourceID, c.TerminalHash)...)
	if e != nil {
		return out, e
	}
	if e = bindAuthorExecutionWrite(ctx, c.Lease.AuthorExecutionLocator); e != nil {
		return out, e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_tasks j SET state='DONE',task_version=task_version+1,terminal_hash=$6 WHERE `+authorTaskWhere+` AND task_version=$7 AND state='LEASED'`, authorExecutionArgs(c.Lease.AuthorExecutionLocator, c.TerminalHash, c.Lease.TaskVersion)...)
	if e != nil {
		return out, e
	}
	if tag.RowsAffected() != 1 {
		return out, domain.ErrRoutingOriginalConflict
	}
	return NewAuthorExecutionStore().ReadTask(ctx, c.Lease.AuthorExecutionLocator)
}
func (s *AuthorCapabilityExecutionStore) ReadAuthorCapabilityCompletion(ctx context.Context, l domain.AuthorExecutionLocator) (domain.AuthorRuntimeCompletionOriginal, error) {
	var out domain.AuthorRuntimeCompletionOriginal
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT z.operation_id,z.request_hash,z.candidate_hash,z.result_source_id,z.terminal_hash FROM dreamecho_operations.author_capability_completions z JOIN dreamecho_operations.author_execution_tasks j USING(tenant_id,principal_id,region,operation_id)WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.task_id=$4 AND j.operation_id=$5 AND j.assigned_service_login::text=session_user::text`, authorExecutionArgs(l)...).Scan(&out.OperationID, &out.RequestHash, &out.CandidateHash, &out.ResultSourceID, &out.TerminalHash)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	out.Located = true
	return out, nil
}
