package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
)

type UnitOfWork struct{ manager *platform.Manager }

func NewUnitOfWork(m *platform.Manager) *UnitOfWork { return &UnitOfWork{m} }
func (u *UnitOfWork) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	if u == nil || u.manager == nil {
		return domain.KnownNotCommitted, domain.ErrInvalid
	}
	k, e := u.manager.Within(ctx, platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}, fn)
	return domain.Knowledge(k), e
}

type Store struct{}

func NewStore() *Store { return &Store{} }

var _ ports.Store = (*Store)(nil)

const where = "tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5"
const identityWhere = where + " AND turn_id=$6 AND run_id=$7"
const columns = "tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id"

func args(s domain.Scope, extra ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID}, extra...)
}
func missing(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return e
}
func PrimaryAttachment(ctx context.Context) (domain.Attachment, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.Attachment{}, e
	}
	var a domain.Attachment
	e = tx.QueryRow(ctx, "SELECT current_database(),oid,pg_postmaster_start_time(),pg_is_in_recovery() FROM pg_catalog.pg_database WHERE datname=current_database()").Scan(&a.DatabaseName, &a.DatabaseOID, &a.PostmasterStartedAt, &a.InRecovery)
	return a, e
}
func (s *Store) Authority(ctx context.Context, v domain.Scope, lock bool) (domain.Authority, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.Authority{}, e
	}
	var a domain.Authority
	query := `SELECT generation,cluster_identity,database_identity,writer_identity,continuity_class,coalesce(proof_hash,''),coalesce(history_scope_hash,''),coalesce(dispatch_budget_scope_hash,''),coalesce(proof_expires_at,'epoch'::timestamptz),old_writer_fenced,ready FROM dreamecho_operations.authority_continuity WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 ORDER BY generation DESC LIMIT 1`
	if lock {
		query += " FOR SHARE"
	}
	e = tx.QueryRow(ctx, query, v.TenantID, v.PrincipalID, v.Region).Scan(&a.Generation, &a.ClusterIdentity, &a.DatabaseIdentity, &a.WriterIdentity, &a.ContinuityClass, &a.ProofHash, &a.HistoryScopeHash, &a.DispatchBudgetScopeHash, &a.ProofExpiresAt, &a.OldWriterFenced, &a.Ready)
	if e != nil {
		return a, missing(e)
	}
	a.Attachment, e = PrimaryAttachment(ctx)
	return a, e
}
func (s *Store) RegisterAccepted(ctx context.Context, w domain.AcceptedWork) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	l := w.Location
	i := l.Identity
	for _, r := range []struct{ id, kind string }{{i.RunID, "RUN"}, {i.TurnID, "TURN"}, {l.OperationID, "OPERATION"}} {
		_, e = tx.Exec(ctx, "INSERT INTO dreamecho_operations.resource_locators("+columns+",operation_id,commit_key,input_fingerprint,resource_id,resource_kind,accepted_session_epoch) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)", args(l.Scope, i.TurnID, i.RunID, l.OperationID, i.CommitKey, i.InputFingerprint, r.id, r.kind, l.SessionEpoch)...)
		if e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, "INSERT INTO dreamecho_operations.jobs("+columns+",job_id,job_kind,execution_fence,state,retry_limit) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'TURN_EXECUTION',$9,'PENDING',3)", args(l.Scope, i.TurnID, i.RunID, w.JobID, w.Fence)...)
	if e != nil {
		return e
	}
	return s.AppendEvent(ctx, l.Scope, i, domain.Event{ID: w.OutboxEventID, Type: "dreamecho.interaction.turn_accepted.v1", Sequence: 0, Attempt: 1})
}
func (s *Store) Locate(ctx context.Context, v domain.Scope, id string) (domain.Location, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.Location{}, e
	}
	l := domain.Location{Scope: v}
	e = tx.QueryRow(ctx, `SELECT instance_id,branch_id,turn_id,run_id,operation_id,commit_key,input_fingerprint,accepted_session_epoch,admitted_at FROM dreamecho_operations.resource_locators WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND resource_id=$4`, v.TenantID, v.PrincipalID, v.Region, id).Scan(&l.Scope.InstanceID, &l.Scope.BranchID, &l.Identity.TurnID, &l.Identity.RunID, &l.OperationID, &l.Identity.CommitKey, &l.Identity.InputFingerprint, &l.SessionEpoch, &l.CreatedAt)
	l.UpdatedAt = l.CreatedAt
	return l, missing(e)
}
func (s *Store) AppendEvent(ctx context.Context, v domain.Scope, i domain.Identity, event domain.Event) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	if event.Type != "dreamecho.interaction.turn_accepted.v1" && event.Sequence == 0 {
		if e = tx.QueryRow(ctx, "SELECT coalesce(max(sequence)+1,0) FROM dreamecho_operations.outbox WHERE "+identityWhere, args(v, i.TurnID, i.RunID)...).Scan(&event.Sequence); e != nil {
			return e
		}
	}
	if event.Attempt == 0 {
		event.Attempt = 1
	}
	_, e = tx.Exec(ctx, "INSERT INTO dreamecho_operations.outbox("+columns+",event_id,event_type,schema_version,sequence,attempt,source_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,1,$10,$11,nullif($12,''))", args(v, i.TurnID, i.RunID, event.ID, event.Type, event.Sequence, event.Attempt, event.SourceID)...)
	return e
}
func (s *Store) Events(ctx context.Context, v domain.Scope, i domain.Identity, after uint64) ([]domain.Event, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, "SELECT event_id,event_type,coalesce(source_id,''),sequence,attempt,occurred_at FROM dreamecho_operations.outbox WHERE "+identityWhere+" AND sequence >= $8 ORDER BY sequence LIMIT 256", args(v, i.TurnID, i.RunID, after)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.Event{}
	for rows.Next() {
		var event domain.Event
		if e = rows.Scan(&event.ID, &event.Type, &event.SourceID, &event.Sequence, &event.Attempt, &event.At); e != nil {
			return nil, e
		}
		out = append(out, event)
	}
	return out, rows.Err()
}
func (s *Store) RecordDecision(ctx context.Context, v domain.Scope, d domain.Decision) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	i := d.Identity
	_, e = tx.Exec(ctx, "INSERT INTO dreamecho_operations.reconciliation_decisions("+columns+",decision_id,commit_key,request_digest,authority_generation,before_control_version,after_control_version,previous_fence,new_fence,evidence_kind,decision,effect_digest,budget_version) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'CURRENT_AUTHORITY_LOCKED','ABORT_KNOWN',$16,1)", args(v, i.TurnID, i.RunID, d.DecisionID, i.CommitKey, d.RequestDigest, d.Generation, d.BeforeControlVersion, d.AfterControlVersion, d.PreviousFence, d.NewFence, d.EffectDigest)...)
	return e
}
func (s *Store) FinishJobs(ctx context.Context, v domain.Scope, i domain.Identity) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "UPDATE dreamecho_operations.jobs SET state='DONE' WHERE "+identityWhere+" AND state<>'DONE'", args(v, i.TurnID, i.RunID)...)
	return e
}
func (s *Store) RegisterPreparedSource(ctx context.Context, v domain.Scope, p domain.PreparedSource) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "INSERT INTO dreamecho_operations.prepared_source_refs("+columns+",commit_attempt_id,candidate_id,source_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)", args(v, p.Identity.TurnID, p.Identity.RunID, p.AttemptID, p.CandidateID, p.SourceID)...)
	return e
}
func (s *Store) PreparedSource(ctx context.Context, v domain.Scope, i domain.Identity, attempt string) (domain.PreparedSource, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.PreparedSource{}, e
	}
	p := domain.PreparedSource{Identity: i, AttemptID: attempt}
	e = tx.QueryRow(ctx, "SELECT candidate_id,source_id FROM dreamecho_operations.prepared_source_refs WHERE "+identityWhere+" AND commit_attempt_id=$8", args(v, i.TurnID, i.RunID, attempt)...).Scan(&p.CandidateID, &p.SourceID)
	return p, missing(e)
}
func (s *Store) PendingWork(ctx context.Context, v domain.Scope) ([]domain.PendingWork, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT j.job_id,j.execution_fence,j.turn_id,j.run_id,l.commit_key,l.input_fingerprint,l.operation_id,l.accepted_session_epoch,l.admitted_at FROM dreamecho_operations.jobs j JOIN dreamecho_operations.resource_locators l ON l.tenant_id=j.tenant_id AND l.principal_id=j.principal_id AND l.region=j.region AND l.instance_id=j.instance_id AND l.branch_id=j.branch_id AND l.turn_id=j.turn_id AND l.run_id=j.run_id AND l.resource_kind='RUN' WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.instance_id=$4 AND j.branch_id=$5 AND j.state='PENDING' ORDER BY j.job_id LIMIT 32`, args(v)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.PendingWork{}
	for rows.Next() {
		p := domain.PendingWork{Location: domain.Location{Scope: v}}
		if e = rows.Scan(&p.JobID, &p.Fence, &p.Location.Identity.TurnID, &p.Location.Identity.RunID, &p.Location.Identity.CommitKey, &p.Location.Identity.InputFingerprint, &p.Location.OperationID, &p.Location.SessionEpoch, &p.Location.CreatedAt); e != nil {
			return nil, e
		}
		p.Location.UpdatedAt = p.Location.CreatedAt
		out = append(out, p)
	}
	return out, rows.Err()
}
