package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"time"
)

func NewAuthorExecutionService(c AuthorExecutionServiceConfig) (*AuthorExecutionService, error) {
	if c.Coordinator == nil || c.Coordinator.config.Store == nil || c.Coordinator.config.Authority == nil || c.BaseUnitOfWork == nil || c.Store == nil || c.Discovery == nil || c.Commerce == nil || c.Content == nil || c.EditorProjection == nil || c.Validator == nil || c.Handler == nil || c.ServiceKey == "" || c.Region == "" || !domain.ValidPerformancePolicyID(c.RunnerID, "worker") || c.LeaseDuration < time.Second || c.LeaseDuration > 90*time.Second {
		return nil, domain.ErrAuthorExecutionUnavailable
	}
	description := c.Handler.Describe()
	expected := NewLocalSyntheticAuthorHandler().Describe()
	if description.HandlerKey != expected.HandlerKey || description.HandlerVersion != expected.HandlerVersion || description.RecipeVersion != expected.RecipeVersion {
		return nil, domain.ErrAuthorExecutionUnavailable
	}
	return &AuthorExecutionService{config: c}, nil
}
func authorExecutionActor(task domain.AuthorExecutionTask) commerce.PerformanceTerminalActor {
	return commerce.PerformanceTerminalActor{TenantID: task.Scope.TenantID, PrincipalID: task.Scope.PrincipalID, Region: task.Scope.Region, OperationID: task.OperationID, WorkerID: task.WorkerID, AssignmentID: task.AssignmentID, WriterID: task.WriterID, AssignedServiceLogin: task.AssignedServiceLogin, ControlVersion: task.ControlVersion, Fence: task.Fence, AuthorityGeneration: task.AuthorityGeneration, WriterEvidenceHash: task.WriterEvidenceHash}
}
func authorTaskMetadata(task domain.AuthorExecutionTask, expected domain.AuthorExecutionLocator) bool {
	if task.AuthorExecutionLocator != expected || domain.ValidateAuthorExecutionLocator(task.AuthorExecutionLocator) != nil || task.TaskVersion < 1 || task.TaskVersion > 9007199254740991 || task.ControlVersion < 1 || task.ControlVersion >= 9007199254740991 || task.Fence < 1 || task.Fence >= 9007199254740991 || task.AuthorityGeneration < 1 || !domain.ValidPerformancePolicyID(task.WorkerID, "worker") || !domain.ValidPerformancePolicyID(task.AssignmentID, "assignment") || !domain.ValidPerformancePolicyID(task.WriterID, "writer") || !authorContextHash.MatchString(task.AdmissionHash) || !authorContextHash.MatchString(task.AdmissionRequestFingerprint) || !authorContextHash.MatchString(task.AuthorityIdentityHash) || !authorContextHash.MatchString(task.WriterEvidenceHash) {
		return false
	}
	return true
}

// Exclusion is established by actual op/task barriers and the independent
// writer, never by the public request's expiry or a caller-provided boolean.
// The caller must finish the known-negative financial terminal in this UOW.
func (s *AuthorExecutionService) ExcludeUndispatchedInTransaction(ctx context.Context, locator domain.AuthorExecutionLocator, request domain.AuthorExecutionExclusionRequest) (AuthorExecutionExclusionResult, error) {
	empty := AuthorExecutionExclusionResult{}
	if s == nil || s.config.Store == nil || s.config.Commerce == nil || domain.ValidateAuthorExecutionLocator(locator) != nil {
		return empty, domain.ErrAuthorExecutionUnavailable
	}
	_, evidence, identity, now, e := s.verifyWriterInTransaction(ctx, locator.Scope, true)
	if e != nil {
		return empty, e
	}
	task, e := s.config.Store.LockTask(ctx, locator)
	if e != nil {
		return empty, e
	}
	if !authorTaskMetadata(task, locator) || task.AuthorityIdentityHash != identity || task.AuthorityGeneration != evidence.Generation || task.WriterEvidenceHash != evidence.EvidenceHash {
		return empty, domain.ErrAuthorExecutionConflict
	}
	if task.State == "DONE" || task.TerminalHash != nil || task.HasConsumedDispatch || task.HasUnknownDispatch || task.HasPrepared || task.LocalAuthorizationHash != nil {
		return empty, domain.ErrAuthorExecutionConflict
	}
	undispatched, e := s.authorCapabilityUndispatched(ctx, task)
	if e != nil {
		return empty, e
	}
	if !undispatched {
		return empty, domain.ErrAuthorExecutionConflict
	}
	reason := request.Reason
	switch reason {
	case "user_cancel_zero_send":
		reason = "user_cancelled"
	case "user_cancelled", "failed_before_dispatch", "source_unavailable", "budget_exhausted":
	default:
		return empty, domain.ErrAuthorExecutionInvalid
	}
	if request.ExclusionID == "" {
		request.ExclusionID, e = newPublicID("decision")
		if e != nil {
			return empty, e
		}
	}
	actor := authorExecutionActor(task)
	current, e := s.config.Commerce.ReadWorkerCurrent(ctx, actor, locator.OperationID)
	if e != nil {
		return empty, e
	}
	if current.Terminal != nil || current.Admission.AdmissionHash != task.AdmissionHash || current.Admission.BindingHash != task.AdmissionRequestFingerprint || current.Control.Status != "accepted" && current.Control.Status != "running" {
		return empty, domain.ErrAuthorExecutionConflict
	}
	request.AuthorExecutionLocator = locator
	request.Kind = "TERMINAL_NEGATIVE"
	request.Reason = reason
	request.ExpectedTaskVersion = task.TaskVersion
	request.ExpectedLeaseEpoch = task.LeaseEpoch
	request.ExpectedClaimID = task.ClaimID
	request.ExpectedRunnerID = task.RunnerID
	request.AuthorityGeneration = evidence.Generation
	request.AuthorityIdentityHash = identity
	request.WriterEvidenceHash = evidence.EvidenceHash
	exclusion, e := s.config.Store.ExcludeUndispatched(ctx, request)
	if e != nil {
		return empty, e
	}
	if exclusion.ExclusionID != request.ExclusionID || exclusion.Kind != "TERMINAL_NEGATIVE" || exclusion.Reason != reason || exclusion.Task.AuthorExecutionLocator != locator || !authorContextHash.MatchString(exclusion.EvidenceHash) || len(exclusion.CanonicalEvidenceJSON) == 0 || domain.PerformancePolicyRawHash(exclusion.CanonicalEvidenceJSON) != exclusion.EvidenceHash {
		return empty, domain.ErrAuthorExecutionConflict
	}
	negative := commerce.PerformanceNegativeEvidence{PerformanceFundingEvidence: commerce.PerformanceFundingEvidence{OperationID: locator.OperationID, AdmissionHash: task.AdmissionHash, ControlVersion: current.Control.ControlVersion + 1, Fence: current.Control.Fence, AuthorityGeneration: evidence.Generation}, ClosedFence: current.Control.Fence, NextFence: current.Control.Fence + 1, Reason: reason, ExclusionHash: exclusion.EvidenceHash}
	negative.EvidenceHash, e = commerce.PerformanceNegativeEvidenceHash(negative)
	if e != nil {
		return empty, e
	}
	_, again, againIdentity, at, e := s.verifyWriterInTransaction(ctx, locator.Scope, false)
	if e != nil || againIdentity != identity || again.Generation != evidence.Generation {
		if e == nil {
			e = domain.ErrAuthorExecutionConflict
		}
		return empty, e
	}
	if at.Before(now) {
		return empty, domain.ErrAuthorExecutionConflict
	}
	approved := commerce.ApprovedPerformanceTerminal{Actor: actor, Admission: current.Admission, Current: current, Kind: "aborted", Negative: &negative, OccurredAt: at.UTC().Format(time.RFC3339Nano)}
	return AuthorExecutionExclusionResult{Task: domain.CloneAuthorExecutionTask(exclusion.Task), Actor: actor, Current: current, Negative: approved, Exclusion: exclusion}, nil
}
func (s *AuthorExecutionService) FinalizeCancelledInTransaction(ctx context.Context, excluded AuthorExecutionExclusionResult, terminal commerce.PerformanceTerminal) (domain.AuthorExecutionTask, error) {
	empty := domain.AuthorExecutionTask{}
	if s == nil || s.config.Store == nil || s.config.Commerce == nil {
		return empty, domain.ErrAuthorExecutionUnavailable
	}
	task := excluded.Task
	if !authorTaskMetadata(task, task.AuthorExecutionLocator) || excluded.Exclusion.Kind != "TERMINAL_NEGATIVE" || excluded.Exclusion.Task.AuthorExecutionLocator != task.AuthorExecutionLocator {
		return empty, domain.ErrAuthorExecutionInvalid
	}
	query := commerce.PerformanceTerminalOriginalQuery{OwnerScopeHash: excluded.Current.Admission.Write.Receipt.OwnerScopeHash, OperationID: task.OperationID, AdmissionContentHash: task.AdmissionHash, AdmissionRequestFingerprint: task.AdmissionRequestFingerprint}
	stored, e := s.config.Commerce.InspectWorkerTerminal(ctx, excluded.Actor, query)
	if e != nil {
		return empty, e
	}
	if !stored.Located || stored.Record == nil || stored.Record.Terminal.Metadata != terminal.Metadata || !jsonEqual(stored.Record.Terminal.Body, terminal.Body) {
		return empty, domain.ErrAuthorExecutionConflict
	}
	var body struct{ Kind, NegativeEvidenceHash string }
	if json.Unmarshal(stored.Record.Terminal.Body, &body) != nil || body.Kind != "aborted" || excluded.Negative.Negative == nil || body.NegativeEvidenceHash != excluded.Negative.Negative.EvidenceHash {
		return empty, domain.ErrAuthorExecutionConflict
	}
	id := excluded.Exclusion.ExclusionID
	result, e := s.config.Store.FinishTask(ctx, domain.AuthorExecutionCompletion{AuthorExecutionLocator: task.AuthorExecutionLocator, ExpectedTaskVersion: task.TaskVersion, ExclusionID: &id, TerminalHash: terminal.Metadata.ContentHash})
	if e != nil {
		return empty, e
	}
	_, proof, identity, _, e := s.verifyWriterInTransaction(ctx, task.Scope, false)
	if e != nil || identity != task.AuthorityIdentityHash || proof.Generation != task.AuthorityGeneration {
		if e == nil {
			e = domain.ErrAuthorExecutionConflict
		}
		return empty, e
	}
	if result.AuthorExecutionLocator != task.AuthorExecutionLocator || result.State != "DONE" || result.TerminalHash == nil || *result.TerminalHash != terminal.Metadata.ContentHash {
		return empty, domain.ErrAuthorExecutionConflict
	}
	return domain.CloneAuthorExecutionTask(result), nil
}
func jsonEqual(a, b []byte) bool {
	left, e := canonical(a)
	if e != nil {
		return false
	}
	right, e := canonical(b)
	return e == nil && string(left) == string(right)
}
