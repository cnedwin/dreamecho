package facade

import (
	"bytes"
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"time"
)

type AuthorBusinessClosureCommerce interface {
	ReadWorkerCurrent(context.Context, commerce.PerformanceTerminalActor, string) (commerce.StoredPerformanceOperationState, error)
	InspectWorkerTerminal(context.Context, commerce.PerformanceTerminalActor, commerce.PerformanceTerminalOriginalQuery) (commerce.StoredPerformanceTerminalOriginal, error)
	AbortKnown(context.Context, commerce.PerformanceTerminalActor, commerce.ApprovedPerformanceTerminal) (commerce.PerformanceTerminal, error)
	Cancel(context.Context, commerce.PerformanceOperationActor, commerce.PerformanceCancellationCommand, commerce.ApprovedPerformanceCancellation) (commerce.PerformanceCancellationWrite, error)
	DecodeCancellation([]byte, string, string) (commerce.PerformanceCancellationCommand, error)
}
type AuthorBusinessClosureClock interface {
	ReadClock(context.Context) (time.Time, error)
}
type AuthorBusinessClosureIdentity interface {
	AuthorizeInTransaction(context.Context, identity.Subject, string, time.Time) error
}
type AuthorRuntimeBusinessClosureServiceConfig struct {
	UnitOfWork, UserUnitOfWork ports.UnitOfWork
	AuthorityStore             ports.RoutingAuthorityReader
	AuthorityVerifier          ports.AuthorityVerifier
	Tasks                      ports.RoutingAuthorTaskReader
	Clock                      AuthorBusinessClosureClock
	Commerce                   AuthorBusinessClosureCommerce
	Identity                   AuthorBusinessClosureIdentity
	Store                      ports.AuthorRuntimeBusinessClosureStore
	Validator                  CanonicalValidator
}
type AuthorRuntimeBusinessClosureService struct {
	config AuthorRuntimeBusinessClosureServiceConfig
}
type AuthorRuntimeBusinessClosureOutcome struct {
	Knowledge              domain.Knowledge
	Outcome, ExclusionHash string
	Terminal               *commerce.PerformanceTerminal
}

func NewAuthorRuntimeBusinessClosureService(c AuthorRuntimeBusinessClosureServiceConfig) (*AuthorRuntimeBusinessClosureService, error) {
	for _, dep := range []any{c.UnitOfWork, c.AuthorityStore, c.AuthorityVerifier, c.Tasks, c.Clock, c.Commerce, c.Store, c.Validator} {
		if !routingDependencyPresent(dep) {
			return nil, domain.ErrRoutingNotConfigured
		}
	}
	return &AuthorRuntimeBusinessClosureService{c}, nil
}

// Only the three canonical cause branches are persisted. This view extracts
// metadata AFTER actual canonical validation; it is not a second schema.
type businessExclusionView struct {
	Body struct {
		OwnerScopeHash, OperationID, TaskID, AdmissionContentHash, AdmissionRequestFingerprint, ExclusionID, RequestHash string
		BeforeControlVersion, ClosedFence, NextFence, BeforeTaskVersion, AuthorityGeneration                             uint64
		AuthorityIdentityHash, WriterEvidenceHash, DecidedAt                                                             string
		Worker                                                                                                           struct{ WorkerID, AssignmentID, WriterID, AssignedServiceLogin string }
		Cause                                                                                                            struct{ Kind string }
	}
	ContentHash string
}

func decodeBusinessExclusion(v CanonicalValidator, raw []byte) (businessExclusionView, error) {
	var out businessExclusionView
	if !routingDependencyPresent(v) || len(raw) < 2 || len(raw) > 16384 {
		return out, domain.ErrRoutingInvalid
	}
	snapshot := bytes.Clone(raw)
	if v.Validate("#/$defs/AuthorRuntimeBusinessExclusionV1", snapshot) != nil {
		return out, domain.ErrRoutingInvalid
	}
	canonicalBytes, e := canonical(snapshot)
	if e != nil || !bytes.Equal(canonicalBytes, snapshot) || json.Unmarshal(snapshot, &out) != nil {
		return businessExclusionView{}, domain.ErrRoutingInvalid
	}
	var envelope struct{ Body json.RawMessage }
	if json.Unmarshal(snapshot, &envelope) != nil || domain.PerformancePolicyRawHash(envelope.Body) != out.ContentHash || out.Body.BeforeControlVersion >= 9007199254740991 || out.Body.ClosedFence >= 9007199254740991 || out.Body.NextFence != out.Body.ClosedFence+1 {
		return businessExclusionView{}, domain.ErrRoutingInvalid
	}
	return out, nil
}
func (s *AuthorRuntimeBusinessClosureService) original(ctx context.Context, l domain.AuthorExecutionLocator) (*commerce.PerformanceTerminal, error) {
	original, e := s.config.Store.ReadAuthorRuntimeBusinessClosure(ctx, l)
	if e != nil {
		return nil, e
	}
	if !original.Located {
		if original.TerminalHash != "" || len(original.CanonicalActorJSON) != 0 || len(original.CanonicalExclusionJSON) != 0 {
			return nil, domain.ErrRoutingInvalid
		}
		return nil, nil
	}
	var actor commerce.PerformanceTerminalActor
	if json.Unmarshal(original.CanonicalActorJSON, &actor) != nil || actor.TenantID != l.Scope.TenantID || actor.PrincipalID != l.Scope.PrincipalID || actor.Region != l.Scope.Region || actor.OperationID != l.OperationID {
		return nil, domain.ErrRoutingInvalid
	}
	stored, e := s.config.Commerce.InspectWorkerTerminal(ctx, actor, commerce.PerformanceTerminalOriginalQuery{OwnerScopeHash: mustOwnerHash(l.Scope), OperationID: l.OperationID, AdmissionContentHash: original.AdmissionHash, AdmissionRequestFingerprint: original.AdmissionFingerprint})
	if e != nil {
		return nil, e
	}
	if !stored.Located || stored.Record == nil || stored.Record.Terminal.Metadata.ContentHash != original.TerminalHash {
		return nil, domain.ErrRoutingInvalid
	}
	if len(original.CanonicalExclusionJSON) != 0 {
		proof, e := decodeBusinessExclusion(s.config.Validator, original.CanonicalExclusionJSON)
		var body struct{ Kind, NegativeEvidenceHash string }
		if e != nil || proof.Body.OperationID != l.OperationID || proof.Body.TaskID != l.TaskID || proof.Body.OwnerScopeHash != mustOwnerHash(l.Scope) || json.Unmarshal(stored.Record.Terminal.Body, &body) != nil || body.Kind != "aborted" {
			return nil, domain.ErrRoutingInvalid
		}
		b := proof.Body
		negative, e := businessProofNegative(proof)
		if e != nil || body.NegativeEvidenceHash != negative.EvidenceHash || b.AdmissionContentHash != original.AdmissionHash || b.AdmissionRequestFingerprint != original.AdmissionFingerprint || b.BeforeControlVersion != actor.ControlVersion || b.ClosedFence != actor.Fence || b.AuthorityGeneration != actor.AuthorityGeneration || b.WriterEvidenceHash != actor.WriterEvidenceHash || b.Worker.WorkerID != actor.WorkerID || b.Worker.AssignmentID != actor.AssignmentID || b.Worker.WriterID != actor.WriterID || b.Worker.AssignedServiceLogin != actor.AssignedServiceLogin {
			return nil, domain.ErrRoutingInvalid
		}
	}
	copy := stored.Record.Terminal
	copy.Body = bytes.Clone(copy.Body)
	return &copy, nil
}
func mustOwnerHash(scope domain.Scope) string {
	v, _ := commerce.PerformanceOperationScopeHash(commerce.PerformanceOperationActor{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region})
	return v
}
func (s *AuthorRuntimeBusinessClosureService) writer(ctx context.Context, scope domain.Scope, lock bool) (domain.AuthorityEvidence, time.Time, error) {
	a, e := s.config.AuthorityStore.Authority(ctx, scope, lock)
	if e != nil {
		return domain.AuthorityEvidence{}, time.Time{}, e
	}
	now, e := s.config.Clock.ReadClock(ctx)
	if e != nil {
		return domain.AuthorityEvidence{}, now, e
	}
	if now.IsZero() || !a.Ready || !a.OldWriterFenced || a.Attachment.InRecovery || !now.Before(a.ProofExpiresAt) {
		return domain.AuthorityEvidence{}, now, domain.ErrAuthority
	}
	proof, e := s.config.AuthorityVerifier.Verify(ctx, scope, a)
	if e != nil {
		return proof, now, e
	}
	if !proof.HistoryVerified || proof.Generation != a.Generation || proof.EvidenceHash != a.ProofHash || proof.EvidenceHash != a.HistoryScopeHash || proof.EvidenceHash != a.DispatchBudgetScopeHash || !authorContextHash.MatchString(proof.EvidenceHash) {
		return proof, now, domain.ErrAuthority
	}
	return proof, now, nil
}
func (s *AuthorRuntimeBusinessClosureService) CloseUnavailable(ctx context.Context, l domain.AuthorExecutionLocator, cause string) (AuthorRuntimeBusinessClosureOutcome, error) {
	if cause != "source_erased" && cause != "execution_deadline_reached" || domain.ValidateAuthorExecutionLocator(l) != nil {
		return AuthorRuntimeBusinessClosureOutcome{Knowledge: domain.KnownNotCommitted, Outcome: "unknown"}, domain.ErrRoutingInvalid
	}
	return s.closeOwned(ctx, l, cause, nil, nil)
}

// CancelOwned always starts its own actual exec-backed guarded UOW. It must
// never be embedded in the old public callback which already owns op locks.
func (s *AuthorRuntimeBusinessClosureService) CancelOwned(ctx context.Context, l domain.AuthorExecutionLocator, subject identity.Subject, c commerce.PerformanceCancellationCommand) (AuthorRuntimeBusinessClosureOutcome, error) {
	bad := AuthorRuntimeBusinessClosureOutcome{Knowledge: domain.KnownNotCommitted, Outcome: "unknown"}
	if s == nil || !routingDependencyPresent(s.config.Identity) || !routingDependencyPresent(s.config.UserUnitOfWork) || domain.ValidateAuthorExecutionLocator(l) != nil || l.OperationID != c.OperationID || l.Scope != ownerScope(subject) {
		return bad, domain.ErrRoutingInvalid
	}
	checked, e := s.config.Commerce.DecodeCancellation(bytes.Clone(c.CanonicalRequestJSON), c.OperationID, c.IdempotencyKey)
	if e != nil || checked.RequestFingerprint != c.RequestFingerprint {
		return bad, domain.ErrRoutingInvalid
	}
	return s.closeOwned(ctx, l, "user_cancelled", &subject, &checked)
}
func (s *AuthorRuntimeBusinessClosureService) closeOwned(ctx context.Context, l domain.AuthorExecutionLocator, cause string, subject *identity.Subject, cancel *commerce.PerformanceCancellationCommand) (AuthorRuntimeBusinessClosureOutcome, error) {
	out := AuthorRuntimeBusinessClosureOutcome{Knowledge: domain.KnownNotCommitted, Outcome: "unknown"}
	if s == nil || !routingDependencyPresent(s.config.UnitOfWork) || !routingDependencyPresent(s.config.Store) {
		return out, domain.ErrRoutingNotConfigured
	}
	uow := s.config.UnitOfWork
	if subject != nil {
		uow = s.config.UserUnitOfWork
	}
	k, e := uow.Within(ctx, l.Scope, func(tx context.Context) error {
		authorize := func() error {
			if subject == nil {
				return nil
			}
			now, e := s.config.Clock.ReadClock(tx)
			if e != nil {
				return e
			}
			return s.config.Identity.AuthorizeInTransaction(tx, *subject, "AUTHOR", now)
		}
		if e := authorize(); e != nil {
			return e
		}
		terminal, e := s.original(tx, l)
		if e != nil {
			return e
		}
		if terminal != nil {
			if cancel != nil {
				written, e := s.config.Commerce.Cancel(tx, authorGenerationSubjectActor(*subject, "cancellation_create"), *cancel, commerce.ApprovedPerformanceCancellation{})
				if e != nil {
					return e
				}
				terminal = &written.Decision.Body.Terminal
			}
			out.Terminal = terminal
			out.Outcome = "already_terminal"
			return authorize()
		}
		proof, _, e := s.writer(tx, l.Scope, true)
		if e != nil {
			return e
		}
		task, e := s.config.Tasks.ReadTask(tx, l)
		if e != nil {
			return e
		}
		if !authorTaskMetadata(task, l) || task.AuthorityGeneration != proof.Generation || task.AuthorityIdentityHash != proof.EvidenceHash {
			return domain.ErrAuthority
		}
		actor := authorExecutionActor(task)
		// Stage owns the common EXCLUSIVE metadata Gov -> op/control/G/task prefix.
		id, e := newPublicID("decision")
		if e != nil {
			return e
		}
		requested := map[string]any{"kind": cause}
		if cancel != nil {
			requested = map[string]any{"kind": cause, "cancellationCommandKey": cancel.IdempotencyKey, "cancellationRequestFingerprint": cancel.RequestFingerprint, "expectedControlVersion": cancel.Request.ExpectedControlVersion, "authorizationVersion": subject.AuthorizationVersion, "sessionEpoch": subject.SessionEpoch, "subjectExpiresAt": subject.ExpiresAt.UTC().Format(time.RFC3339Nano)}
		}
		causeJSON, e := json.Marshal(requested)
		if e != nil {
			return e
		}
		causeJSON, e = canonical(causeJSON)
		if e != nil {
			return e
		}
		staged, e := s.config.Store.StageAuthorRuntimeBusinessClosure(tx, domain.AuthorRuntimeBusinessClosureStage{Locator: l, ExclusionID: id, CanonicalCauseJSON: causeJSON})
		if e != nil {
			return e
		}
		if staged.TerminalLocated {
			out.Terminal, e = s.original(tx, l)
			if e != nil {
				return e
			}
			if out.Terminal == nil {
				return domain.ErrRoutingInvalid
			}
			if cancel != nil {
				written, e := s.config.Commerce.Cancel(tx, authorGenerationSubjectActor(*subject, "cancellation_create"), *cancel, commerce.ApprovedPerformanceCancellation{})
				if e != nil {
					return e
				}
				out.Terminal = &written.Decision.Body.Terminal
			}
			out.Outcome = "already_terminal"
			return authorize()
		}
		view, e := decodeBusinessExclusion(s.config.Validator, staged.CanonicalExclusionJSON)
		if e != nil {
			return e
		}
		b := view.Body
		if b.OperationID != l.OperationID || b.TaskID != l.TaskID || b.OwnerScopeHash != mustOwnerHash(l.Scope) || b.Cause.Kind != cause || b.AuthorityGeneration != proof.Generation || b.AuthorityIdentityHash != proof.EvidenceHash || b.WriterEvidenceHash != task.WriterEvidenceHash {
			return domain.ErrRoutingInvalid
		}
		actor = commerce.PerformanceTerminalActor{TenantID: l.Scope.TenantID, PrincipalID: l.Scope.PrincipalID, Region: l.Scope.Region, OperationID: l.OperationID, WorkerID: b.Worker.WorkerID, AssignmentID: b.Worker.AssignmentID, WriterID: b.Worker.WriterID, AssignedServiceLogin: b.Worker.AssignedServiceLogin, ControlVersion: b.BeforeControlVersion, Fence: b.ClosedFence, AuthorityGeneration: b.AuthorityGeneration, WriterEvidenceHash: b.WriterEvidenceHash}
		current, e := s.config.Commerce.ReadWorkerCurrent(tx, actor, l.OperationID)
		if e != nil {
			return e
		}
		if current.Terminal != nil || current.Funding.Phase != "OPEN" || current.Admission.AdmissionHash != b.AdmissionContentHash || current.Admission.BindingHash != b.AdmissionRequestFingerprint || current.Control.ControlVersion != b.BeforeControlVersion || current.Control.Fence != b.ClosedFence {
			return domain.ErrRoutingOriginalConflict
		}
		negative, e := businessProofNegative(view)
		if e != nil {
			return e
		}
		approved := commerce.ApprovedPerformanceTerminal{Actor: actor, Admission: current.Admission, Current: current, Kind: "aborted", Negative: &negative, DecisionID: b.ExclusionID}
		var saved commerce.PerformanceTerminal
		if cancel != nil {
			written, e := s.config.Commerce.Cancel(tx, authorGenerationSubjectActor(*subject, "cancellation_create"), *cancel, commerce.ApprovedPerformanceCancellation{Negative: &approved})
			if e != nil {
				return e
			}
			saved = written.Decision.Body.Terminal
		} else {
			saved, e = s.config.Commerce.AbortKnown(tx, actor, approved)
			if e != nil {
				return e
			}
		}
		finished, e := s.config.Store.FinishAuthorRuntimeBusinessClosure(tx, domain.AuthorRuntimeBusinessClosureFinish{Locator: l, ExclusionHash: view.ContentHash, TerminalHash: saved.Metadata.ContentHash})
		if e != nil {
			return e
		}
		if finished.State != "DONE" || finished.TerminalHash == nil || *finished.TerminalHash != saved.Metadata.ContentHash {
			return domain.ErrRoutingInvalid
		}
		tail, _, e := s.writer(tx, l.Scope, false)
		if e != nil {
			return e
		}
		if tail.Generation != proof.Generation || tail.EvidenceHash != proof.EvidenceHash {
			return domain.ErrAuthority
		}
		if e = authorize(); e != nil {
			return e
		}
		out.Terminal = &saved
		out.ExclusionHash = view.ContentHash
		out.Outcome = "aborted"
		return nil
	})
	out.Knowledge = k
	if k != domain.Committed || e != nil {
		out.Terminal = nil
		out.ExclusionHash = ""
		out.Outcome = "unknown"
	}
	return out, e
}
func (s *AuthorRuntimeBusinessClosureService) InspectOriginal(ctx context.Context, l domain.AuthorExecutionLocator) (AuthorRuntimeBusinessClosureOutcome, error) {
	out := AuthorRuntimeBusinessClosureOutcome{Knowledge: domain.KnownNotCommitted, Outcome: "unknown"}
	if s == nil || domain.ValidateAuthorExecutionLocator(l) != nil {
		return out, domain.ErrRoutingInvalid
	}
	k, e := s.config.UnitOfWork.Within(ctx, l.Scope, func(tx context.Context) error {
		var e error
		out.Terminal, e = s.original(tx, l)
		if e != nil {
			return e
		}
		if out.Terminal == nil {
			out.Outcome = "not_located"
		} else {
			out.Outcome = "already_terminal"
		}
		return nil
	})
	out.Knowledge = k
	if k != domain.Committed || e != nil {
		out.Terminal = nil
		out.Outcome = "unknown"
	}
	return out, e
}

func businessProofNegative(view businessExclusionView) (commerce.PerformanceNegativeEvidence, error) {
	b := view.Body
	reason := ""
	switch b.Cause.Kind {
	case "source_erased":
		reason = "source_unavailable"
	case "user_cancelled":
		reason = "user_cancelled"
	case "execution_deadline_reached":
		reason = "budget_exhausted"
	default:
		return commerce.PerformanceNegativeEvidence{}, domain.ErrRoutingInvalid
	}
	negative := commerce.PerformanceNegativeEvidence{PerformanceFundingEvidence: commerce.PerformanceFundingEvidence{OperationID: b.OperationID, AdmissionHash: b.AdmissionContentHash, ControlVersion: b.BeforeControlVersion + 1, Fence: b.ClosedFence, AuthorityGeneration: b.AuthorityGeneration}, ClosedFence: b.ClosedFence, NextFence: b.NextFence, Reason: reason, ExclusionHash: view.ContentHash}
	var e error
	negative.EvidenceHash, e = commerce.PerformanceNegativeEvidenceHash(negative)
	return negative, e
}
