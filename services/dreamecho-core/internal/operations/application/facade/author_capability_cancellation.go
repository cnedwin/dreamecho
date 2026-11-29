package facade

import (
	"bytes"
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"time"
)

// CancelAuthorCapabilityInTransaction uses the caller's already-authorized UOW.
// Only the outer public command may report commit knowledge. Supplier uncertainty
// is retained by the existing business-only closure and its exact SQL fences.
func (s *AuthorRuntimeBusinessClosureService) CancelAuthorCapabilityInTransaction(ctx context.Context, l domain.AuthorExecutionLocator, actual identity.Subject, command commerce.PerformanceCancellationCommand) error {
	if s == nil || !routingDependencyPresent(s.config.Identity) || !routingDependencyPresent(s.config.Store) || domain.ValidateAuthorExecutionLocator(l) != nil || l.OperationID != command.OperationID || l.Scope != ownerScope(actual) {
		return domain.ErrRoutingInvalid
	}
	checked, e := s.config.Commerce.DecodeCancellation(bytes.Clone(command.CanonicalRequestJSON), command.OperationID, command.IdempotencyKey)
	if e != nil || checked.RequestFingerprint != command.RequestFingerprint {
		return domain.ErrRoutingInvalid
	}
	tx := ctx
	subject, cancel := &actual, &checked
	cause := "user_cancelled"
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
		terminal, e = s.original(tx, l)
		if e != nil {
			return e
		}
		if terminal == nil {
			return domain.ErrRoutingInvalid
		}
		if cancel != nil {
			written, e := s.config.Commerce.Cancel(tx, authorGenerationSubjectActor(*subject, "cancellation_create"), *cancel, commerce.ApprovedPerformanceCancellation{})
			if e != nil {
				return e
			}
			terminal = &written.Decision.Body.Terminal
		}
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
	terminal = &saved
	return nil
}

type AuthorCapabilityCancellationStore interface {
	HasAuthorCapabilityInitialDispatch(context.Context, domain.AuthorExecutionLocator) (bool, error)
}
type AuthorCapabilityCoordinator struct {
	*AuthorGenerationCoordinator
	Closure *AuthorRuntimeBusinessClosureService
	Store   AuthorCapabilityCancellationStore
}

func (s *AuthorCapabilityCoordinator) CancelAuthorGeneration(ctx context.Context, subject identity.Subject, c commerce.PerformanceCancellationCommand) error {
	if s == nil || s.AuthorGenerationCoordinator == nil || s.Closure == nil || s.Store == nil {
		return commerce.ErrPerformanceOperationUnavailable
	}
	if e := s.config.Base.Identity.AuthorizeInTransaction(ctx, subject, "AUTHOR", time.Now()); e != nil {
		return e
	}
	l, e := s.config.Execution.LocateInTransaction(ctx, ownerScope(subject), c.OperationID)
	if e != nil {
		return authorGenerationExecutionError(e)
	}
	dispatched, e := s.Store.HasAuthorCapabilityInitialDispatch(ctx, l)
	if e != nil {
		return e
	}
	if !dispatched {
		return s.AuthorGenerationCoordinator.CancelAuthorGeneration(ctx, subject, c)
	}
	return s.Closure.CancelAuthorCapabilityInTransaction(ctx, l, subject, c)
}

var _ PublicAuthorGenerationAdmitter = (*AuthorCapabilityCoordinator)(nil)
var _ PublicAuthorGenerationCanceller = (*AuthorCapabilityCoordinator)(nil)
var _ PublicAuthorGenerationReadinessInspector = (*AuthorCapabilityCoordinator)(nil)

// Called only after the original operation/task exclusive barriers are held.
// Routing metadata alone is not a Runtime send authorization. The terminal
// closes the same fence before that authorization can be consumed later.
func (s *AuthorExecutionService) authorCapabilityUndispatched(ctx context.Context, task domain.AuthorExecutionTask) (bool, error) {
	if s.executionKind() != "production" {
		return !task.HasConsumedDispatch, nil
	}
	h, ok := s.config.Handler.(*authorCapabilityProjection)
	if !ok || h == nil {
		return false, domain.ErrRoutingNotConfigured
	}
	store, ok := h.registry.(AuthorCapabilityCancellationStore)
	if !ok {
		return false, domain.ErrRoutingNotConfigured
	}
	sent, e := store.HasAuthorCapabilityInitialDispatch(ctx, task.AuthorExecutionLocator)
	return !sent, e
}
func (w *AuthorCapabilityExecutionWorker) closeCapabilityUndispatched(ctx context.Context, l domain.AuthorExecutionLocator, reason string) (AuthorExecutionPhaseResult, error) {
	out := AuthorExecutionPhaseResult{Knowledge: domain.KnownNotCommitted}
	k, e := w.config.BaseUnitOfWork.Within(ctx, l.Scope, func(tx context.Context) error {
		// Authority is locked before operation funding and task barriers.
		if _, _, _, _, e := w.verifyWriterInTransaction(tx, l.Scope, true); e != nil {
			return e
		}
		task, e := w.config.Store.LockTask(tx, l)
		if e != nil {
			return e
		}
		now, e := w.config.Store.ReadClock(tx)
		if e != nil {
			return e
		}
		if reason == "budget_exhausted" && now.Before(task.DeadlineAt) {
			return domain.ErrRoutingInvalid
		}
		out, e = w.closeNegativeInTransaction(tx, task, reason)
		return e
	})
	out.Knowledge = k
	if k != domain.Committed || e != nil {
		out.Terminal = nil
		out.Task = domain.AuthorExecutionTask{}
	}
	return out, e
}
