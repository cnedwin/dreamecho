// Package facade exposes interaction commands without exposing private domain
// aggregates. The caller owns the shared unit of work and common lock order.
package facade

import (
	"context"
	"regexp"
	"strings"

	"dreamecho.local/core/internal/interaction/domain"
	"dreamecho.local/core/internal/interaction/ports"
)

type Scope = ports.Scope
type Identity = ports.Identity
type Admission = ports.Admission
type Accepted = ports.Accepted
type PreparedCandidate = ports.PreparedCandidate
type Receipt = ports.Receipt
type AbortReceipt = ports.AbortReceipt
type CommitProof = ports.CommitProof
type NegativeProof = ports.NegativeProof
type ControlSnapshot = ports.ControlSnapshot
type Closure = ports.Closure

var (
	ErrInvalid             = domain.ErrInvalid
	ErrStaleFence          = domain.ErrStaleFence
	ErrTerminal            = domain.ErrTerminal
	ErrProofRequired       = domain.ErrProofRequired
	ErrReceiptMismatch     = domain.ErrReceiptMismatch
	ErrPreparedImmutable   = domain.ErrPreparedImmutable
	ErrNotFound            = ports.ErrNotFound
	ErrConflict            = ports.ErrConflict
	ErrOriginConflict      = ports.ErrOriginConflict
	ErrPlaytestTurnLimit   = ports.ErrPlaytestTurnLimit
	ErrPlaytestUnavailable = ports.ErrPlaytestUnavailable
)
var suffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)
var locale = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)
var hash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func typed(v, kind string) bool {
	p := "de_" + kind + "_"
	return strings.HasPrefix(v, p) && len(v) == len(p)+26 && suffix.MatchString(v[len(p):])
}
func validScope(s Scope) bool {
	return typed(s.TenantID, "tenant") && typed(s.PrincipalID, "principal") && len(s.Region) > 0 && len(s.Region) <= 64 && typed(s.InstanceID, "instance") && typed(s.BranchID, "branch")
}
func privateIdentity(i Identity) domain.Identity {
	return domain.Identity{TurnID: i.TurnID, RunID: i.RunID, CommitKey: i.CommitKey, InputFingerprint: i.InputFingerprint}
}
func publicIdentity(i domain.Identity) Identity {
	return Identity{TurnID: i.TurnID, RunID: i.RunID, CommitKey: i.CommitKey, InputFingerprint: i.InputFingerprint}
}
func privatePrepared(p PreparedCandidate) domain.PreparedIdentity {
	return domain.PreparedIdentity{Identity: privateIdentity(p.Identity), CommitAttemptID: p.CommitAttemptID, ProposalDigest: p.ProposalDigest, CandidateID: p.CandidateRef, CandidateContentHash: p.CandidateContentHash, SourceManifestHash: p.SourceManifestHash, ContextReceiptID: p.ContextReceiptID, PlanRevision: p.PlanRevision, ExpectedWorldRevision: p.ExpectedRevision, ExpectedFence: p.Fence, ExpectedAuthorityGeneration: p.AuthorityGeneration}
}
func privateNegative(p NegativeProof) domain.NegativeProof {
	return domain.NegativeProof{Identity: privateIdentity(p.Identity), DecisionID: p.DecisionID, AbortDecisionID: p.AbortDecisionID, ReleaseOperationID: p.ReleaseOperationID, AuthorityEvidenceHash: p.AuthorityEvidenceHash, AuthorityGeneration: p.AuthorityGeneration, ExpectedControlVersion: p.ExpectedControlVersion, ClosedFence: p.ClosedFence, NextFence: p.NextFence, OriginalWriterExcluded: p.OriginalWriterExcluded, CurrentAuthorityHistoryVerified: p.CurrentAuthorityHistoryVerified, NoCommitReceipt: p.NoCommitReceipt, NoCommittedEffects: p.NoCommittedEffects}
}
func execution(v domain.ExecutionStatus) string {
	if v == domain.ExecutionCancelled {
		return "CANCELED"
	}
	return strings.ToUpper(string(v))
}
func reason(v string) domain.AbortReason {
	if v == "CANCELED" {
		return domain.AbortCancelled
	}
	return domain.AbortReason(strings.ToLower(v))
}

type Service struct{ repository ports.Repository }

func NewService(repository ports.Repository) *Service { return &Service{repository: repository} }
func (s *Service) ready(scope Scope) bool {
	return s != nil && s.repository != nil && validScope(scope)
}

func (s *Service) FindOriginal(ctx context.Context, scope Scope, key, fingerprint string) (*Accepted, error) {
	if !s.ready(scope) || len(key) < 1 || len(key) > 128 || !hash.MatchString(fingerprint) {
		return nil, ErrInvalid
	}
	return s.repository.FindOriginal(ctx, scope, key, fingerprint)
}

// FindByRun resolves only the authorized object's immutable original metadata.
// It does not acquire control locks or grant private-body read authority.
func (s *Service) FindByRun(ctx context.Context, scope Scope, runID string) (*Accepted, error) {
	if !s.ready(scope) || !typed(runID, "run") {
		return nil, ErrInvalid
	}
	return s.repository.FindByRun(ctx, scope, runID)
}

// Inspect reads one coherent database snapshot without acquiring a turn lock.
// Original terminal receipts do not depend on an expired execution lease or a
// branch still being occupied. Private bodies require the Memory read facade.
func (s *Service) Inspect(ctx context.Context, scope Scope, i Identity) (ControlSnapshot, error) {
	if !s.ready(scope) || privateIdentity(i).Validate() != nil {
		return ControlSnapshot{}, ErrInvalid
	}
	r, e := s.repository.ReadSnapshot(ctx, scope, i)
	if e != nil {
		return ControlSnapshot{}, e
	}
	if _, e = domain.RestoreState(r.State); e != nil {
		return ControlSnapshot{}, e
	}
	return publicSnapshot(r), nil
}
func (s *Service) Accept(ctx context.Context, scope Scope, a Admission) (Accepted, error) {
	// Original identity precedes current lease, quote and revision checks. Those
	// checks belong only to admission of a genuinely new original operation.
	original, e := s.FindOriginal(ctx, scope, a.IdempotencyKey, a.Identity.InputFingerprint)
	if e != nil {
		return Accepted{}, e
	}
	if original != nil {
		return *original, nil
	}
	if privateIdentity(a.Identity).Validate() != nil || !typed(a.OperationID, "operation") || !typed(a.ClientMessageID, "clientmsg") || a.ExpectedRevision != a.AcceptedRevision || a.AcceptedRevision > domain.MaxSafeCounter || a.ReservedUnits > domain.MaxCreditUnits || !locale.MatchString(a.Locale) || len(a.Locale) > 64 || (a.QuoteID != "" && !typed(a.QuoteID, "quote")) || (a.QuoteID != "" && a.RetailQuoteID != "") || (a.RetailQuoteID != "" && !typed(a.RetailQuoteID, "perfquote")) || (a.ReservedUnits > 0 && a.QuoteID == "" && a.RetailQuoteID == "") || (a.InputSourceID != "" && !typed(a.InputSourceID, "source")) {
		return Accepted{}, ErrInvalid
	}
	if a.Fence == 0 || a.AuthorityGeneration == 0 || a.Fence > domain.MaxSafeCounter || a.AuthorityGeneration > domain.MaxSafeCounter {
		return Accepted{}, ErrInvalid
	}
	if e = s.repository.Accept(ctx, scope, a); e != nil {
		return Accepted{}, e
	}
	original, e = s.repository.FindOriginal(ctx, scope, a.IdempotencyKey, a.Identity.InputFingerprint)
	if e != nil {
		return Accepted{}, e
	}
	if original == nil {
		return Accepted{}, ErrNotFound
	}
	return *original, nil
}
func (s *Service) locked(ctx context.Context, scope Scope, i Identity) (ports.Record, domain.State, error) {
	if !s.ready(scope) || privateIdentity(i).Validate() != nil {
		return ports.Record{}, domain.State{}, ErrInvalid
	}
	r, e := s.repository.LockTurn(ctx, scope, i)
	if e != nil {
		return ports.Record{}, domain.State{}, e
	}
	state, e := domain.RestoreState(r.State)
	return r, state, e
}
func (s *Service) LockTurn(ctx context.Context, scope Scope, i Identity) (ControlSnapshot, error) {
	r, _, e := s.locked(ctx, scope, i)
	if e != nil {
		return ControlSnapshot{}, e
	}
	return publicSnapshot(r), nil
}
func (s *Service) Prepare(ctx context.Context, scope Scope, p PreparedCandidate) (ControlSnapshot, error) {
	r, state, e := s.locked(ctx, scope, p.Identity)
	if e != nil {
		return ControlSnapshot{}, e
	}
	if !typed(p.SourceManifestID, "manifest") || p.ExpectedRevision != r.Accepted.AcceptedRevision || p.PlanRevision != 1 {
		return ControlSnapshot{}, ErrInvalid
	}
	if r.State.HasPrepared && r.Prepared != p {
		return ControlSnapshot{}, ErrPreparedImmutable
	}
	next, e := state.Prepare(privatePrepared(p))
	if e != nil {
		return ControlSnapshot{}, e
	}
	if next.Snapshot() == r.State {
		return publicSnapshot(r), nil
	}
	if e = s.repository.Prepare(ctx, scope, state.ControlVersion(), next.Snapshot(), p); e != nil {
		return ControlSnapshot{}, e
	}
	r.State = next.Snapshot()
	r.Prepared = p
	return publicSnapshot(r), nil
}

// ReadReceipt is deliberately read-only. A nil receipt grants no cancellation,
// fence advancement, reservation release, dispatch, or regeneration authority.
func (s *Service) ReadReceipt(ctx context.Context, scope Scope, i Identity) (*Receipt, error) {
	if !s.ready(scope) || privateIdentity(i).Validate() != nil {
		return nil, ErrInvalid
	}
	return s.repository.ReadReceipt(ctx, scope, i)
}
func (s *Service) Commit(ctx context.Context, scope Scope, p CommitProof) (Closure, error) {
	r, state, e := s.locked(ctx, scope, p.Identity)
	if e != nil {
		return Closure{}, e
	}
	// Return the immutable original terminal receipt before stale writer checks.
	if state.Outcome() != domain.Open {
		return Closure{Snapshot: publicSnapshot(r)}, nil
	}
	if !p.ReservationVerified || !p.WorldVerified || !p.SettlementVerified {
		return Closure{}, ErrProofRequired
	}
	if r.Prepared != p.Prepared || (p.ResultSourceID != "" && !typed(p.ResultSourceID, "source")) {
		return Closure{}, ErrReceiptMismatch
	}
	dp := domain.CommitProof{Identity: privateIdentity(p.Identity), Prepared: privatePrepared(p.Prepared), ReceiptID: p.ReceiptID, SettlementID: p.SettlementID, AuthorityGeneration: p.AuthorityGeneration, WorldRevisionAfter: p.WorldRevisionAfter, CapturedUnits: p.CapturedUnits}
	next, e := state.Commit(dp)
	if e != nil {
		return Closure{}, e
	}
	if e = s.repository.Commit(ctx, scope, state.ControlVersion(), next.Snapshot(), p); e != nil {
		return Closure{}, e
	}
	r.State = next.Snapshot()
	r.ResultSourceID = p.ResultSourceID
	return Closure{Snapshot: publicSnapshot(r), BranchReleaseRequired: true, CommerceClosureRequired: true, OutboxRequired: true}, nil
}

// Abort consumes an already verified Core decision. This facade cannot infer
// negative evidence from receipt absence or manufacture authority continuity.
func (s *Service) Abort(ctx context.Context, scope Scope, p NegativeProof, why string) (Closure, error) {
	r, state, e := s.locked(ctx, scope, p.Identity)
	if e != nil {
		return Closure{}, e
	}
	if state.Outcome() == domain.Committed {
		return Closure{Snapshot: publicSnapshot(r)}, nil
	}
	if why != "FAILED" && why != "CONFLICTED" && why != "CANCELED" && why != "EXPIRED" && why != "REJECTED" {
		return Closure{}, ErrInvalid
	}
	next, e := state.Abort(privateNegative(p), reason(why))
	if e != nil {
		return Closure{}, e
	}
	if next.Snapshot() == r.State {
		return Closure{Snapshot: publicSnapshot(r)}, nil
	}
	if e = s.repository.Abort(ctx, scope, state.ControlVersion(), next.Snapshot(), p); e != nil {
		return Closure{}, e
	}
	r.State = next.Snapshot()
	return Closure{Snapshot: publicSnapshot(r), BranchReleaseRequired: true, CommerceClosureRequired: true, OutboxRequired: true}, nil
}
func publicSnapshot(r ports.Record) ControlSnapshot {
	v := r.State
	r.Accepted.Fence = v.Fence
	r.Accepted.AuthorityGeneration = v.AuthorityGeneration
	r.Accepted.ControlVersion = v.ControlVersion
	r.Accepted.BusinessOutcome = strings.ToUpper(string(v.Outcome))
	r.Accepted.ExecutionStatus = execution(v.Execution)
	out := ControlSnapshot{Accepted: r.Accepted, Identity: publicIdentity(v.Identity), BusinessOutcome: strings.ToUpper(string(v.Outcome)), ExecutionStatus: execution(v.Execution), CommitStatus: strings.ToUpper(string(v.CommitStatus)), Fence: v.Fence, AuthorityGeneration: v.AuthorityGeneration, ControlVersion: v.ControlVersion, ReservedUnits: v.Reservation.ReservedUnits, CapturedUnits: v.Reservation.CapturedUnits, ReleasedUnits: v.Reservation.ReleasedUnits, HeldUnits: v.Reservation.HeldUnits}
	if v.HasPrepared {
		p := r.Prepared
		out.Prepared = &p
	}
	if v.HasCommitReceipt {
		p := v.CommitReceipt
		out.Receipt = &Receipt{Identity: publicIdentity(p.Identity), ReceiptID: p.ReceiptID, SettlementID: p.SettlementID, ResultSourceID: r.ResultSourceID, ProposalDigest: p.Prepared.ProposalDigest, CommitAttemptID: p.Prepared.CommitAttemptID, AuthorityGeneration: p.AuthorityGeneration, WorldRevisionAfter: p.WorldRevisionAfter, CapturedUnits: p.CapturedUnits}
	}
	if v.HasAbortReceipt {
		a := v.AbortReceipt
		out.AbortReceipt = &AbortReceipt{Identity: publicIdentity(a.Identity), AbortDecisionID: a.AbortDecisionID, ReleaseOperationID: a.ReleaseOperationID, DecisionID: a.DecisionID, AuthorityEvidenceHash: a.AuthorityEvidenceHash, Reason: execution(domain.ExecutionStatus(a.Reason)), ClosedFence: a.ClosedFence, NextFence: v.Fence, ControlVersion: a.ControlVersion, ReleasedUnits: a.ReleasedUnits}
	}
	return out
}
