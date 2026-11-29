package postgres

import (
	"context"
	"encoding/json"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

var _ ports.LearningQueueRepository = (*Repository)(nil)

func (r *Repository) EnqueueLearning(ctx context.Context, s domain.Scope, c domain.LearningJobCommand) error {
	if r.validator == nil || !domain.ValidLearningJobCommand(c) {
		return domain.ErrInvalid
	}
	g, err := r.LockGovernanceMetadata(ctx, s)
	if err != nil {
		return err
	}
	if !g.LearningEnabled {
		return nil
	}
	if _, err = r.ReadSource(ctx, s, c.CandidateSourceID); err != nil {
		return err
	}
	if _, err = r.ReadSource(ctx, s, c.DeliverySourceID); err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil || len(raw) > 262144 || r.validator.Validate("#/$defs/MemoryLearningJobCommandV1", raw) != nil {
		return domain.ErrInvalid
	}
	fingerprint, err := wire.CanonicalHash(raw)
	if err != nil {
		return domain.ErrInvalid
	}
	tx, _ := platform.Session(ctx)
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.learning_jobs(tenant_id,principal_id,region,instance_id,branch_id,job_id,turn_id,run_id,original_job_id,service_login,world_event_id,candidate_source_id,delivery_source_id,command,command_fingerprint,commit_key,input_fingerprint) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) ON CONFLICT(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) DO NOTHING", args(s, c.JobID, c.TurnID, c.RunID, c.OriginalJobID, c.ServiceLogin, c.WorldEventID, c.CandidateSourceID, c.DeliverySourceID, raw, fingerprint, c.CommitKey, c.InputFingerprint)...)
	if err != nil {
		return storageError(err)
	}
	var existing string
	err = tx.QueryRow(ctx, "SELECT command_fingerprint FROM dreamecho_memory.learning_jobs WHERE "+whereScope+" AND turn_id=$6 AND run_id=$7", args(s, c.TurnID, c.RunID)...).Scan(&existing)
	if err != nil {
		return err
	}
	if existing != fingerprint {
		return domain.ErrConflict
	}
	return nil
}

func (r *Repository) ReadLearningJob(ctx context.Context, s domain.Scope, id string) (domain.LearningJob, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.LearningJob{}, err
	}
	var out domain.LearningJob
	var raw []byte
	var fingerprint string
	err = tx.QueryRow(ctx, "SELECT command,command_fingerprint,state,reason,next_candidate,next_experience,retry_count,coalesce(lease_owner,''),coalesce(claim_id,''),lease_generation,lease_service_version,coalesce(lease_until,'epoch'),created_at,clock_timestamp() FROM dreamecho_memory.learning_jobs WHERE "+whereScope+" AND job_id=$6", args(s, id)...).Scan(&raw, &fingerprint, &out.State, &out.Reason, &out.NextCandidate, &out.NextExperience, &out.RetryCount, &out.LeaseOwner, &out.ClaimID, &out.LeaseGeneration, &out.LeaseServiceVersion, &out.LeaseUntil, &out.CreatedAt, &out.ClockAt)
	if err != nil {
		return out, storageError(err)
	}
	if r.validator == nil || r.validator.Validate("#/$defs/MemoryLearningJobCommandV1", raw) != nil {
		return out, domain.ErrInvalid
	}
	actual, err := wire.CanonicalHash(raw)
	if err != nil || actual != fingerprint {
		return out, domain.ErrConflict
	}
	out.Command, err = domain.DecodeLearningJobCommand(raw)
	if err != nil || out.Command.JobID != id {
		return out, domain.ErrInvalid
	}
	return out, nil
}

func (r *Repository) ClaimLearningJob(ctx context.Context, s domain.Scope, c domain.LearningJobClaim) (domain.LearningJob, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.LearningJob{}, err
	}
	_, err = tx.Exec(ctx, "UPDATE dreamecho_memory.learning_jobs SET state='DEAD_LETTER',reason='attempt_exhausted' WHERE "+whereScope+" AND job_id=$6 AND service_login=$7 AND state='LEASED' AND retry_count>=5 AND lease_until<=clock_timestamp()", args(s, c.JobID, c.ServiceLogin)...)
	if err != nil {
		return domain.LearningJob{}, storageError(err)
	}
	current, err := r.ReadLearningJob(ctx, s, c.JobID)
	if err != nil {
		return domain.LearningJob{}, err
	}
	if current.State == "DEAD_LETTER" {
		return current, nil
	}
	tag, err := tx.Exec(ctx, "UPDATE dreamecho_memory.learning_jobs SET state='LEASED',lease_owner=$8,claim_id=$9,lease_generation=lease_generation+1,lease_service_version=$10,lease_until=clock_timestamp()+$11*interval '1 microsecond',retry_count=retry_count+CASE WHEN state='LEASED' THEN 1 ELSE 0 END WHERE "+whereScope+" AND job_id=$6 AND service_login=$7 AND lease_generation=$12 AND retry_count<5 AND (state='PENDING' OR (state='LEASED' AND lease_until<=clock_timestamp()))", args(s, c.JobID, c.ServiceLogin, c.WorkerID, c.ClaimID, c.ServiceVersion, c.LeaseDuration.Microseconds(), c.ExpectedLeaseGeneration)...)
	if err != nil {
		return domain.LearningJob{}, storageError(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.LearningJob{}, domain.ErrConflict
	}
	return r.ReadLearningJob(ctx, s, c.JobID)
}

func (r *Repository) AdvanceLearningJob(ctx context.Context, s domain.Scope, c domain.LearningJobAdvance) (domain.LearningJob, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.LearningJob{}, err
	}
	tag, err := tx.Exec(ctx, "UPDATE dreamecho_memory.learning_jobs SET state=$12,reason=$13,next_candidate=$14,next_experience=$15,available_at=clock_timestamp() WHERE "+whereScope+" AND job_id=$6 AND service_login=$7 AND lease_owner=$8 AND claim_id=$9 AND lease_generation=$10 AND lease_service_version=$11 AND state='LEASED' AND lease_until>clock_timestamp() AND next_candidate<=$14 AND next_experience<=$15", args(s, c.JobID, c.ServiceLogin, c.WorkerID, c.ClaimID, c.LeaseGeneration, c.ServiceVersion, c.State, c.Reason, c.NextCandidate, c.NextExperience)...)
	if err != nil {
		return domain.LearningJob{}, storageError(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.LearningJob{}, domain.ErrConflict
	}
	return r.ReadLearningJob(ctx, s, c.JobID)
}
