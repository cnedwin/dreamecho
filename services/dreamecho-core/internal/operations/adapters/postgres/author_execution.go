package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
)

type AuthorExecutionStore struct{}

func NewAuthorExecutionStore() *AuthorExecutionStore { return &AuthorExecutionStore{} }

var _ ports.AuthorExecutionStore = (*AuthorExecutionStore)(nil)

func authorExecutionRawHash(raw []byte) string {
	h := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(h[:])
}
func authorExecutionOwnerHash(s domain.Scope) string {
	raw, _ := json.Marshal(map[string]string{"tenantId": s.TenantID, "principalId": s.PrincipalID, "region": s.Region})
	raw, _ = jsoncanonicalizer.Transform(raw)
	return authorExecutionRawHash(raw)
}

// Initialization is deliberately explicit and runs through the execution
// connection. Registry history cannot be changed into a different recipe.
func (s *AuthorExecutionStore) InitializeDevelopmentAuthorExecutionService(ctx context.Context, v domain.AuthorExecutionServiceRegistration, explicitDevelopment bool) error {
	if !explicitDevelopment || domain.ValidateAuthorExecutionService(v) != nil {
		return domain.ErrAuthorExecutionInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	canonical, e := jsoncanonicalizer.Transform(v.CanonicalConfigurationJSON)
	if e != nil || string(canonical) != string(v.CanonicalConfigurationJSON) {
		return domain.ErrAuthorExecutionInvalid
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.author_execution_services(region,service_key,service_version,authorization_version,execution_login,discovery_login,worker_id,writer_id,authority_identity_hash,active,is_current,execution_kind,handler_key,handler_version,recipe_version,configuration_hash,configuration_json,capabilities,offer_keys)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)ON CONFLICT(region,service_key,service_version)DO NOTHING`, v.Region, v.ServiceKey, v.Version, v.AuthorizationVersion, v.ExecutionLogin, v.DiscoveryLogin, v.WorkerID, v.WriterID, v.AuthorityIdentityHash, v.Active, v.IsCurrent, v.ExecutionKind, v.HandlerKey, v.HandlerVersion, v.RecipeVersion, v.ConfigurationHash, string(canonical), v.Capabilities, v.OfferKeys)
	if e != nil {
		return e
	}
	stored, e := s.ReadService(ctx, v.ServiceKey, v.Region, v.Version)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(stored)
	b, _ := json.Marshal(v)
	if string(a) != string(b) || string(stored.CanonicalConfigurationJSON) != string(v.CanonicalConfigurationJSON) {
		return domain.ErrAuthorExecutionConflict
	}
	return nil
}
func authorExecutionMissing(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.ErrAuthorExecutionUnavailable
	}
	return e
}
func (s *AuthorExecutionStore) ReadService(ctx context.Context, key, region string, version uint64) (domain.AuthorExecutionServiceRegistration, error) {
	var v domain.AuthorExecutionServiceRegistration
	tx, e := platform.Session(ctx)
	if e != nil {
		return v, e
	}
	var raw string
	e = tx.QueryRow(ctx, `SELECT service_key,region,execution_login::text,discovery_login::text,worker_id,writer_id,authority_identity_hash,service_version,authorization_version,is_current,active,execution_kind,handler_key,handler_version,recipe_version,configuration_hash,configuration_json,capabilities,offer_keys FROM dreamecho_operations.author_execution_services WHERE service_key=$1 AND region=$2 AND(($3::bigint=0 AND is_current)OR service_version=$3)`, key, region, version).Scan(&v.ServiceKey, &v.Region, &v.ExecutionLogin, &v.DiscoveryLogin, &v.WorkerID, &v.WriterID, &v.AuthorityIdentityHash, &v.Version, &v.AuthorizationVersion, &v.IsCurrent, &v.Active, &v.ExecutionKind, &v.HandlerKey, &v.HandlerVersion, &v.RecipeVersion, &v.ConfigurationHash, &raw, &v.Capabilities, &v.OfferKeys)
	v.CanonicalConfigurationJSON = []byte(raw)
	return v, authorExecutionMissing(e)
}
func (s *AuthorExecutionStore) ReadInfrastructure(ctx context.Context, scope domain.Scope) (domain.AuthorExecutionInfrastructure, error) {
	var v domain.AuthorExecutionInfrastructure
	tx, e := platform.Session(ctx)
	if e != nil {
		return v, e
	}
	e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_content.generation_sources')IS NOT NULL AND to_regprocedure('dreamecho_content.check_generation_source_access(text,text,text,text,bigint,jsonb)')IS NOT NULL,to_regclass('dreamecho_commerce.performance_operation_controls')IS NOT NULL,to_regclass('dreamecho_operations.author_execution_exclusions')IS NOT NULL,to_regclass('dreamecho_commerce.performance_quota_buckets')IS NOT NULL,to_regclass('dreamecho_commerce.account_money_reservations')IS NOT NULL,to_regclass('dreamecho_operations.author_execution_tasks')IS NOT NULL AND to_regprocedure('dreamecho_operations.require_author_execution_claim(text,text,text,text)')IS NOT NULL`).Scan(&v.ContentGovernance, &v.OperationControl, &v.NegativeRecovery, &v.QuotaBackend, &v.Funding, &v.Execution)
	return v, e
}
func (s *AuthorExecutionStore) ReadClock(ctx context.Context) (time.Time, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	var t time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&t)
	return t, e
}
func authorExecutionArgs(v domain.AuthorExecutionLocator, more ...any) []any {
	return append([]any{v.Scope.TenantID, v.Scope.PrincipalID, v.Scope.Region, v.TaskID, v.OperationID}, more...)
}
func bindAuthorExecutionWrite(ctx context.Context, l domain.AuthorExecutionLocator) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT set_config('dreamecho.author_execution.operation_id',$1,true)`, l.OperationID)
	return e
}

const authorTaskWhere = `j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.task_id=$4 AND j.operation_id=$5`
const authorTaskSelect = `SELECT j.admission_hash,j.admission_request_fingerprint,j.task_hash,j.context_hash,j.context_canonical_bytes,j.service_key,j.service_version,j.lease_service_authorization_version,s.authorization_version,s.active,j.configuration_hash,j.handler_version,j.recipe_version,j.context_recipe_json,j.configuration_json,j.worker_id,j.assignment_id,j.writer_id,j.assigned_service_login::text,j.writer_evidence_hash,j.authority_generation,j.authority_identity_hash,j.state,j.task_version,coalesce(j.runner_id,''),coalesce(j.claim_id,''),j.lease_epoch,coalesce(j.lease_until,'epoch'::timestamptz),j.available_at,j.deadline_at,clock_timestamp(),c.control_version,c.fence,c.execution_evidence_json IS NOT NULL,c.status='reconciling',c.prepared_source_id IS NOT NULL,j.local_authorization_hash,j.local_completion_hash,j.terminal_hash FROM dreamecho_operations.author_execution_tasks j JOIN dreamecho_operations.author_execution_services s ON s.region=j.region AND s.service_key=j.service_key AND s.service_version=j.service_version JOIN dreamecho_commerce.performance_operation_controls c ON c.tenant_id=j.tenant_id AND c.principal_id=j.principal_id AND c.region=j.region AND c.operation_id=j.operation_id WHERE `

func (s *AuthorExecutionStore) readTask(ctx context.Context, l domain.AuthorExecutionLocator, lock bool) (domain.AuthorExecutionTask, error) {
	v := domain.AuthorExecutionTask{AuthorExecutionLocator: l}
	if domain.ValidateAuthorExecutionLocator(l) != nil {
		return v, domain.ErrAuthorExecutionInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return v, e
	}
	if lock {
		if _, e = tx.Exec(ctx, `SELECT dreamecho_operations.require_author_execution_identity($1,$2,$3,$4)`, l.Scope.TenantID, l.Scope.PrincipalID, l.Scope.Region, l.OperationID); e != nil {
			return v, e
		}
	}
	// The real operation barrier precedes the queue row, including cancellation.
	// Content-reading callers acquire their governance prefix before this method.
	if lock {
		if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_operation_funding($1,$2,$3,$4)`, l.Scope.TenantID, l.Scope.PrincipalID, l.Scope.Region, l.OperationID); e != nil {
			return v, e
		}
	}
	query := authorTaskSelect + authorTaskWhere
	if lock {
		query += " FOR UPDATE OF j"
	}
	var recipe, config string
	e = tx.QueryRow(ctx, query, authorExecutionArgs(l)...).Scan(&v.AdmissionHash, &v.AdmissionRequestFingerprint, &v.TaskHash, &v.ContextHash, &v.ContextCanonicalBytes, &v.ServiceKey, &v.ServiceVersion, &v.LeaseServiceAuthorizationVersion, &v.CurrentServiceAuthorizationVersion, &v.ServiceActive, &v.ConfigurationHash, &v.HandlerVersion, &v.RecipeVersion, &recipe, &config, &v.WorkerID, &v.AssignmentID, &v.WriterID, &v.AssignedServiceLogin, &v.WriterEvidenceHash, &v.AuthorityGeneration, &v.AuthorityIdentityHash, &v.State, &v.TaskVersion, &v.RunnerID, &v.ClaimID, &v.LeaseEpoch, &v.LeaseUntil, &v.AvailableAt, &v.DeadlineAt, &v.ClockAt, &v.ControlVersion, &v.Fence, &v.HasConsumedDispatch, &v.HasUnknownDispatch, &v.HasPrepared, &v.LocalAuthorizationHash, &v.LocalCompletionHash, &v.TerminalHash)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.AuthorExecutionTask{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	if !lock {
		if _, e = tx.Exec(ctx, `SELECT dreamecho_operations.require_author_execution_identity($1,$2,$3,$4)`, l.Scope.TenantID, l.Scope.PrincipalID, l.Scope.Region, l.OperationID); e != nil {
			return domain.AuthorExecutionTask{}, e
		}
	}
	v.CanonicalContextRecipeJSON = []byte(recipe)
	v.CanonicalConfigurationJSON = []byte(config)
	if v.LeaseEpoch == 0 {
		v.LeaseUntil = time.Time{}
	}
	return v, nil
}
func (s *AuthorExecutionStore) ReadTask(ctx context.Context, l domain.AuthorExecutionLocator) (domain.AuthorExecutionTask, error) {
	return s.readTask(ctx, l, false)
}
func (s *AuthorExecutionStore) LockTask(ctx context.Context, l domain.AuthorExecutionLocator) (domain.AuthorExecutionTask, error) {
	return s.readTask(ctx, l, true)
}
func (s *AuthorExecutionStore) LocateTask(ctx context.Context, scope domain.Scope, op string) (domain.AuthorExecutionLocator, error) {
	v := domain.AuthorExecutionLocator{Scope: scope, OperationID: op}
	tx, e := platform.Session(ctx)
	if e != nil {
		return v, e
	}
	e = tx.QueryRow(ctx, `SELECT task_id FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`, scope.TenantID, scope.PrincipalID, scope.Region, op).Scan(&v.TaskID)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.AuthorExecutionLocator{}, domain.ErrNotFound
	}
	return v, e
}
func (s *AuthorExecutionStore) AppendTask(ctx context.Context, p domain.AuthorExecutionPendingTask) (domain.AuthorExecutionTask, error) {
	v := p.Task
	if domain.ValidateAuthorExecutionLocator(v.AuthorExecutionLocator) != nil || domain.ValidateAuthorExecutionContextBytes(v.ContextCanonicalBytes) != nil {
		return v, domain.ErrAuthorExecutionInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return v, e
	}
	if e = bindAuthorExecutionWrite(ctx, v.AuthorExecutionLocator); e != nil {
		return v, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.author_execution_tasks(tenant_id,principal_id,region,task_id,operation_id,admission_hash,admission_request_fingerprint,task_hash,context_hash,context_canonical_bytes,service_key,service_version,configuration_hash,handler_version,recipe_version,context_recipe_json,configuration_json,worker_id,assignment_id,writer_id,assigned_service_login,writer_evidence_hash,authority_generation,authority_identity_hash,state,task_version,lease_epoch,lease_service_authorization_version,available_at,deadline_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,'PENDING',1,0,0,$25,$26)`, authorExecutionArgs(v.AuthorExecutionLocator, v.AdmissionHash, v.AdmissionRequestFingerprint, v.TaskHash, v.ContextHash, v.ContextCanonicalBytes, v.ServiceKey, v.ServiceVersion, v.ConfigurationHash, v.HandlerVersion, v.RecipeVersion, string(v.CanonicalContextRecipeJSON), string(v.CanonicalConfigurationJSON), v.WorkerID, v.AssignmentID, v.WriterID, v.AssignedServiceLogin, v.WriterEvidenceHash, v.AuthorityGeneration, v.AuthorityIdentityHash, v.AvailableAt, v.DeadlineAt)...)
	if e != nil {
		return v, e
	}
	return s.ReadTask(ctx, v.AuthorExecutionLocator)
}
func (s *AuthorExecutionStore) ClaimTask(ctx context.Context, c domain.AuthorExecutionClaim) (domain.AuthorExecutionTask, error) {
	if c.LeaseDuration < time.Second || c.LeaseDuration > 90*time.Second {
		return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	if e = bindAuthorExecutionWrite(ctx, c.AuthorExecutionLocator); e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	if c.ExpectedLeaseEpoch == 0 && c.ExclusionID != nil {
		return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionInvalid
	}
	if c.ExpectedLeaseEpoch > 0 {
		if c.ExclusionID == nil {
			return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionConflict
		}
		var exact bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND task_id=$4 AND operation_id=$5 AND exclusion_id=$6 AND exclusion_kind='CLAIM_HANDOFF' AND task_version=$7 AND lease_epoch=$8 AND next_claim_id=$9 AND next_runner_id=$10 AND next_lease_epoch=$8+1 AND creation_xid=pg_current_xact_id())`, authorExecutionArgs(c.AuthorExecutionLocator, *c.ExclusionID, c.ExpectedTaskVersion, c.ExpectedLeaseEpoch, c.ClaimID, c.RunnerID)...).Scan(&exact)
		if e != nil {
			return domain.AuthorExecutionTask{}, e
		}
		if !exact {
			return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionConflict
		}
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_tasks j SET state='LEASED',task_version=task_version+1,runner_id=$6,claim_id=$7,lease_epoch=lease_epoch+1,lease_service_authorization_version=s.authorization_version,lease_until=least(j.deadline_at,clock_timestamp()+$8*interval '1 microsecond')FROM dreamecho_operations.author_execution_services s WHERE `+authorTaskWhere+` AND j.task_version=$9 AND j.lease_epoch=$10 AND j.service_key=$11 AND j.service_version=$12 AND s.region=j.region AND s.service_key=j.service_key AND s.service_version=j.service_version AND s.active AND s.execution_login::text=session_user::text`, authorExecutionArgs(c.AuthorExecutionLocator, c.RunnerID, c.ClaimID, c.LeaseDuration.Microseconds(), c.ExpectedTaskVersion, c.ExpectedLeaseEpoch, c.ServiceKey, c.ServiceVersion)...)
	if e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	if tag.RowsAffected() != 1 {
		return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionConflict
	}
	return s.ReadTask(ctx, c.AuthorExecutionLocator)
}
func authorLeaseMap(l domain.AuthorExecutionLease) map[string]any {
	return map[string]any{"taskId": l.TaskID, "operationId": l.OperationID, "serviceKey": l.ServiceKey, "serviceVersion": l.ServiceVersion, "serviceAuthorizationVersion": l.ServiceAuthorizationVersion, "runnerId": l.RunnerID, "claimId": l.ClaimID, "leaseEpoch": l.LeaseEpoch, "taskVersion": l.TaskVersion, "leaseUntil": l.LeaseUntil.UTC().Format(time.RFC3339Nano), "authorityGeneration": l.AuthorityGeneration, "authorityIdentityHash": l.AuthorityIdentityHash}
}
func (s *AuthorExecutionStore) BindClaim(ctx context.Context, l domain.AuthorExecutionLease) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	raw, e := json.Marshal(authorLeaseMap(l))
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `SELECT set_config('dreamecho.author_execution.claim',$1,true)`, string(raw)); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.require_author_execution_claim($1,$2,$3,$4)`, l.Scope.TenantID, l.Scope.PrincipalID, l.Scope.Region, l.OperationID)
	return e
}
func (s *AuthorExecutionStore) RenewTask(ctx context.Context, r domain.AuthorExecutionRenew) (domain.AuthorExecutionTask, error) {
	if r.LeaseDuration < time.Second || r.LeaseDuration > 90*time.Second {
		return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionInvalid
	}
	if e := s.BindClaim(ctx, r.Lease); e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	if e := bindAuthorExecutionWrite(ctx, r.Lease.AuthorExecutionLocator); e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	tx, _ := platform.Session(ctx)
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_tasks j SET task_version=task_version+1,lease_until=least(deadline_at,clock_timestamp()+$6*interval '1 microsecond')WHERE `+authorTaskWhere, authorExecutionArgs(r.Lease.AuthorExecutionLocator, r.LeaseDuration.Microseconds())...)
	if e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	if tag.RowsAffected() != 1 {
		return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionConflict
	}
	return s.ReadTask(ctx, r.Lease.AuthorExecutionLocator)
}
func (s *AuthorExecutionStore) AppendLocalEvent(ctx context.Context, e domain.AuthorExecutionLocalEvent) error {
	if err := s.BindClaim(ctx, e.Lease); err != nil {
		return err
	}
	tx, _ := platform.Session(ctx)
	_, err := tx.Exec(ctx, `INSERT INTO dreamecho_operations.author_execution_events(tenant_id,principal_id,region,task_id,operation_id,event_id,event_kind,binding_hash,context_hash,context_canonical_bytes,claim_id,lease_epoch,result_hash,terminal_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, authorExecutionArgs(e.Lease.AuthorExecutionLocator, e.EventID, e.Kind, e.BindingHash, e.ContextHash, e.ContextCanonicalBytes, e.Lease.ClaimID, e.Lease.LeaseEpoch, e.ResultHash, e.TerminalHash)...)
	return err
}
func (s *AuthorExecutionStore) ExcludeUndispatched(ctx context.Context, r domain.AuthorExecutionExclusionRequest) (domain.AuthorExecutionExclusion, error) {
	var out domain.AuthorExecutionExclusion
	v, e := s.LockTask(ctx, r.AuthorExecutionLocator)
	if e != nil {
		return out, e
	}
	if v.TaskVersion != r.ExpectedTaskVersion || v.LeaseEpoch != r.ExpectedLeaseEpoch || v.ClaimID != r.ExpectedClaimID || v.RunnerID != r.ExpectedRunnerID || v.AuthorityGeneration != r.AuthorityGeneration || v.AuthorityIdentityHash != r.AuthorityIdentityHash || v.WriterEvidenceHash != r.WriterEvidenceHash {
		return out, domain.ErrAuthorExecutionConflict
	}
	raw, e := json.Marshal(map[string]any{"kind": "dreamecho.author_execution.zero_send_exclusion.v1", "exclusionKind": r.Kind, "ownerScopeHash": authorExecutionOwnerHash(v.Scope), "taskId": v.TaskID, "operationId": v.OperationID, "admissionHash": v.AdmissionHash, "exclusionId": r.ExclusionID, "reason": r.Reason, "taskVersion": v.TaskVersion, "leaseEpoch": v.LeaseEpoch, "claimId": v.ClaimID, "runnerId": v.RunnerID, "nextClaimId": r.NextClaimID, "nextRunnerId": r.NextRunnerID, "nextLeaseEpoch": r.NextLeaseEpoch, "authorityGeneration": v.AuthorityGeneration, "authorityIdentityHash": v.AuthorityIdentityHash, "writerEvidenceHash": v.WriterEvidenceHash})
	if e != nil {
		return out, e
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil {
		return out, e
	}
	hash := authorExecutionRawHash(raw)
	tx, _ := platform.Session(ctx)
	var nextClaim, nextRunner, nextEpoch any
	if r.Kind == "CLAIM_HANDOFF" {
		nextClaim, nextRunner, nextEpoch = r.NextClaimID, r.NextRunnerID, r.NextLeaseEpoch
	}
	e = tx.QueryRow(ctx, `INSERT INTO dreamecho_operations.author_execution_exclusions(tenant_id,principal_id,region,task_id,operation_id,exclusion_id,exclusion_kind,reason,task_version,lease_epoch,evidence_json,evidence_hash,next_claim_id,next_runner_id,next_lease_epoch)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)RETURNING occurred_at`, authorExecutionArgs(v.AuthorExecutionLocator, r.ExclusionID, r.Kind, r.Reason, v.TaskVersion, v.LeaseEpoch, string(raw), hash, nextClaim, nextRunner, nextEpoch)...).Scan(&out.OccurredAt)
	out.Task = v
	out.Kind = r.Kind
	out.ExclusionID = r.ExclusionID
	out.Reason = r.Reason
	out.EvidenceHash = hash
	out.CanonicalEvidenceJSON = raw
	return out, e
}
func (s *AuthorExecutionStore) FinishTask(ctx context.Context, c domain.AuthorExecutionCompletion) (domain.AuthorExecutionTask, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	if c.Lease != nil {
		if e = s.BindClaim(ctx, *c.Lease); e != nil {
			return domain.AuthorExecutionTask{}, e
		}
	}
	if e = bindAuthorExecutionWrite(ctx, c.AuthorExecutionLocator); e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	if c.Lease != nil {
		if c.ExclusionID != nil || c.LocalAuthorizationHash == nil || c.LocalCompletionHash == nil {
			return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionInvalid
		}
	} else {
		if c.ExclusionID == nil || c.LocalAuthorizationHash != nil || c.LocalCompletionHash != nil {
			return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionInvalid
		}
		var exact bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND task_id=$4 AND operation_id=$5 AND exclusion_id=$6 AND exclusion_kind='TERMINAL_NEGATIVE' AND creation_xid=pg_current_xact_id())`, authorExecutionArgs(c.AuthorExecutionLocator, *c.ExclusionID)...).Scan(&exact)
		if e != nil {
			return domain.AuthorExecutionTask{}, e
		}
		if !exact {
			return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionConflict
		}
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_tasks j SET state='DONE',task_version=task_version+1,terminal_hash=$6,local_authorization_hash=$7,local_completion_hash=$8 WHERE `+authorTaskWhere+` AND task_version=$9`, authorExecutionArgs(c.AuthorExecutionLocator, c.TerminalHash, c.LocalAuthorizationHash, c.LocalCompletionHash, c.ExpectedTaskVersion)...)
	if e != nil {
		return domain.AuthorExecutionTask{}, e
	}
	if tag.RowsAffected() != 1 {
		return domain.AuthorExecutionTask{}, domain.ErrAuthorExecutionConflict
	}
	return s.ReadTask(ctx, c.AuthorExecutionLocator)
}
