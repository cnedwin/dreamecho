package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"time"
)

type AuthorCapabilityInitialService struct {
	Execution  *AuthorExecutionService
	Store      ports.AuthorCapabilityInitialStore
	Runtime    *AuthorRuntimeService
	Completion *AuthorRuntimeCompletionService
}

type AuthorCapabilityInitialResult struct {
	Result   AuthorRuntimeCompletionResult
	Consumed bool
	Lease    domain.AuthorExecutionLease
	Plan     domain.CapabilityProcurementPlan
}

// Initial keeps the original V1 first-call ledger, guard and PK. It builds a
// request solely from actual accepted task/quote/registry metadata, never from
// caller-supplied route JSON. A pre-existing/unknown routing original is read
// only and cannot regenerate a consumed permit.
func (s *AuthorCapabilityInitialService) Initial(ctx context.Context, cap *AuthorExecutionCapability) (AuthorCapabilityInitialResult, error) {
	out := AuthorCapabilityInitialResult{Result: AuthorRuntimeCompletionResult{Knowledge: domain.KnownNotCommitted, Outcome: "unknown"}}
	if s == nil || s.Execution == nil || s.Execution.executionKind() != "production" || !routingDependencyPresent(s.Store) || s.Runtime == nil || s.Runtime.config.Execution != s.Execution || s.Completion == nil || s.Completion.config.Runtime != s.Runtime {
		return out, domain.ErrRoutingNotConfigured
	}
	token, e := s.Execution.token(cap)
	if e != nil {
		return out, e
	}
	lease := token.lease
	out.Lease = lease
	var request domain.RoutingAdmissionRequest
	var actual domain.RoutingOriginalAuthority
	k, e := s.Execution.config.BaseUnitOfWork.Within(ctx, lease.Scope, func(tx context.Context) error {
		source, e := s.Execution.authorCapabilitySourceInTransaction(tx, lease)
		if e != nil {
			return e
		}
		data, e := s.Store.ReadAuthorCapabilityInitial(tx, lease)
		if e != nil {
			return e
		}
		current, e := s.Execution.config.Commerce.ReadWorkerCurrent(tx, authorExecutionActor(source.Task), lease.OperationID)
		if e != nil {
			return e
		}
		ad, c := current.Admission, current.Control
		b := ad.Write.Admission.Body
		if current.Terminal != nil || ad.AdmissionHash != source.Task.AdmissionHash || data.Frozen.Plan.RequiredRole != "AUTHOR" || !source.ClockAt.Before(data.Frozen.Plan.DeadlineAt) || !source.ClockAt.Before(data.Frozen.Plan.ValidUntil) {
			return domain.ErrRoutingInvalid
		}
		proc, e := capabilityQuoteProcurement(data.Frozen.Plan)
		if e != nil || !jsonEqual(mustPolicyJSON(proc), mustPolicyJSON(ad.Approved.Source.Procurement)) {
			return domain.ErrCapabilityProcurementInvalid
		}
		anchor := domain.RoutingOperationAnchor{Kind: "author_performance_operation", OwnerScopeHash: b.OwnerScopeHash, OperationID: b.OperationID, AdmissionContentHash: ad.AdmissionHash, AdmissionRequestFingerprint: ad.BindingHash, InputSource: domain.RoutingGenerationSourceReference{OwnerScopeHash: b.InputSource.OwnerScopeHash, SourceID: b.InputSource.SourceID, SourceRevision: b.InputSource.SourceRevision, ContentHash: b.InputSource.ContentHash}}
		authority := domain.RoutingAuthorityWitness{WorkerID: c.WorkerID, AssignmentID: c.AssignmentID, WriterID: c.WriterID, AssignedServiceLogin: c.AssignedServiceLogin, OperationControlVersion: c.ControlVersion, OperationFence: c.Fence, AuthorityGeneration: c.AuthorityGeneration, WriterEvidenceHash: c.WriterEvidenceHash}
		actual = domain.RoutingOriginalAuthority{Scope: domain.RoutingOwnerScope{TenantID: lease.Scope.TenantID, PrincipalID: lease.Scope.PrincipalID, Region: lease.Scope.Region}, Anchor: anchor, Authority: authority}
		step, e := newPublicID("step")
		if e != nil {
			return e
		}
		attempt, e := newPublicID("routeattempt")
		if e != nil {
			return e
		}
		dispatch, e := newPublicID("dispatch")
		if e != nil {
			return e
		}
		call, e := newPublicID("providercall")
		if e != nil {
			return e
		}
		consumption, e := newPublicID("operation")
		if e != nil {
			return e
		}
		request = domain.RoutingAdmissionRequest{SchemaVersion: "1", Scope: actual.Scope, Anchor: anchor, ExpectedAuthority: authority, CommandIdempotencyKey: "author-initial-" + attempt, LogicalStepID: step, AttemptID: domain.RoutingAttemptID(attempt), DispatchID: domain.RoutingDispatchID(dispatch), ProviderCallID: domain.RoutingProviderCallID(call), ConsumptionOperationID: consumption, ProviderIdempotencyKey: "dreamecho-provider-" + call, BudgetKind: domain.RoutingBudgetKind("normal"), HealthLocks: data.HealthLocks, FrozenSelection: domain.RoutingFrozenSelection{SchemaVersion: "1", SourcePolicy: data.SourcePolicy, Capability: domain.RoutingAuthorCapability(data.Frozen.Plan.Capability), OfferKey: b.Binding.Task.Selection.OfferKey, ModeKey: nil, Route: data.Route, OrderedModels: data.Models, ConfigurationHash: source.Task.ConfigurationHash, OriginalStartedAt: b.AcceptedAt, OriginalDeadlineAt: c.ExecutionDeadlineAt, InputHash: b.Binding.Task.InputHash, ContextHash: source.Task.ContextHash, ContextCanonicalBytes: source.Task.ContextCanonicalBytes, ManifestHash: source.ManifestHash, GovernedExtraGrantHash: nil}}
		out.Plan = data.Frozen.Plan
		return request.Validate()
	})
	out.Result.Knowledge = k
	if e = routingOutcomeError(k, e); e != nil {
		return out, e
	}
	raw, e := canonical(mustPolicyJSON(request))
	if e != nil {
		return out, e
	}
	prepared, e := s.Runtime.Prepare(ctx, cap, actual, raw)
	out.Result.Knowledge = prepared.Knowledge
	if e != nil {
		return out, e
	}
	if prepared.Permit == nil {
		return out, domain.ErrRoutingOriginalConflict
	}
	out.Consumed = true
	out.Result, e = s.Completion.Run(ctx, prepared.Permit)
	return out, e
}

// Endpoint metadata is exposed for selecting an already configured sender; it
// does not consume or reconstruct the original private one-use grant.
func (p *AuthorRuntimePermit) EndpointBindingHash() string {
	if p == nil {
		return ""
	}
	return p.request.EndpointBindingHash
}

func authorCapabilityWait(ctx context.Context, lease domain.AuthorExecutionLease, backoff uint32) bool {
	delay := time.Duration(backoff) * time.Millisecond
	if delay < 25*time.Millisecond {
		delay = 25 * time.Millisecond
	}
	if delay > 30*time.Second || !time.Now().Add(delay).Before(lease.LeaseUntil) {
		return false
	}
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (s *AuthorExecutionService) authorCapabilityInitialUntil(ctx context.Context, task domain.AuthorExecutionTask, until time.Time) (time.Time, error) {
	if s.executionKind() != "production" {
		return until, nil
	}
	h := s.config.Handler.(*authorCapabilityProjection)
	reader, ok := h.registry.(authorCapabilityQuoteReader)
	if !ok {
		return time.Time{}, domain.ErrRoutingNotConfigured
	}
	current, e := s.config.Commerce.ReadWorkerCurrent(ctx, authorExecutionActor(task), task.OperationID)
	if e != nil {
		return time.Time{}, e
	}
	frozen, e := reader.ReadAuthorCapabilityQuote(ctx, task.Scope, current.Admission.Write.Admission.Body.Quote.Metadata.QuoteID)
	if e != nil {
		return time.Time{}, e
	}
	if len(frozen.Plan.Models) == 0 {
		return time.Time{}, domain.ErrCapabilityProcurementInvalid
	}
	for _, bound := range []time.Time{frozen.Plan.ValidUntil, frozen.Plan.DeadlineAt, frozen.Plan.Models[0].ValidUntil} {
		if bound.Before(until) {
			until = bound
		}
	}
	return until, nil
}
