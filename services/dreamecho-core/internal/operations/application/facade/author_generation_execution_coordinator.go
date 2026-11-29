package facade

import (
	"context"
	"errors"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type AuthorGenerationCoordinatorConfig struct {
	// ExecutionBudget is server-owned; zero preserves the original five minutes.
	ExecutionBudget  time.Duration
	Base             PublicCoreConfig
	Execution        *AuthorExecutionService
	EditorProjection *content.AuthorEditorProjectionService
}

// The public host owns the only UOW. This coordinator does not begin, commit,
// retry, send, or schedule an ephemeral task in place of a durable record.
type AuthorGenerationCoordinator struct {
	config AuthorGenerationCoordinatorConfig
}

func NewAuthorGenerationCoordinator(c AuthorGenerationCoordinatorConfig) (*AuthorGenerationCoordinator, error) {
	budget, e := authorGenerationExecutionBudget(c.ExecutionBudget)
	if e != nil {
		return nil, e
	}
	c.ExecutionBudget = budget
	if c.Execution == nil || c.EditorProjection == nil || c.Base.GenerationSources == nil || c.Base.PerformanceOperations == nil || c.Base.PerformanceQuotes == nil || c.Base.Identity == nil || !c.Base.CustomerPerformance.ready() || c.Base.Coordinator == nil || c.Base.Coordinator.config.Store == nil || c.Base.Coordinator.config.Authority == nil || c.Base.Validator == nil {
		return nil, commerce.ErrPerformanceOperationUnavailable
	}
	return &AuthorGenerationCoordinator{config: c}, nil
}
func authorGenerationExecutionError(e error) error {
	switch {
	case errors.Is(e, domain.ErrAuthorExecutionContextLimit), errors.Is(e, domain.ErrAuthorExecutionUnsupportedParameters):
		return commerce.ErrPerformanceOperationInvalid
	case errors.Is(e, domain.ErrAuthorExecutionConflict):
		return commerce.ErrPerformanceOperationStateConflict
	case errors.Is(e, domain.ErrAuthorExecutionInvalid), errors.Is(e, domain.ErrAuthorExecutionUnavailable):
		return commerce.ErrPerformanceOperationUnavailable
	default:
		return e
	}
}
func authorGenerationReviewedQuote(c commerce.CreateAuthoringPerformanceCommand, q commerce.PerformanceQuoteRecord) error {
	taskHash, e := canonicalHash(mustPolicyJSON(q.Command.Request.Task))
	a := c.Request.Acceptance
	if e != nil || a.QuoteID != q.Result.Quote.Metadata.QuoteID || a.QuoteTag != q.Result.Quote.Metadata.ETag || a.PriceVersion != q.Result.Quote.Terms.Price.PriceVersion || a.TaskHash != taskHash || c.InputHash != q.Command.Request.Task.InputHash || c.InputCanonicalBytes != q.Command.Request.Task.InputCanonicalBytes {
		return commerce.ErrPerformanceOperationConflict
	}
	return nil
}
func authorGenerationSubjectActor(s identity.Subject, intent string) commerce.PerformanceOperationActor {
	return commerce.PerformanceOperationActor{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, RequiredRole: "AUTHOR", SessionEpoch: s.SessionEpoch, AuthorizationVersion: s.AuthorizationVersion, SubjectExpiresAt: s.ExpiresAt.UTC().Format(time.RFC3339Nano), Intent: intent}
}
func (s *AuthorGenerationCoordinator) AdmitAuthorGeneration(ctx context.Context, subject identity.Subject, c commerce.CreateAuthoringPerformanceCommand) error {
	if s == nil {
		return commerce.ErrPerformanceOperationUnavailable
	}
	b := s.config.Base
	if e := b.Identity.AuthorizeInTransaction(ctx, subject, "AUTHOR", time.Now()); e != nil {
		return e
	}
	a := authorGenerationSubjectActor(subject, "operation_create")
	original, e := b.PerformanceOperations.FindAdmissionForCommand(ctx, a, c)
	if e != nil {
		return e
	}
	if original.Located {
		return nil
	}
	quote, e := b.PerformanceOperations.ReadQuoteForAcceptance(ctx, a, c.Request.Acceptance.QuoteID)
	if e != nil {
		return e
	}
	if e = authorGenerationReviewedQuote(c, quote); e != nil {
		return e
	}
	scope := ownerScope(subject)
	if e = b.CustomerPerformance.LockPublishedPolicyRead(ctx, scope); e != nil {
		return e
	}
	catalog, source, e := b.CustomerPerformance.Current(ctx, scope)
	if e != nil {
		return e
	}
	if source == nil {
		return commerce.ErrPerformanceOperationUnavailable
	}
	funding, e := b.PerformanceQuotes.ReadFundingInputs(ctx, chargeActor(PublicRequest{Subject: subject, OperationID: "createAuthoringPerformanceRetailQuote"}, "quote_create", scope, "account_generation"))
	if e != nil {
		return e
	}
	approvedSource, e := approvedPerformanceRetailQuote(catalog, source, funding, quote.Command.Request)
	if e != nil {
		return e
	}
	// Preserve the exact reviewed procurement through admission. Rebuilding
	// the catalog approval must not discard the frozen supplier limits.
	if quote.Result.Quote.Terms.SchemaVersion == "2" {
		plan, err := visualPlanFromQuote(quote.Result, quote.Approval)
		if err != nil || plan.RequiredRole != "AUTHOR" {
			return commerce.ErrPerformanceOperationInvalid
		}
		approvedSource.Procurement, e = capabilityQuoteProcurement(plan)
		if e != nil {
			return e
		}
	}
	operationID, e := newPublicID("perfop")
	if e != nil {
		return e
	}
	sourceID, e := newPublicID("gensource")
	if e != nil {
		return e
	}
	prepared, e := prepareAuthorGenerationContent(ctx, subject, c, quote, b.GenerationSources, s.config.EditorProjection, operationID, sourceID)
	if e != nil {
		return e
	}
	refs := make([]AuthorDirectReference, 0, len(prepared.References))
	for _, r := range prepared.References {
		ref := r.Metadata.Reference
		refs = append(refs, AuthorDirectReference{Source: commerce.PerformanceGenerationSourceReference{OwnerScopeHash: ref.OwnerScopeHash, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ContentHash: ref.ContentHash}, Kind: r.Metadata.Kind, CanonicalPayloadJSON: append([]byte{}, r.CanonicalBody...)})
	}
	task := quote.Command.Request.Task
	preflight, e := s.config.Execution.PreflightInTransaction(ctx, AuthorExecutionPreflightRequest{Scope: scope, SourcePolicy: *source, Capability: task.Selection.Capability, OfferKey: task.Selection.OfferKey, CanonicalInputJSON: append([]byte{}, c.CanonicalInputJSON...), DirectReferences: refs, EditorBaseline: AuthorEditorBaseline{Source: prepared.Baseline.Source, ProjectionKind: prepared.Baseline.ProjectionKind, CanonicalFieldsJSON: append([]byte{}, prepared.Baseline.CanonicalFieldsJSON...)}, Locale: prepared.Locale, CanonicalParametersJSON: append([]byte{}, task.Parameters...)})
	if e != nil {
		return authorGenerationExecutionError(e)
	}
	// The complete context is now validated and budgeted. Only now may INPUT,
	// money/quota admission, and the durable execution task be written together.
	input, e := b.GenerationSources.Write(ctx, prepared.Actor, prepared.Source)
	if e != nil {
		return e
	}
	witness, e := authorGenerationContentWitness(input)
	if e != nil {
		return e
	}
	reservationID, e := newPublicID("reservation")
	if e != nil {
		return e
	}
	assignmentID, e := newPublicID("assignment")
	if e != nil {
		return e
	}
	commitKey, e := newPublicID("commit")
	if e != nil {
		return e
	}
	until := preflight.ValidUntil
	for _, limit := range []time.Time{subject.ExpiresAt, preflight.ClockAt.Add(30 * time.Second)} {
		if until.IsZero() || limit.Before(until) {
			until = limit
		}
	}
	if approvedSource.AdmissionValidUntil != nil && approvedSource.AdmissionValidUntil.Before(until) {
		until = *approvedSource.AdmissionValidUntil
	}
	approvedSource.AuthorityGeneration = preflight.AuthorityEvidence.Generation
	approvedSource.AuthorityEvidenceHash = preflight.AuthorityEvidence.EvidenceHash
	approvedSource.AllowDevelopmentFixtureBenefits = b.PerformanceQuoteFixtureBenefits
	readyEvidence, e := canonicalHash(mustPolicyJSON(map[string]any{"kind": "dreamecho.author.execution.admission_readiness.v1", "ownerScopeHash": c.Request.OwnerScopeHash, "capability": task.Selection.Capability, "offerKey": task.Selection.OfferKey, "configurationHash": preflight.ConfigurationHash, "contextHash": preflight.ContextHash, "contextCanonicalBytes": preflight.ContextCanonicalBytes, "serviceKey": preflight.Service.ServiceKey, "serviceVersion": preflight.Service.Version, "authorityIdentityHash": preflight.AuthorityIdentityHash, "writerEvidenceHash": preflight.AuthorityEvidence.EvidenceHash}))
	if e != nil {
		return e
	}
	control := commerce.PerformanceControlWitness{OperationID: operationID, CommitKey: commitKey, ExecutionDeadlineAt: preflight.ClockAt.Add(s.config.ExecutionBudget).UTC().Format(time.RFC3339Nano), Status: "accepted", ControlVersion: 1, Fence: 1, AuthorityGeneration: preflight.AuthorityEvidence.Generation, WriterID: preflight.Service.WriterID, WorkerID: preflight.Service.WorkerID, AssignmentID: assignmentID, AssignedServiceLogin: preflight.Service.ExecutionLogin, WriterEvidenceHash: preflight.AuthorityEvidence.EvidenceHash}
	approved := commerce.ApprovedPerformanceAdmission{OperationID: operationID, ReservationID: reservationID, QuotePrivateHash: quote.PrivateHash, Source: approvedSource, Input: witness, Readiness: commerce.PerformanceExecutionReadinessWitness{OwnerScopeHash: c.Request.OwnerScopeHash, Capability: task.Selection.Capability, OfferKey: task.Selection.OfferKey, ExecutionKind: preflight.Service.ExecutionKind, ConfigurationHash: preflight.ConfigurationHash, EvidenceHash: readyEvidence, ValidUntil: preflight.ValidUntil.UTC().Format(time.RFC3339Nano)}, Control: control, AdmissionValidUntil: until.UTC().Format(time.RFC3339Nano)}
	written, e := b.PerformanceOperations.Accept(ctx, a, c, approved)
	if e != nil {
		return e
	}
	if written.Admission.Body.OperationID != operationID {
		return commerce.ErrPerformanceOperationStateConflict
	}
	original, e = b.PerformanceOperations.FindAdmissionForCommand(ctx, a, c)
	if e != nil {
		return e
	}
	if !original.Located || original.Record == nil || original.Record.Write.Admission.Body.OperationID != operationID {
		return commerce.ErrPerformanceOperationUnavailable
	}
	if _, e = s.config.Execution.RegisterAcceptedInTransaction(ctx, *original.Record, preflight); e != nil {
		return authorGenerationExecutionError(e)
	}
	return b.Identity.AuthorizeInTransaction(ctx, subject, "AUTHOR", time.Now())
}
func (s *AuthorGenerationCoordinator) CancelAuthorGeneration(ctx context.Context, subject identity.Subject, c commerce.PerformanceCancellationCommand) error {
	if s == nil {
		return commerce.ErrPerformanceOperationUnavailable
	}
	b := s.config.Base
	if e := b.Identity.AuthorizeInTransaction(ctx, subject, "AUTHOR", time.Now()); e != nil {
		return e
	}
	a := authorGenerationSubjectActor(subject, "cancellation_create")
	locator, e := s.config.Execution.LocateInTransaction(ctx, ownerScope(subject), c.OperationID)
	if e != nil {
		return authorGenerationExecutionError(e)
	}
	id, e := newPublicID("decision")
	if e != nil {
		return e
	}
	excluded, e := s.config.Execution.ExcludeUndispatchedInTransaction(ctx, locator, domain.AuthorExecutionExclusionRequest{AuthorExecutionLocator: locator, ExclusionID: id, Reason: "user_cancel_zero_send"})
	if e != nil {
		return authorGenerationExecutionError(e)
	}
	written, e := b.PerformanceOperations.Cancel(ctx, a, c, commerce.ApprovedPerformanceCancellation{Negative: &excluded.Negative})
	if e != nil {
		return e
	}
	if _, e = s.config.Execution.FinalizeCancelledInTransaction(ctx, excluded, written.Decision.Body.Terminal); e != nil {
		return authorGenerationExecutionError(e)
	}
	return b.Identity.AuthorizeInTransaction(ctx, subject, "AUTHOR", time.Now())
}
func (s *AuthorGenerationCoordinator) InspectAuthorGenerationOffers(ctx context.Context, scope Scope, expected CustomerPerformanceCatalog) ([]AuthorGenerationOfferInspection, error) {
	if s == nil {
		return nil, commerce.ErrPerformanceOperationUnavailable
	}
	catalog, source, e := s.config.Base.CustomerPerformance.Current(ctx, scope)
	if e != nil {
		return nil, e
	}
	if catalog.ETag != expected.ETag || catalog.ContentHash != expected.ContentHash || source == nil {
		return nil, commerce.ErrPerformanceOperationUnavailable
	}
	ready, e := s.config.Execution.ReadinessInTransaction(ctx, AuthorExecutionReadinessRequest{Scope: scope, SourcePolicy: *source})
	if e != nil {
		return nil, authorGenerationExecutionError(e)
	}
	out := make([]AuthorGenerationOfferInspection, 0, len(ready.Offers))
	for _, offer := range ready.Offers {
		availability := AuthorGenerationOfferAvailability{Available: offer.Available}
		if offer.Available {
			kind := ready.Service.ExecutionKind
			availability.ExecutionKind = &kind
		} else {
			reason := offer.Reason
			availability.Reason = &reason
		}
		out = append(out, AuthorGenerationOfferInspection{Capability: offer.Capability, OfferKey: offer.OfferKey, Availability: availability})
	}
	return out, nil
}

var _ PublicAuthorGenerationAdmitter = (*AuthorGenerationCoordinator)(nil)
var _ PublicAuthorGenerationCanceller = (*AuthorGenerationCoordinator)(nil)
var _ PublicAuthorGenerationReadinessInspector = (*AuthorGenerationCoordinator)(nil)

func authorGenerationExecutionBudget(v time.Duration) (time.Duration, error) {
	if v == 0 {
		return 5 * time.Minute, nil
	}
	if v < time.Second || v > 5*time.Minute {
		return 0, commerce.ErrPerformanceOperationUnavailable
	}
	return v, nil
}
