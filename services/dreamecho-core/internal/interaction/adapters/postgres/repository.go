// Package postgres persists interaction facts only. It never starts a transaction
// or borrows a connection: every operation requires the Core-scoped session.
package postgres

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"dreamecho.local/core/internal/interaction/domain"
	"dreamecho.local/core/internal/interaction/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Repository struct{}

func NewRepository() *Repository { return &Repository{} }

var _ ports.Repository = (*Repository)(nil)

const scoped = "tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5"
const original = " AND turn_id=$6 AND run_id=$7"
const columns = "tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id"

func args(s ports.Scope, extra ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID}, extra...)
}
func identity(i ports.Identity) domain.Identity {
	return domain.Identity{TurnID: i.TurnID, RunID: i.RunID, CommitKey: i.CommitKey, InputFingerprint: i.InputFingerprint}
}
func prepared(p ports.PreparedCandidate) domain.PreparedIdentity {
	return domain.PreparedIdentity{Identity: identity(p.Identity), CommitAttemptID: p.CommitAttemptID, ProposalDigest: p.ProposalDigest, CandidateID: p.CandidateRef, CandidateContentHash: p.CandidateContentHash, SourceManifestHash: p.SourceManifestHash, ContextReceiptID: p.ContextReceiptID, PlanRevision: p.PlanRevision, ExpectedWorldRevision: p.ExpectedRevision, ExpectedFence: p.Fence, ExpectedAuthorityGeneration: p.AuthorityGeneration}
}
func storage(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(err, &p) && p.Code == "23514" {
		switch p.ConstraintName {
		case "private_playtest_turn_limit":
			return ports.ErrPlaytestTurnLimit
		case "private_playtest_turn_unavailable":
			return ports.ErrPlaytestUnavailable
		}
	}
	if errors.As(err, &p) && p.Code == "23505" {
		return ports.ErrOriginConflict
	}
	return err
}
func changed(tag pgconn.CommandTag, err error) error {
	if err != nil {
		return storage(err)
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrConflict
	}
	return nil
}

func (r *Repository) Accept(ctx context.Context, s ports.Scope, a ports.Admission) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turns("+columns+",commit_key,input_fingerprint,operation_type,idempotency_key,client_message_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'TURN',$10,$11)", args(s, a.Identity.TurnID, a.Identity.RunID, a.Identity.CommitKey, a.Identity.InputFingerprint, a.IdempotencyKey, a.ClientMessageID)...); e != nil {
		return storage(e)
	}
	if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.runs("+columns+") VALUES($1,$2,$3,$4,$5,$6,$7)", args(s, a.Identity.TurnID, a.Identity.RunID)...); e != nil {
		return storage(e)
	}
	if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turn_controls("+columns+",execution_fence,authority_generation) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", args(s, a.Identity.TurnID, a.Identity.RunID, a.Fence, a.AuthorityGeneration)...); e != nil {
		return storage(e)
	}
	if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.commit_intents("+columns+",commit_key,input_fingerprint) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", args(s, a.Identity.TurnID, a.Identity.RunID, a.Identity.CommitKey, a.Identity.InputFingerprint)...); e != nil {
		return storage(e)
	}
	_, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turn_admissions("+columns+",operation_id,expected_revision,accepted_revision,quote_id,accepted_units,input_source_id,locale,retail_quote_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,nullif($11,''),$12,nullif($13,''),$14,nullif($15,''))", args(s, a.Identity.TurnID, a.Identity.RunID, a.OperationID, a.ExpectedRevision, a.AcceptedRevision, a.QuoteID, strconv.FormatUint(a.ReservedUnits, 10), a.InputSourceID, a.Locale, a.RetailQuoteID)...)
	return storage(e)
}

const admitted = `SELECT t.turn_id,t.run_id,t.commit_key,t.input_fingerprint,a.operation_id,coalesce(t.client_message_id,''),t.idempotency_key,a.expected_revision,a.accepted_revision,coalesce(a.quote_id,''),coalesce(a.retail_quote_id,''),a.accepted_units::text,coalesce(a.input_source_id,''),a.locale,c.authority_generation,c.execution_fence,c.control_version,c.business_outcome,r.execution_status FROM dreamecho_interaction.turns t JOIN dreamecho_interaction.turn_admissions a USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) JOIN dreamecho_interaction.turn_controls c USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) JOIN dreamecho_interaction.runs r USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) WHERE t.tenant_id=$1 AND t.principal_id=$2 AND t.region=$3 AND t.instance_id=$4 AND t.branch_id=$5`

func scanAccepted(row pgx.Row) (ports.Accepted, error) {
	var a ports.Accepted
	var units string
	e := row.Scan(acceptedTargets(&a, &units)...)
	if e != nil {
		return ports.Accepted{}, e
	}
	a.ReservedUnits, e = strconv.ParseUint(units, 10, 64)
	return a, e
}
func acceptedTargets(a *ports.Accepted, units *string) []any {
	return []any{&a.Identity.TurnID, &a.Identity.RunID, &a.Identity.CommitKey, &a.Identity.InputFingerprint, &a.OperationID, &a.ClientMessageID, &a.IdempotencyKey, &a.ExpectedRevision, &a.AcceptedRevision, &a.QuoteID, &a.RetailQuoteID, units, &a.InputSourceID, &a.Locale, &a.AuthorityGeneration, &a.Fence, &a.ControlVersion, &a.BusinessOutcome, &a.ExecutionStatus}
}
func (r *Repository) FindByRun(ctx context.Context, s ports.Scope, runID string) (*ports.Accepted, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	a, e := scanAccepted(tx.QueryRow(ctx, admitted+" AND t.run_id=$6", args(s, runID)...))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, storage(e)
	}
	return &a, nil
}
func (r *Repository) FindOriginal(ctx context.Context, s ports.Scope, key, fingerprint string) (*ports.Accepted, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	a, e := scanAccepted(tx.QueryRow(ctx, admitted+" AND t.operation_type='TURN' AND t.idempotency_key=$6", args(s, key)...))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, storage(e)
	}
	if a.Identity.InputFingerprint != fingerprint {
		return nil, ports.ErrOriginConflict
	}
	return &a, nil
}
func (r *Repository) ReadReceipt(ctx context.Context, s ports.Scope, i ports.Identity) (*ports.Receipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var p ports.Receipt
	var captured string
	e = tx.QueryRow(ctx, `SELECT c.turn_id,c.run_id,c.commit_key,c.input_fingerprint,c.receipt_id,c.user_settlement_id,coalesce(c.result_source_id,''),c.proposal_digest,c.commit_attempt_id,c.authority_generation,c.world_revision_after,e.captured_units::text FROM dreamecho_interaction.commit_receipts c JOIN dreamecho_interaction.commit_evidence e USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) WHERE c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 AND c.instance_id=$4 AND c.branch_id=$5 AND c.turn_id=$6 AND c.run_id=$7`, args(s, i.TurnID, i.RunID)...).Scan(&p.Identity.TurnID, &p.Identity.RunID, &p.Identity.CommitKey, &p.Identity.InputFingerprint, &p.ReceiptID, &p.SettlementID, &p.ResultSourceID, &p.ProposalDigest, &p.CommitAttemptID, &p.AuthorityGeneration, &p.WorldRevisionAfter, &captured)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, storage(e)
	}
	if p.Identity != i {
		return nil, domain.ErrReceiptMismatch
	}
	p.CapturedUnits, e = strconv.ParseUint(captured, 10, 64)
	if e != nil {
		return nil, e
	}
	return &p, nil
}

// A single SQL statement gives polling one coherent READ COMMITTED snapshot.
// None of its joins lock rows; it is valid in a READ ONLY transaction while a
// writer holds the control row. It contains only metadata and governed refs.
const inspectSnapshot = `WITH accepted AS (` + admitted + ` AND t.turn_id=$6 AND t.run_id=$7)
 SELECT a.*,coalesce(c.active_commit_attempt_id,''),
 coalesce(p.commit_attempt_id,''),coalesce(p.proposal_digest,''),coalesce(p.candidate_ref,''),coalesce(pe.candidate_content_hash,''),coalesce(p.source_manifest_id,''),coalesce(pe.source_manifest_hash,''),coalesce(pe.context_receipt_id,''),coalesce(p.plan_revision,0),coalesce(p.expected_world_revision,0),coalesce(p.expected_fence,0),coalesce(p.expected_authority_generation,0),coalesce(p.status,''),
 coalesce(cr.receipt_id,''),coalesce(cr.user_settlement_id,''),coalesce(cr.result_source_id,''),coalesce(cr.proposal_digest,''),coalesce(cr.commit_attempt_id,''),coalesce(cr.authority_generation,0),coalesce(cr.world_revision_after,0),coalesce(ce.captured_units::text,''),coalesce(cr.commit_key,''),coalesce(cr.input_fingerprint,''),
 coalesce(ar.abort_decision_id,''),coalesce(ar.release_operation_id,''),coalesce(ae.decision_id,''),coalesce(ae.authority_evidence_hash,''),coalesce(ar.reason,''),coalesce(ae.previous_fence,0),coalesce(ar.closed_fence,0),coalesce(ae.control_version,0),coalesce(ae.released_units::text,'')
 FROM accepted a
 JOIN dreamecho_interaction.turn_controls c ON c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 AND c.instance_id=$4 AND c.branch_id=$5 AND c.turn_id=a.turn_id AND c.run_id=a.run_id
 LEFT JOIN dreamecho_interaction.prepared_commits p ON p.tenant_id=c.tenant_id AND p.principal_id=c.principal_id AND p.region=c.region AND p.instance_id=c.instance_id AND p.branch_id=c.branch_id AND p.turn_id=c.turn_id AND p.run_id=c.run_id AND p.commit_attempt_id=c.active_commit_attempt_id
 LEFT JOIN dreamecho_interaction.prepared_evidence pe ON pe.tenant_id=p.tenant_id AND pe.principal_id=p.principal_id AND pe.region=p.region AND pe.instance_id=p.instance_id AND pe.branch_id=p.branch_id AND pe.turn_id=p.turn_id AND pe.run_id=p.run_id AND pe.commit_attempt_id=p.commit_attempt_id
 LEFT JOIN dreamecho_interaction.commit_receipts cr ON cr.tenant_id=c.tenant_id AND cr.principal_id=c.principal_id AND cr.region=c.region AND cr.instance_id=c.instance_id AND cr.branch_id=c.branch_id AND cr.turn_id=c.turn_id AND cr.run_id=c.run_id
 LEFT JOIN dreamecho_interaction.commit_evidence ce ON ce.tenant_id=cr.tenant_id AND ce.principal_id=cr.principal_id AND ce.region=cr.region AND ce.instance_id=cr.instance_id AND ce.branch_id=cr.branch_id AND ce.turn_id=cr.turn_id AND ce.run_id=cr.run_id
 LEFT JOIN dreamecho_interaction.abort_decision_receipts ar ON ar.tenant_id=c.tenant_id AND ar.principal_id=c.principal_id AND ar.region=c.region AND ar.instance_id=c.instance_id AND ar.branch_id=c.branch_id AND ar.turn_id=c.turn_id AND ar.run_id=c.run_id
 LEFT JOIN dreamecho_interaction.abort_evidence ae ON ae.tenant_id=ar.tenant_id AND ae.principal_id=ar.principal_id AND ae.region=ar.region AND ae.instance_id=ar.instance_id AND ae.branch_id=ar.branch_id AND ae.turn_id=ar.turn_id AND ae.run_id=ar.run_id`

func (r *Repository) ReadSnapshot(ctx context.Context, s ports.Scope, i ports.Identity) (ports.Record, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return ports.Record{}, e
	}
	var a ports.Accepted
	var units, active, status, captured, receiptKey, receiptFingerprint, why, released string
	var nextFence uint64
	p := ports.PreparedCandidate{Identity: i}
	receipt := ports.Receipt{Identity: i}
	abort := domain.AbortReceipt{Identity: identity(i)}
	targets := acceptedTargets(&a, &units)
	targets = append(targets, &active, &p.CommitAttemptID, &p.ProposalDigest, &p.CandidateRef, &p.CandidateContentHash, &p.SourceManifestID, &p.SourceManifestHash, &p.ContextReceiptID, &p.PlanRevision, &p.ExpectedRevision, &p.Fence, &p.AuthorityGeneration, &status,
		&receipt.ReceiptID, &receipt.SettlementID, &receipt.ResultSourceID, &receipt.ProposalDigest, &receipt.CommitAttemptID, &receipt.AuthorityGeneration, &receipt.WorldRevisionAfter, &captured, &receiptKey, &receiptFingerprint,
		&abort.AbortDecisionID, &abort.ReleaseOperationID, &abort.DecisionID, &abort.AuthorityEvidenceHash, &why, &abort.ClosedFence, &nextFence, &abort.ControlVersion, &released)
	if e = tx.QueryRow(ctx, inspectSnapshot, args(s, i.TurnID, i.RunID)...).Scan(targets...); e != nil {
		return ports.Record{}, storage(e)
	}
	if a.Identity != i {
		return ports.Record{}, domain.ErrReceiptMismatch
	}
	a.ReservedUnits, e = strconv.ParseUint(units, 10, 64)
	if e != nil {
		return ports.Record{}, e
	}
	reservation, e := domain.NewReservation(a.ReservedUnits)
	if e != nil {
		return ports.Record{}, e
	}
	exec := domain.ExecutionStatus(strings.ToLower(a.ExecutionStatus))
	if a.ExecutionStatus == "CANCELED" {
		exec = domain.ExecutionCancelled
	}
	v := domain.StateSnapshot{Identity: identity(i), Outcome: domain.BusinessOutcome(strings.ToLower(a.BusinessOutcome)), Execution: exec, CommitStatus: domain.CommitNotStarted, Delivery: domain.DeliveryPending, Fence: a.Fence, AuthorityGeneration: a.AuthorityGeneration, ControlVersion: a.ControlVersion, Reservation: reservation}
	if exec == domain.Reconciling {
		v.CommitStatus = domain.CommitReconciling
	}
	rec := ports.Record{Accepted: a, State: v}
	if active != "" {
		if active != p.CommitAttemptID {
			return ports.Record{}, ports.ErrConflict
		}
		expected := "PREPARED"
		if v.Outcome == domain.Committed {
			expected = "COMMITTED"
		} else if v.Outcome == domain.Aborted {
			expected = "ABORTED"
		}
		if status != expected {
			return ports.Record{}, ports.ErrConflict
		}
		rec.Prepared = p
		rec.State.Prepared = prepared(p)
		rec.State.HasPrepared = true
	}
	if receipt.ReceiptID != "" {
		if receiptKey != i.CommitKey || receiptFingerprint != i.InputFingerprint || receipt.ProposalDigest != p.ProposalDigest || receipt.CommitAttemptID != p.CommitAttemptID {
			return ports.Record{}, domain.ErrReceiptMismatch
		}
		receipt.CapturedUnits, e = strconv.ParseUint(captured, 10, 64)
		if e != nil {
			return ports.Record{}, e
		}
		rec.ResultSourceID = receipt.ResultSourceID
		rec.State.HasCommitReceipt = true
		rec.State.CommitStatus = domain.CommitCommitted
		rec.State.CommitReceipt = domain.CommitProof{Identity: identity(i), Prepared: rec.State.Prepared, ReceiptID: receipt.ReceiptID, SettlementID: receipt.SettlementID, AuthorityGeneration: receipt.AuthorityGeneration, WorldRevisionAfter: receipt.WorldRevisionAfter, CapturedUnits: receipt.CapturedUnits}
		rec.State.Reservation, e = reservation.CloseCommitted(receipt.CapturedUnits)
		if e != nil {
			return ports.Record{}, e
		}
	}
	if abort.AbortDecisionID != "" {
		if nextFence != a.Fence {
			return ports.Record{}, ports.ErrConflict
		}
		abort.Reason = domain.AbortReason(strings.ToLower(why))
		if why == "CANCELED" {
			abort.Reason = domain.AbortCancelled
		}
		abort.ReleasedUnits, e = strconv.ParseUint(released, 10, 64)
		if e != nil {
			return ports.Record{}, e
		}
		rec.State.HasAbortReceipt = true
		rec.State.AbortReceipt = abort
		rec.State.CommitStatus = domain.KnownRolledBack
		rec.State.Reservation, e = reservation.CloseAborted()
		if e != nil {
			return ports.Record{}, e
		}
	}
	return rec, nil
}
func (r *Repository) LockTurn(ctx context.Context, s ports.Scope, i ports.Identity) (ports.Record, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return ports.Record{}, e
	}
	a, e := scanAccepted(tx.QueryRow(ctx, admitted+" AND t.turn_id=$6 AND t.run_id=$7 FOR UPDATE OF c", args(s, i.TurnID, i.RunID)...))
	if e != nil {
		return ports.Record{}, storage(e)
	}
	if a.Identity != i {
		return ports.Record{}, domain.ErrReceiptMismatch
	}
	reservation, e := domain.NewReservation(a.ReservedUnits)
	if e != nil {
		return ports.Record{}, e
	}
	exec := domain.ExecutionStatus(strings.ToLower(a.ExecutionStatus))
	if a.ExecutionStatus == "CANCELED" {
		exec = domain.ExecutionCancelled
	}
	v := domain.StateSnapshot{Identity: identity(i), Outcome: domain.BusinessOutcome(strings.ToLower(a.BusinessOutcome)), Execution: exec, CommitStatus: domain.CommitNotStarted, Delivery: domain.DeliveryPending, Fence: a.Fence, AuthorityGeneration: a.AuthorityGeneration, ControlVersion: a.ControlVersion, Reservation: reservation}
	if exec == domain.Reconciling {
		v.CommitStatus = domain.CommitReconciling
	}
	rec := ports.Record{Accepted: a, State: v}
	var active string
	e = tx.QueryRow(ctx, "SELECT coalesce(active_commit_attempt_id,'') FROM dreamecho_interaction.turn_controls WHERE "+scoped+original, args(s, i.TurnID, i.RunID)...).Scan(&active)
	if e != nil {
		return ports.Record{}, storage(e)
	}
	if active != "" {
		p := ports.PreparedCandidate{Identity: i}
		var status string
		e = tx.QueryRow(ctx, `SELECT p.commit_attempt_id,p.proposal_digest,p.candidate_ref,e.candidate_content_hash,p.source_manifest_id,e.source_manifest_hash,e.context_receipt_id,p.plan_revision,p.expected_world_revision,p.expected_fence,p.expected_authority_generation,p.status FROM dreamecho_interaction.prepared_commits p JOIN dreamecho_interaction.prepared_evidence e USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_attempt_id) WHERE p.tenant_id=$1 AND p.principal_id=$2 AND p.region=$3 AND p.instance_id=$4 AND p.branch_id=$5 AND p.turn_id=$6 AND p.run_id=$7 AND p.commit_attempt_id=$8`, args(s, i.TurnID, i.RunID, active)...).Scan(&p.CommitAttemptID, &p.ProposalDigest, &p.CandidateRef, &p.CandidateContentHash, &p.SourceManifestID, &p.SourceManifestHash, &p.ContextReceiptID, &p.PlanRevision, &p.ExpectedRevision, &p.Fence, &p.AuthorityGeneration, &status)
		if e != nil {
			return ports.Record{}, storage(e)
		}
		expected := "PREPARED"
		if v.Outcome == domain.Committed {
			expected = "COMMITTED"
		} else if v.Outcome == domain.Aborted {
			expected = "ABORTED"
		}
		if status != expected {
			return ports.Record{}, ports.ErrConflict
		}
		rec.Prepared = p
		rec.State.Prepared = prepared(p)
		rec.State.HasPrepared = true
	}
	if v.Outcome == domain.Committed {
		p, e := r.ReadReceipt(ctx, s, i)
		if e != nil {
			return ports.Record{}, e
		}
		if p == nil {
			return ports.Record{}, ports.ErrConflict
		}
		rec.ResultSourceID = p.ResultSourceID
		rec.State.HasCommitReceipt = true
		rec.State.CommitStatus = domain.CommitCommitted
		rec.State.CommitReceipt = domain.CommitProof{Identity: identity(i), Prepared: rec.State.Prepared, ReceiptID: p.ReceiptID, SettlementID: p.SettlementID, AuthorityGeneration: p.AuthorityGeneration, WorldRevisionAfter: p.WorldRevisionAfter, CapturedUnits: p.CapturedUnits}
		rec.State.Reservation, e = reservation.CloseCommitted(p.CapturedUnits)
		if e != nil {
			return ports.Record{}, e
		}
		if p.ProposalDigest != rec.Prepared.ProposalDigest || p.CommitAttemptID != rec.Prepared.CommitAttemptID {
			return ports.Record{}, domain.ErrReceiptMismatch
		}
	} else if v.Outcome == domain.Aborted {
		var abort domain.AbortReceipt
		var why, released string
		var persistedFence uint64
		abort.Identity = identity(i)
		e = tx.QueryRow(ctx, `SELECT a.abort_decision_id,a.release_operation_id,e.decision_id,e.authority_evidence_hash,a.reason,e.previous_fence,a.closed_fence,e.control_version,e.released_units::text FROM dreamecho_interaction.abort_decision_receipts a JOIN dreamecho_interaction.abort_evidence e USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) WHERE a.tenant_id=$1 AND a.principal_id=$2 AND a.region=$3 AND a.instance_id=$4 AND a.branch_id=$5 AND a.turn_id=$6 AND a.run_id=$7`, args(s, i.TurnID, i.RunID)...).Scan(&abort.AbortDecisionID, &abort.ReleaseOperationID, &abort.DecisionID, &abort.AuthorityEvidenceHash, &why, &abort.ClosedFence, &persistedFence, &abort.ControlVersion, &released)
		if e != nil {
			return ports.Record{}, storage(e)
		}
		if persistedFence != v.Fence {
			return ports.Record{}, ports.ErrConflict
		}
		abort.Reason = domain.AbortReason(strings.ToLower(why))
		if why == "CANCELED" {
			abort.Reason = domain.AbortCancelled
		}
		abort.ReleasedUnits, e = strconv.ParseUint(released, 10, 64)
		if e != nil {
			return ports.Record{}, e
		}
		rec.State.HasAbortReceipt = true
		rec.State.AbortReceipt = abort
		rec.State.CommitStatus = domain.KnownRolledBack
		rec.State.Reservation, e = reservation.CloseAborted()
		if e != nil {
			return ports.Record{}, e
		}
	}
	return rec, nil
}
func (r *Repository) Prepare(ctx context.Context, s ports.Scope, before uint64, v domain.StateSnapshot, p ports.PreparedCandidate) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.prepared_commits("+columns+",commit_attempt_id,commit_key,proposal_digest,plan_revision,expected_world_revision,expected_fence,expected_authority_generation,candidate_ref,source_manifest_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)", args(s, p.Identity.TurnID, p.Identity.RunID, p.CommitAttemptID, p.Identity.CommitKey, p.ProposalDigest, p.PlanRevision, p.ExpectedRevision, p.Fence, p.AuthorityGeneration, p.CandidateRef, p.SourceManifestID)...); e != nil {
		return storage(e)
	}
	if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.prepared_evidence("+columns+",commit_attempt_id,candidate_content_hash,source_manifest_hash,context_receipt_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)", args(s, p.Identity.TurnID, p.Identity.RunID, p.CommitAttemptID, p.CandidateContentHash, p.SourceManifestHash, p.ContextReceiptID)...); e != nil {
		return storage(e)
	}
	if e = changed(tx.Exec(ctx, "UPDATE dreamecho_interaction.turn_controls SET active_commit_attempt_id=$9 WHERE "+scoped+original+" AND control_version=$8 AND business_outcome='OPEN' AND execution_fence=$10 AND authority_generation=$11", args(s, p.Identity.TurnID, p.Identity.RunID, before, p.CommitAttemptID, p.Fence, p.AuthorityGeneration)...)); e != nil {
		return e
	}
	return changed(tx.Exec(ctx, "UPDATE dreamecho_interaction.runs SET execution_status='RUNNING' WHERE "+scoped+original, args(s, p.Identity.TurnID, p.Identity.RunID)...))
}
func (r *Repository) Commit(ctx context.Context, s ports.Scope, before uint64, v domain.StateSnapshot, p ports.CommitProof) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	i := p.Identity
	if e = changed(tx.Exec(ctx, "UPDATE dreamecho_interaction.turn_controls SET business_outcome='COMMITTED' WHERE "+scoped+original+" AND control_version=$8 AND business_outcome='OPEN' AND execution_fence=$9 AND authority_generation=$10 AND active_commit_attempt_id=$11", args(s, i.TurnID, i.RunID, before, p.Prepared.Fence, p.AuthorityGeneration, p.Prepared.CommitAttemptID)...)); e != nil {
		return e
	}
	if e = changed(tx.Exec(ctx, "UPDATE dreamecho_interaction.prepared_commits SET status='COMMITTED' WHERE "+scoped+original+" AND commit_attempt_id=$8 AND status='PREPARED'", args(s, i.TurnID, i.RunID, p.Prepared.CommitAttemptID)...)); e != nil {
		return e
	}
	if e = changed(tx.Exec(ctx, "UPDATE dreamecho_interaction.runs SET execution_status='COMMITTED' WHERE "+scoped+original, args(s, i.TurnID, i.RunID)...)); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.commit_receipts("+columns+",receipt_id,commit_key,input_fingerprint,proposal_digest,commit_attempt_id,authority_generation,world_revision_after,user_settlement_id,result_source_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,nullif($16,''))", args(s, i.TurnID, i.RunID, p.ReceiptID, i.CommitKey, i.InputFingerprint, p.Prepared.ProposalDigest, p.Prepared.CommitAttemptID, p.AuthorityGeneration, p.WorldRevisionAfter, p.SettlementID, p.ResultSourceID)...); e != nil {
		return storage(e)
	}
	_, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.commit_evidence("+columns+",captured_units) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", args(s, i.TurnID, i.RunID, strconv.FormatUint(p.CapturedUnits, 10))...)
	return storage(e)
}
func (r *Repository) Abort(ctx context.Context, s ports.Scope, before uint64, v domain.StateSnapshot, p ports.NegativeProof) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	i := p.Identity
	why := strings.ToUpper(string(v.AbortReceipt.Reason))
	if v.AbortReceipt.Reason == domain.AbortCancelled {
		why = "CANCELED"
	}
	if e = changed(tx.Exec(ctx, "UPDATE dreamecho_interaction.turn_controls SET business_outcome='ABORTED',execution_fence=$9 WHERE "+scoped+original+" AND control_version=$8 AND business_outcome='OPEN' AND execution_fence=$10 AND authority_generation=$11", args(s, i.TurnID, i.RunID, before, p.NextFence, p.ClosedFence, p.AuthorityGeneration)...)); e != nil {
		return e
	}
	if v.HasPrepared {
		if e = changed(tx.Exec(ctx, "UPDATE dreamecho_interaction.prepared_commits SET status='ABORTED' WHERE "+scoped+original+" AND commit_attempt_id=$8 AND status='PREPARED'", args(s, i.TurnID, i.RunID, v.Prepared.CommitAttemptID)...)); e != nil {
			return e
		}
	}
	if e = changed(tx.Exec(ctx, "UPDATE dreamecho_interaction.runs SET execution_status=$8 WHERE "+scoped+original, args(s, i.TurnID, i.RunID, why)...)); e != nil {
		return e
	}
	// D0 closed_fence denotes the installed terminal fence. The domain's closed
	// fence denotes the excluded predecessor; preserve it in immutable evidence.
	if _, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.abort_decision_receipts("+columns+",abort_decision_id,commit_key,reason,release_operation_id,closed_fence) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)", args(s, i.TurnID, i.RunID, p.AbortDecisionID, i.CommitKey, why, p.ReleaseOperationID, p.NextFence)...); e != nil {
		return storage(e)
	}
	_, e = tx.Exec(ctx, "INSERT INTO dreamecho_interaction.abort_evidence("+columns+",decision_id,authority_evidence_hash,previous_fence,control_version,released_units) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)", args(s, i.TurnID, i.RunID, p.DecisionID, p.AuthorityEvidenceHash, p.ClosedFence, v.ControlVersion, strconv.FormatUint(v.Reservation.ReleasedUnits, 10))...)
	return storage(e)
}
