package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
)

type ImageVideoExecutionStore struct {
	workerID  string
	validator *wire.Validator
}

func NewImageVideoExecutionStore(workerID string, validator *wire.Validator) (*ImageVideoExecutionStore, error) {
	if !domain.ValidPerformancePolicyID(workerID, "worker") || validator == nil {
		return nil, domain.ErrImageVideoInvalid
	}
	return &ImageVideoExecutionStore{workerID: workerID, validator: validator}, nil
}

func (s *ImageVideoExecutionStore) decodeVisual(definition string, raw []byte, out any) error {
	if s == nil || s.validator == nil || s.validator.Validate("#/$defs/"+definition, raw) != nil || json.Unmarshal(raw, out) != nil {
		return domain.ErrImageVideoConflict
	}
	return nil
}

func (s *ImageVideoExecutionStore) encodeVisual(definition string, value any) (string, error) {
	raw, e := visualJSON(value)
	if e != nil {
		return "", e
	}
	if s == nil || s.validator == nil || s.validator.Validate("#/$defs/"+definition, []byte(raw)) != nil {
		return "", domain.ErrImageVideoInvalid
	}
	return raw, nil
}

var _ ports.ImageVideoExecutionStore = (*ImageVideoExecutionStore)(nil)

func visualJSON(v any) (string, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	return string(raw), e
}
func visualStoreError(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.ErrImageVideoUnavailable
	}
	return e
}

const visualOwnerWhere = `tenant_id=$1 AND principal_id=$2 AND region=$3`

func visualOwnerArgs(s domain.Scope, rest ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region}, rest...)
}
func (s *ImageVideoExecutionStore) ReadImageVideoBackend(ctx context.Context, scope domain.Scope, model domain.PerformanceModelV1, capability string) (domain.ImageVideoBackend, error) {
	var out domain.ImageVideoBackend
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT backend_json FROM dreamecho_operations.image_video_execution_backends WHERE tenant_id=$1 AND region=$2 AND capability=$3 AND logical_model_key=$4 AND provider_profile_key=$5 AND provider_model_key=$6 AND active AND is_current AND valid_until>clock_timestamp()`, scope.TenantID, scope.Region, capability, model.Key, model.ProviderProfileKey, model.ProviderModelKey).Scan(&raw)
	if e != nil {
		return out, visualStoreError(e)
	}
	if s.decodeVisual("ImageVideoBackendV2", raw, &out) != nil || out.WorkerID != s.workerID || out.MaxCallsPerMinute < 1 {
		return out, domain.ErrImageVideoUnavailable
	}
	return out, nil
}
func (s *ImageVideoExecutionStore) StoreFrozenQuote(ctx context.Context, q domain.ImageVideoFrozenQuote) error {
	if q.Plan.Validate() != nil {
		return domain.ErrImageVideoInvalid
	}
	plan, e := s.encodeVisual("CapabilityProcurementPlanV2", q.Plan)
	if e != nil {
		return e
	}
	frozen, e := s.encodeVisual("ImageVideoFrozenQuoteV2", q)
	if e != nil {
		return e
	}
	if domain.PerformancePolicyRawHash([]byte(plan)) != q.PlanHash {
		return domain.ErrImageVideoConflict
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
		return domain.ErrImageVideoConflict
	}
	return nil
}
func (s *ImageVideoExecutionStore) ReadFrozenQuote(ctx context.Context, scope domain.Scope, hash string) (domain.ImageVideoFrozenQuote, error) {
	var out domain.ImageVideoFrozenQuote
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT frozen_json FROM dreamecho_operations.capability_execution_quotes WHERE `+visualOwnerWhere+` AND plan_hash=$4`, visualOwnerArgs(scope, hash)...).Scan(&raw)
	if e != nil {
		return out, visualStoreError(e)
	}
	if s.decodeVisual("ImageVideoFrozenQuoteV2", raw, &out) != nil || out.Scope != scope || out.PlanHash != hash || out.Plan.Validate() != nil {
		return out, domain.ErrImageVideoConflict
	}
	return out, nil
}
func (s *ImageVideoExecutionStore) InspectOriginal(ctx context.Context, scope domain.Scope, q domain.ImageVideoOriginalQuery) (domain.ImageVideoOriginal, error) {
	out := domain.ImageVideoOriginal{Kind: "not_located"}
	if !mediaExecutionKey.MatchString(q.IdempotencyKey) || !mediaExecutionDigest.MatchString(q.RequestFingerprint) {
		return out, domain.ErrImageVideoInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var operation, fp string
	e = tx.QueryRow(ctx, `SELECT operation_id,request_fingerprint FROM dreamecho_operations.image_video_execution_jobs WHERE `+visualOwnerWhere+` AND idempotency_key=$4`, visualOwnerArgs(scope, q.IdempotencyKey)...).Scan(&operation, &fp)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if fp != q.RequestFingerprint {
		return out, domain.ErrImageVideoConflict
	}
	task, e := s.ReadTask(ctx, scope, operation)
	if e != nil {
		return out, e
	}
	return domain.ImageVideoOriginal{Kind: "located", Receipt: &task.Receipt}, nil
}
func (s *ImageVideoExecutionStore) AppendTask(ctx context.Context, t domain.ImageVideoTask) error {
	raw, e := s.encodeVisual("ImageVideoTaskV2", t)
	if e != nil {
		return e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.image_video_execution_jobs(tenant_id,principal_id,region,operation_id,task_id,plan_hash,required_role,source_kind,idempotency_key,request_fingerprint,task_json,task_hash,admission_hash,deadline_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, t.Receipt.TaskID, t.Receipt.PlanHash, t.Plan.RequiredRole, t.Source.Kind, t.Receipt.IdempotencyKey, t.Receipt.RequestFingerprint, raw, domain.PerformancePolicyRawHash(t.CanonicalTaskJSON), t.Receipt.AdmissionHash, t.DeadlineAt)...)
	return e
}
func (s *ImageVideoExecutionStore) ReadTask(ctx context.Context, scope domain.Scope, operation string) (domain.ImageVideoTask, error) {
	return s.readTask(ctx, scope, operation, false)
}
func (s *ImageVideoExecutionStore) readTask(ctx context.Context, scope domain.Scope, operation string, lock bool) (domain.ImageVideoTask, error) {
	var out domain.ImageVideoTask
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	var state, claim string
	var version, epoch uint64
	var until time.Time
	var consumed, unknown bool
	sql := `SELECT j.task_json,j.state,j.task_version,coalesce(j.claim_id,''),j.lease_epoch,coalesce(j.lease_until,'epoch'::timestamptz),EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d LEFT JOIN dreamecho_operations.capability_execution_observations o USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)AND(o.outcome IS NULL OR o.outcome='unknown'))FROM dreamecho_operations.image_video_execution_jobs j WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.operation_id=$4`
	if lock {
		sql += ` FOR UPDATE OF j`
	}
	e = tx.QueryRow(ctx, sql, visualOwnerArgs(scope, operation)...).Scan(&raw, &state, &version, &claim, &epoch, &until, &consumed, &unknown)
	if e != nil {
		return out, visualStoreError(e)
	}
	if s.decodeVisual("ImageVideoTaskV2", raw, &out) != nil || out.Scope.TenantID != scope.TenantID || out.Scope.PrincipalID != scope.PrincipalID || out.Scope.Region != scope.Region || scope.InstanceID != "" && out.Scope != scope || out.Receipt.OperationID != operation {
		return out, domain.ErrImageVideoConflict
	}
	out.State = state
	out.TaskVersion = version
	out.ClaimID = claim
	out.LeaseEpoch = epoch
	out.LeaseUntil = until
	out.HasConsumed = consumed
	out.HasUnknown = unknown
	switch state {
	case "PENDING":
		out.Receipt.State = "accepted"
	case "LEASED":
		out.Receipt.State = "running"
	case "DONE":
		var outcome string
		if e = tx.QueryRow(ctx, `SELECT business_outcome FROM dreamecho_commerce.performance_operation_controls WHERE `+visualOwnerWhere+` AND operation_id=$4`, visualOwnerArgs(scope, operation)...).Scan(&outcome); e != nil {
			return domain.ImageVideoTask{}, e
		}
		if outcome == "COMMITTED" {
			out.Receipt.State = "committed"
		} else if outcome == "ABORTED" {
			out.Receipt.State = "aborted"
		} else {
			return domain.ImageVideoTask{}, domain.ErrImageVideoConflict
		}
	default:
		out.Receipt.State = "reconciling"
	}
	return out, nil
}
func (s *ImageVideoExecutionStore) Claim(ctx context.Context, q domain.ImageVideoClaim) (domain.ImageVideoTask, error) {
	if q.WorkerID != s.workerID || !domain.ValidPerformancePolicyID(q.ClaimID, "claim") || q.LeaseDuration < time.Second || q.LeaseDuration > 90*time.Second {
		return domain.ImageVideoTask{}, domain.ErrImageVideoInvalid
	}
	t, e := s.readTask(ctx, q.Scope, q.OperationID, true)
	if e != nil {
		return t, e
	}
	if t.Receipt.TaskID != q.TaskID || t.WorkerID != q.WorkerID || t.TaskVersion != q.ExpectedTaskVersion {
		return t, domain.ErrImageVideoConflict
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return t, e
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return t, e
	}
	// Recovery extends the same claim and epoch; it cannot mint an old permit,
	// clear consumed calls, reset uncertainty, or change the frozen procurement.
	if t.State != "PENDING" && t.State != "LEASED" && t.State != "RECONCILING" || t.State != "PENDING" && now.Before(t.LeaseUntil) {
		return t, domain.ErrImageVideoUnknown
	}
	until := now.Add(q.LeaseDuration)
	if t.DeadlineAt.Before(until) {
		until = t.DeadlineAt
	}
	result, e := tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_jobs j SET state='LEASED',claim_id=coalesce(j.claim_id,$5),lease_epoch=CASE WHEN j.claim_id IS NULL THEN 1 ELSE j.lease_epoch END,lease_until=$6,task_version=j.task_version+1 FROM dreamecho_commerce.performance_operation_controls c WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.operation_id=$4 AND j.task_version=$7 AND j.state IN('PENDING','LEASED','RECONCILING')AND(c.tenant_id,c.principal_id,c.region,c.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)AND c.business_outcome='OPEN'AND c.prepared_source_id IS NULL AND c.execution_evidence_json IS NULL AND(c.assigned_service_login::text=session_user::text)`, visualOwnerArgs(q.Scope, q.OperationID, q.ClaimID, until, q.ExpectedTaskVersion)...)
	if e != nil {
		return t, e
	}
	if result.RowsAffected() != 1 {
		return t, domain.ErrImageVideoConflict
	}
	return s.readTask(ctx, q.Scope, q.OperationID, false)
}
func (s *ImageVideoExecutionStore) LockExecution(ctx context.Context, t domain.ImageVideoTask) (domain.CapabilityExecutionSnapshot, error) {
	var out domain.CapabilityExecutionSnapshot
	actual, e := s.readTask(ctx, t.Scope, t.Receipt.OperationID, true)
	if e != nil {
		return out, e
	}
	if actual.State != "LEASED" || actual.ClaimID != t.ClaimID || actual.LeaseEpoch != t.LeaseEpoch || actual.TaskVersion != t.TaskVersion {
		return out, domain.ErrImageVideoConflict
	}
	out.Task = actual
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&out.ClockAt); e != nil {
		return out, e
	}
	if !out.ClockAt.Before(actual.LeaseUntil) {
		return out, domain.ErrImageVideoUnknown
	}
	// The Content projection verifies this against the locked actual visual job;
	// it cannot reuse a text-generation claim or infer a claim from an operation ID.
	claimJSON, e := json.Marshal(map[string]any{"operationId": actual.Receipt.OperationID, "taskId": actual.Receipt.TaskID, "claimId": actual.ClaimID, "leaseEpoch": actual.LeaseEpoch, "taskVersion": actual.TaskVersion, "leaseUntil": actual.LeaseUntil})
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT set_config('dreamecho.visual_execution.claim',$1,true)`, string(claimJSON)); e != nil {
		return out, e
	}
	order := make([]int, len(actual.Plan.Models))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		return actual.Plan.Models[order[i]].DeploymentID < actual.Plan.Models[order[j]].DeploymentID
	})
	out.Health = make([]domain.CapabilityHealthState, len(order))
	for _, i := range order {
		m := actual.Plan.Models[i]
		state := domain.CapabilityHealthState{Identity: domain.CapabilityHealthIdentity{TenantID: t.Scope.TenantID, Region: t.Scope.Region, Capability: t.Plan.Capability, ProviderProfileKey: m.ProviderProfileKey, DeploymentID: m.DeploymentID}, Revision: 1, Generation: 1, State: "closed", FailureTimes: []time.Time{}}
		raw, e := s.encodeVisual("CapabilityHealthStateV2", state)
		if e != nil {
			return out, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.capability_execution_health(tenant_id,region,capability,provider_profile_key,deployment_id,revision,health_json)VALUES($1,$2,$3,$4,$5,1,$6)ON CONFLICT DO NOTHING`, t.Scope.TenantID, t.Scope.Region, t.Plan.Capability, m.ProviderProfileKey, m.DeploymentID, raw)
		if e != nil {
			return out, e
		}
		var stored []byte
		e = tx.QueryRow(ctx, `SELECT health_json FROM dreamecho_operations.capability_execution_health WHERE tenant_id=$1 AND region=$2 AND capability=$3 AND provider_profile_key=$4 AND deployment_id=$5 FOR UPDATE`, t.Scope.TenantID, t.Scope.Region, t.Plan.Capability, m.ProviderProfileKey, m.DeploymentID).Scan(&stored)
		if e != nil {
			return out, e
		}
		if s.decodeVisual("CapabilityHealthStateV2", stored, &out.Health[i]) != nil {
			return out, domain.ErrImageVideoConflict
		}
	}
	rows, e := tx.Query(ctx, `SELECT d.action,d.attempt_id,d.dispatch_id,d.provider_call_id,d.provider_idempotency_key,d.request_hash,d.plan_hash,d.model_index,d.budget_kind,d.supplier_upper_bound_minor,d.consumed_at,coalesce(o.outcome,'unknown'),coalesce(o.observation_hash,d.request_hash),coalesce(o.observation_json,'{}'),coalesce(d.original_provider_call_id,''),coalesce(d.provider_job_id,''),coalesce(d.poll_sequence,0),coalesce(x.outcome,''),coalesce(x.evidence_hash,''),x.verified_at FROM dreamecho_operations.capability_execution_dispatches d LEFT JOIN dreamecho_operations.capability_execution_observations o USING(tenant_id,principal_id,region,provider_call_id)LEFT JOIN dreamecho_operations.capability_execution_resolutions x USING(tenant_id,principal_id,region,provider_call_id)WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.operation_id=$4 ORDER BY d.consumed_at,d.provider_call_id`, visualOwnerArgs(t.Scope, t.Receipt.OperationID)...)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var a domain.CapabilityAttemptHistory
		var action, outcome, original, job, resolution, exclusionHash string
		var resolvedAt *time.Time
		var raw []byte
		var seq uint32
		if e = rows.Scan(&action, &a.AttemptID, &a.DispatchID, &a.ProviderCallID, &a.ProviderIdempotencyKey, &a.RequestHash, &a.PlanHash, &a.ModelIndex, &a.BudgetKind, &a.UpperBoundMinor, &a.ConsumedAt, &outcome, &a.EvidenceHash, &raw, &original, &job, &seq, &resolution, &exclusionHash, &resolvedAt); e != nil {
			rows.Close()
			return out, e
		}
		var observation domain.CapabilityExecutionObservation
		if string(raw) != "{}" && s.decodeVisual("CapabilityExecutionObservationV2", raw, &observation) != nil {
			rows.Close()
			return out, domain.ErrImageVideoConflict
		}
		a.RecordedAt = observation.RecordedAt
		if a.RecordedAt.IsZero() {
			a.RecordedAt = a.ConsumedAt
		}
		a.Execution = "unknown"
		a.OutputState = "none"
		switch outcome {
		case "pending":
			a.Execution = "complete"
			a.OutputState = "pending"
		case "proposed":
			a.Execution = "complete"
			a.OutputState = "complete"
		case "excluded":
			rows.Close()
			return out, domain.ErrImageVideoUnavailable
		}
		if resolution != "" {
			if (resolution != "not_sent" && resolution != "rejected_not_executed") || resolvedAt == nil || outcome == "pending" || outcome == "proposed" || resolvedAt.Before(a.ConsumedAt) {
				rows.Close()
				return out, domain.ErrCapabilityFallbackUnproven
			}
			a.Execution = resolution
			a.IndependentExclusionHash = exclusionHash
			a.RecordedAt = *resolvedAt
		}
		if action == "generate" {
			out.Generation = append(out.Generation, a)
		} else {
			state := "unknown"
			if outcome == "pending" || outcome == "proposed" {
				state = "observed"
			}
			if resolution != "" {
				state = "excluded"
				a.EvidenceHash = exclusionHash
			}
			out.Polls = append(out.Polls, domain.CapabilityPollHistory{ProviderCallID: a.ProviderCallID, DispatchID: a.DispatchID, ProviderIdempotencyKey: a.ProviderIdempotencyKey, RequestHash: a.RequestHash, OriginalProviderCallID: original, ProviderJobID: job, Sequence: seq, UpperBoundMinor: a.UpperBoundMinor, Execution: state, EvidenceHash: a.EvidenceHash, ConsumedAt: a.ConsumedAt})
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	rows, e = tx.Query(ctx, `SELECT j.job_json,EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches pd JOIN dreamecho_operations.capability_execution_observations po USING(tenant_id,principal_id,region,provider_call_id)WHERE pd.original_provider_call_id=d.provider_call_id AND po.outcome='proposed')FROM dreamecho_operations.capability_execution_provider_jobs j JOIN dreamecho_operations.capability_execution_dispatches d ON(d.tenant_id,d.principal_id,d.region,d.provider_call_id)=(j.tenant_id,j.principal_id,j.region,j.original_provider_call_id)WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.operation_id=$4 ORDER BY d.consumed_at,d.provider_call_id`, visualOwnerArgs(t.Scope, t.Receipt.OperationID)...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var job domain.CapabilityProviderJob
		var terminal bool
		if e = rows.Scan(&raw, &terminal); e != nil {
			return out, e
		}
		if s.decodeVisual("CapabilityProviderJobV2", raw, &job) != nil {
			return out, domain.ErrImageVideoConflict
		}
		job.Terminal = terminal
		out.Jobs = append(out.Jobs, job)
	}
	return out, rows.Err()
}
func (s *ImageVideoExecutionStore) ConsumeExecution(ctx context.Context, d domain.CapabilityExecutionDispatch, h domain.CapabilityHealthState) (bool, error) {
	var inserted bool
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	raw, e := s.encodeVisual("CapabilityHealthStateV2", h)
	if e != nil {
		return false, e
	}
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.capability_execution_consume($1,$2)`, string(d.CanonicalRequestJSON), raw).Scan(&inserted)
	return inserted, e
}
func (s *ImageVideoExecutionStore) ObserveExecution(ctx context.Context, t domain.ImageVideoTask, o domain.CapabilityExecutionObservation) error {
	if o.Outcome == "excluded" {
		return domain.ErrCapabilityFallbackUnproven
	}
	raw, e := s.encodeVisual("CapabilityExecutionObservationV2", o)
	if e != nil {
		return e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.capability_execution_observations(tenant_id,principal_id,region,provider_call_id,outcome,observation_json,observation_hash)VALUES($1,$2,$3,$4,$5,$6,$7)`, visualOwnerArgs(t.Scope, o.ProviderCallID, o.Outcome, raw, domain.PerformancePolicyRawHash([]byte(raw)))...)
	return e
}
func (s *ImageVideoExecutionStore) ResolveExecutionHealth(ctx context.Context, t domain.ImageVideoTask, call string, h domain.CapabilityHealthState) error {
	if !domain.ValidPerformancePolicyID(call, "providercall") {
		return domain.ErrImageVideoInvalid
	}
	raw, e := s.encodeVisual("CapabilityHealthStateV2", h)
	if e != nil {
		return e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.capability_execution_resolve_health($1,$2)`, call, raw)
	return e
}
func (s *ImageVideoExecutionStore) RegisterProviderJob(ctx context.Context, t domain.ImageVideoTask, j domain.CapabilityProviderJob) error {
	raw, e := s.encodeVisual("CapabilityProviderJobV2", j)
	if e != nil {
		return e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.capability_execution_provider_jobs(tenant_id,principal_id,region,original_provider_call_id,provider_job_id,job_json)VALUES($1,$2,$3,$4,$5,$6)`, visualOwnerArgs(t.Scope, j.OriginalProviderCallID, j.ProviderJobID, raw)...)
	return e
}
func (s *ImageVideoExecutionStore) RecordStageIntent(ctx context.Context, t domain.ImageVideoTask, i domain.ImageVideoStageIntent) error {
	if i.State != "pending" {
		return domain.ErrImageVideoInvalid
	}
	raw, e := s.encodeVisual("ImageVideoStageIntentV2", i)
	if e != nil {
		return e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.image_video_execution_stages(tenant_id,principal_id,region,operation_id,provider_call_id,intent_json,state)VALUES($1,$2,$3,$4,$5,$6,'pending')`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, i.ProviderCallID, raw)...)
	return e
}
func (s *ImageVideoExecutionStore) MarkReconciling(ctx context.Context, t domain.ImageVideoTask) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	result, e := tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_jobs j SET state='RECONCILING',task_version=j.task_version+1 FROM dreamecho_commerce.performance_operation_controls c WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.operation_id=$4 AND j.claim_id=$5 AND j.lease_epoch=$6 AND j.state='LEASED' AND (c.tenant_id,c.principal_id,c.region,c.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id) AND c.business_outcome='OPEN' AND c.assigned_service_login::text=session_user::text`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, t.ClaimID, t.LeaseEpoch)...)
	if e != nil {
		return e
	}
	if result.RowsAffected() != 1 {
		return domain.ErrImageVideoConflict
	}
	return nil
}
