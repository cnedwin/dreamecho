package postgres

import (
	"context"
	"regexp"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.WorkerStore = (*Store)(nil)
var workerLoginPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,62}$`)

// Provisioning is explicit. This does not create a database login or grant it
// membership in Core; production assignments belong to controlled provisioning.
func (s *Store) InitializeDevelopmentWorkerService(ctx context.Context, login, region string, explicitDevelopment bool) error {
	if !explicitDevelopment || !workerLoginPattern.MatchString(login) || len(region) < 1 || len(region) > 64 {
		return domain.ErrInvalid
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_operations.worker_services(service_login,region) VALUES($1,$2) ON CONFLICT DO NOTHING`, login, region)
	if err != nil {
		return err
	}
	var active bool
	err = tx.QueryRow(ctx, `SELECT active FROM dreamecho_operations.worker_services WHERE service_login=$1 AND region=$2`, login, region).Scan(&active)
	if err != nil {
		return missing(err)
	}
	if !active {
		return domain.ErrConflict
	}
	return nil
}

func (s *Store) AssignJob(ctx context.Context, scope domain.Scope, id domain.Identity, jobID, login string, authorizationVersion uint64) error {
	if !workerLoginPattern.MatchString(login) || authorizationVersion == 0 || authorizationVersion > 9007199254740991 {
		return domain.ErrInvalid
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `UPDATE dreamecho_operations.jobs j SET worker_service_login=$9,accepted_authorization_version=$10 WHERE `+jobIdentityWhere+` AND EXISTS(SELECT 1 FROM dreamecho_operations.resource_locators l WHERE l.tenant_id=j.tenant_id AND l.principal_id=j.principal_id AND l.region=j.region AND l.instance_id=j.instance_id AND l.branch_id=j.branch_id AND l.turn_id=j.turn_id AND l.run_id=j.run_id AND l.resource_kind='RUN' AND l.commit_key=$11 AND l.input_fingerprint=$12) AND (worker_service_login IS NULL OR (worker_service_login=$9 AND accepted_authorization_version=$10))`, args(scope, id.TurnID, id.RunID, jobID, login, authorizationVersion, id.CommitKey, id.InputFingerprint)...)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	return nil
}

const jobIdentityWhere = `j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.instance_id=$4 AND j.branch_id=$5 AND j.turn_id=$6 AND j.run_id=$7 AND j.job_id=$8`
const jobSelect = `SELECT j.job_id,j.turn_id,j.run_id,l.commit_key,l.input_fingerprint,coalesce(j.worker_service_login,''),j.state,j.execution_fence,j.lease_generation,j.retry_count,j.retry_limit,l.accepted_session_epoch,j.accepted_authorization_version,coalesce(j.lease_owner,''),coalesce(j.claim_id,''),coalesce(j.lease_until,'epoch'::timestamptz),j.available_at,j.deadline_at,coalesce(j.last_error_code,''),clock_timestamp(),
 EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_authorizations d WHERE d.tenant_id=j.tenant_id AND d.principal_id=j.principal_id AND d.region=j.region AND d.instance_id=j.instance_id AND d.branch_id=j.branch_id AND d.turn_id=j.turn_id AND d.run_id=j.run_id AND (d.consumed_at IS NOT NULL OR d.status IN ('SENT','UNKNOWN'))),
 EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_authorizations d WHERE d.tenant_id=j.tenant_id AND d.principal_id=j.principal_id AND d.region=j.region AND d.instance_id=j.instance_id AND d.branch_id=j.branch_id AND d.turn_id=j.turn_id AND d.run_id=j.run_id AND d.status='UNKNOWN'),
 EXISTS(SELECT 1 FROM dreamecho_interaction.prepared_commits p WHERE p.tenant_id=j.tenant_id AND p.principal_id=j.principal_id AND p.region=j.region AND p.instance_id=j.instance_id AND p.branch_id=j.branch_id AND p.turn_id=j.turn_id AND p.run_id=j.run_id),
 EXISTS(SELECT 1 FROM dreamecho_memory.lineage_plans p WHERE p.tenant_id=j.tenant_id AND p.principal_id=j.principal_id AND p.region=j.region AND p.instance_id=j.instance_id AND p.branch_id=j.branch_id AND p.turn_id=j.turn_id AND p.run_id=j.run_id AND p.state='ACTIVE'),
 EXISTS(SELECT 1 FROM dreamecho_operations.worker_services w WHERE w.service_login=j.worker_service_login AND w.region=j.region AND w.active),
 coalesce((SELECT authorization_version FROM dreamecho_operations.worker_services w WHERE w.service_login=j.worker_service_login AND w.region=j.region),0),j.lease_service_version
 FROM dreamecho_operations.jobs j JOIN dreamecho_operations.resource_locators l ON l.tenant_id=j.tenant_id AND l.principal_id=j.principal_id AND l.region=j.region AND l.instance_id=j.instance_id AND l.branch_id=j.branch_id AND l.turn_id=j.turn_id AND l.run_id=j.run_id AND l.resource_kind='RUN' WHERE ` + jobIdentityWhere + ` AND l.commit_key=$9 AND l.input_fingerprint=$10`

func (s *Store) readJob(ctx context.Context, scope domain.Scope, id domain.Identity, jobID string, lock bool) (domain.WorkerJob, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.WorkerJob{}, err
	}
	query := jobSelect
	if lock {
		query += ` FOR UPDATE OF j`
	}
	out := domain.WorkerJob{WorkerLocator: domain.WorkerLocator{Scope: scope}}
	err = tx.QueryRow(ctx, query, args(scope, id.TurnID, id.RunID, jobID, id.CommitKey, id.InputFingerprint)...).Scan(&out.JobID, &out.Identity.TurnID, &out.Identity.RunID, &out.Identity.CommitKey, &out.Identity.InputFingerprint, &out.ServiceLogin, &out.State, &out.Fence, &out.LeaseGeneration, &out.RetryCount, &out.RetryLimit, &out.AcceptedSessionEpoch, &out.AcceptedAuthorizationVersion, &out.LeaseOwner, &out.ClaimID, &out.LeaseUntil, &out.AvailableAt, &out.DeadlineAt, &out.LastErrorCode, &out.ClockAt, &out.HasConsumedDispatch, &out.HasUnknownDispatch, &out.HasPrepared, &out.HasActiveLineage, &out.ServiceActive, &out.CurrentServiceVersion, &out.LeaseServiceVersion)
	if err == nil && lock && out.ServiceLogin != "" {
		// Hold current service revocation through the protected phase COMMIT,
		// after the shared authority/branch/turn/job barrier, never before it.
		err = tx.QueryRow(ctx, `SELECT active,authorization_version FROM dreamecho_operations.worker_services WHERE service_login=$1 AND region=$2 FOR SHARE`, out.ServiceLogin, scope.Region).Scan(&out.ServiceActive, &out.CurrentServiceVersion)
	}
	if err == nil && lock {
		// SELECT target expressions can be evaluated before a row lock wait.
		// Lease/deadline admission must use the clock after the complete barrier.
		err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&out.ClockAt)
	}
	return out, missing(err)
}
func (s *Store) GetJob(ctx context.Context, scope domain.Scope, id domain.Identity, jobID string) (domain.WorkerJob, error) {
	return s.readJob(ctx, scope, id, jobID, false)
}
func (s *Store) LockJob(ctx context.Context, scope domain.Scope, id domain.Identity, jobID string) (domain.WorkerJob, error) {
	return s.readJob(ctx, scope, id, jobID, true)
}

func validWorkerDuration(duration time.Duration) bool {
	return duration >= time.Second && duration <= 90*time.Second && duration%time.Microsecond == 0
}
func (s *Store) ClaimJob(ctx context.Context, scope domain.Scope, c domain.WorkerClaim) (domain.WorkerJob, error) {
	if !validWorkerDuration(c.LeaseDuration) || !workerLoginPattern.MatchString(c.ServiceLogin) {
		return domain.WorkerJob{}, domain.ErrInvalid
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.WorkerJob{}, err
	}
	result, err := tx.Exec(ctx, `UPDATE dreamecho_operations.jobs j SET state='LEASED',lease_owner=$9,claim_id=$10,lease_generation=lease_generation+1,lease_service_version=(SELECT authorization_version FROM dreamecho_operations.worker_services w WHERE w.service_login=j.worker_service_login AND w.region=j.region AND w.active),lease_until=least(deadline_at,clock_timestamp()+$11*interval '1 microsecond'),execution_fence=$12,retry_count=retry_count+CASE WHEN lease_generation=0 THEN 0 ELSE 1 END WHERE `+jobIdentityWhere+` AND worker_service_login=$13 AND lease_generation=$14 AND execution_fence=$15 AND (state='PENDING' OR (state='LEASED' AND lease_until<=clock_timestamp())) AND EXISTS(SELECT 1 FROM dreamecho_operations.resource_locators l WHERE l.tenant_id=j.tenant_id AND l.principal_id=j.principal_id AND l.region=j.region AND l.instance_id=j.instance_id AND l.branch_id=j.branch_id AND l.turn_id=j.turn_id AND l.run_id=j.run_id AND l.resource_kind='RUN' AND l.commit_key=$16 AND l.input_fingerprint=$17)`, args(scope, c.Identity.TurnID, c.Identity.RunID, c.JobID, c.WorkerID, c.ClaimID, c.LeaseDuration.Microseconds(), c.NewFence, c.ServiceLogin, c.ExpectedLeaseGeneration, c.ExpectedFence, c.Identity.CommitKey, c.Identity.InputFingerprint)...)
	if err != nil {
		return domain.WorkerJob{}, err
	}
	if result.RowsAffected() != 1 {
		return domain.WorkerJob{}, domain.ErrConflict
	}
	return s.GetJob(ctx, scope, c.Identity, c.JobID)
}

const leaseMatchWhere = jobIdentityWhere + ` AND worker_service_login=$9 AND coalesce(lease_owner,'')=$10 AND coalesce(claim_id,'')=$11 AND execution_fence=$12 AND lease_generation=$13 AND EXISTS(SELECT 1 FROM dreamecho_operations.resource_locators l WHERE l.tenant_id=j.tenant_id AND l.principal_id=j.principal_id AND l.region=j.region AND l.instance_id=j.instance_id AND l.branch_id=j.branch_id AND l.turn_id=j.turn_id AND l.run_id=j.run_id AND l.resource_kind='RUN' AND l.commit_key=$14 AND l.input_fingerprint=$15) AND lease_service_version=$16`

func leaseArgs(scope domain.Scope, m domain.WorkerLeaseMatch, extra ...any) []any {
	return args(scope, append([]any{m.Identity.TurnID, m.Identity.RunID, m.JobID, m.ServiceLogin, m.WorkerID, m.ClaimID, m.Fence, m.LeaseGeneration, m.Identity.CommitKey, m.Identity.InputFingerprint, m.LeaseServiceVersion}, extra...)...)
}
func (s *Store) RenewJob(ctx context.Context, scope domain.Scope, c domain.WorkerRenew) (domain.WorkerJob, error) {
	if !validWorkerDuration(c.LeaseDuration) {
		return domain.WorkerJob{}, domain.ErrInvalid
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.WorkerJob{}, err
	}
	result, err := tx.Exec(ctx, `UPDATE dreamecho_operations.jobs j SET lease_until=least(deadline_at,greatest(lease_until,clock_timestamp()+$17*interval '1 microsecond')) WHERE `+leaseMatchWhere+` AND state='LEASED' AND lease_until>clock_timestamp() AND deadline_at>clock_timestamp() AND EXISTS(SELECT 1 FROM dreamecho_operations.worker_services w WHERE w.service_login=j.worker_service_login AND w.region=j.region AND w.active AND w.authorization_version=j.lease_service_version)`, leaseArgs(scope, c.Match, c.LeaseDuration.Microseconds())...)
	if err != nil {
		return domain.WorkerJob{}, err
	}
	if result.RowsAffected() != 1 {
		return domain.WorkerJob{}, domain.ErrConflict
	}
	return s.GetJob(ctx, scope, c.Match.Identity, c.Match.JobID)
}
func (s *Store) markWorkerJob(ctx context.Context, scope domain.Scope, m domain.WorkerLeaseMatch, state, code string) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `UPDATE dreamecho_operations.jobs j SET state=$17,last_error_code=$18 WHERE `+leaseMatchWhere+` AND state NOT IN ('DEAD_LETTER')`, leaseArgs(scope, m, state, code)...)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (s *Store) MarkJobReconciling(ctx context.Context, scope domain.Scope, m domain.WorkerLeaseMatch, code string) error {
	return s.markWorkerJob(ctx, scope, m, "RECONCILING", code)
}
func (s *Store) MarkJobDeadLetter(ctx context.Context, scope domain.Scope, m domain.WorkerLeaseMatch, code string) error {
	return s.markWorkerJob(ctx, scope, m, "DEAD_LETTER", code)
}
