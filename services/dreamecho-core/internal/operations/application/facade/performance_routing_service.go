package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

func NewPerformanceRoutingService(c PerformanceRoutingServiceConfig) (*PerformanceRoutingService, error) {
	for _, dep := range []any{c.BaseUnitOfWork, c.Store, c.AuthorityStore, c.AuthorityVerifier, c.Commerce, c.AuthorTasks, c.Validator} {
		if !routingDependencyPresent(dep) {
			return nil, domain.ErrRoutingNotConfigured
		}
	}
	return &PerformanceRoutingService{config: c, codec: NewRoutingCodec(c.Validator)}, nil
}
func (s *PerformanceRoutingService) routingReady() bool {
	return s != nil && s.codec != nil && routingDependencyPresent(s.config.BaseUnitOfWork) && routingDependencyPresent(s.config.Store)
}
func (s *PerformanceRoutingService) InspectOriginal(ctx context.Context, actual domain.RoutingOriginalAuthority, q domain.RoutingAttemptOriginalQuery) (RoutingOriginalOutcome, error) {
	out := RoutingOriginalOutcome{Knowledge: domain.KnownNotCommitted}
	if !s.routingReady() {
		return out, domain.ErrRoutingNotConfigured
	}
	actual = domain.CloneRoutingOriginalAuthority(actual)
	q = domain.CloneRoutingAttemptOriginalQuery(q)
	if e := routingReadBinding(actual, q); e != nil {
		return out, e
	}
	var result domain.RoutingAttemptOriginalResult
	k, e := s.config.BaseUnitOfWork.Within(ctx, routingScope(actual), func(tx context.Context) error {
		v, e := s.config.Store.InspectRoutingAttemptOriginal(tx, actual, q)
		if e != nil {
			return e
		}
		result, e = s.routingOriginal(actual, q, v)
		return e
	})
	out.Knowledge = k
	if e = routingOutcomeError(k, e); e != nil {
		return out, e
	}
	out.Result = &result
	return out, nil
}
func (s *PerformanceRoutingService) ReadCurrent(ctx context.Context, actual domain.RoutingOriginalAuthority, q domain.RoutingAttemptOriginalQuery) (RoutingCurrentOutcome, error) {
	out := RoutingCurrentOutcome{Knowledge: domain.KnownNotCommitted}
	if !s.routingReady() {
		return out, domain.ErrRoutingNotConfigured
	}
	actual = domain.CloneRoutingOriginalAuthority(actual)
	q = domain.CloneRoutingAttemptOriginalQuery(q)
	if e := routingReadBinding(actual, q); e != nil {
		return out, e
	}
	var result domain.RoutingAttemptCurrent
	k, e := s.config.BaseUnitOfWork.Within(ctx, routingScope(actual), func(tx context.Context) error {
		v, e := s.config.Store.ReadRoutingAttemptCurrent(tx, actual, q)
		if e != nil {
			return e
		}
		result, e = s.routingCurrent(actual, q, v)
		return e
	})
	out.Knowledge = k
	if e = routingOutcomeError(k, e); e != nil {
		return out, e
	}
	out.Current = &result
	return out, nil
}
func (s *PerformanceRoutingService) Admit(ctx context.Context, actual domain.RoutingOriginalAuthority, raw []byte) (RoutingAdmissionOutcome, error) {
	out := RoutingAdmissionOutcome{Knowledge: domain.KnownNotCommitted}
	if !s.routingReady() {
		return out, domain.ErrRoutingNotConfigured
	}
	actual = domain.CloneRoutingOriginalAuthority(actual)
	d, e := s.codec.DecodeAdmission(raw)
	if e != nil {
		return out, e
	}
	r := d.Request
	q := domain.RoutingAttemptOriginalQuery{SchemaVersion: "1", OwnerScopeHash: r.Anchor.OwnerScopeHash, OperationID: r.Anchor.OperationID, CommandIdempotencyKey: r.CommandIdempotencyKey, AttemptID: r.AttemptID, RequestFingerprint: d.RequestFingerprint}
	out.OriginalQuery = q
	if actual.Scope != r.Scope || actual.Anchor.OperationID != r.Anchor.OperationID {
		return out, domain.ErrRoutingInvalid
	}
	if e = routingReadBinding(actual, q); e != nil {
		return out, e
	}
	var original domain.RoutingAttempt
	created := false
	k, e := s.config.BaseUnitOfWork.Within(ctx, routingScope(actual), func(tx context.Context) error {
		v, e := s.config.Store.InspectRoutingAttemptOriginal(tx, actual, q)
		if e != nil {
			return e
		}
		v, e = s.routingOriginal(actual, q, v)
		if e != nil {
			return e
		}
		if v.Kind == "located" {
			if e = routingReplay(r, *v.Original); e != nil {
				return e
			}
			original = *v.Original
			return nil
		}
		if _, _, ready := s.routingInstalledAdapter(); !ready {
			return domain.ErrRoutingNotConfigured
		}
		// Lock the existing authority row before operation/funding. Verification of
		// fresh facts follows the peer-original recheck, never the first lookup.
		authority, e := s.config.AuthorityStore.Authority(tx, routingScope(actual), true)
		if e != nil {
			return domain.ErrRoutingAuthorityLost
		}
		command := domain.RoutingAdmissionAuthority{RoutingOriginalAuthority: actual, Request: r}
		locked, e := s.config.Store.LockRoutingAttemptPrefix(tx, command)
		if e != nil {
			return e
		}
		peer, e := s.routingOriginal(actual, q, locked.Original)
		if e != nil {
			return e
		}
		if peer.Kind == "located" {
			if e = routingReplay(r, *peer.Original); e != nil {
				return e
			}
			original = *peer.Original
			return nil
		}
		if !routingSameJSON(actual.Anchor, r.Anchor) || actual.Authority != r.ExpectedAuthority || locked.Authority != r.ExpectedAuthority || !routingSameJSON(locked.Anchor, r.Anchor) {
			return domain.ErrRoutingInvalid
		}
		if !routingBudgetValid(r.Anchor, locked.Budget) {
			return domain.ErrRoutingInvalid
		}
		proof, _, e := s.routingVerifyWriter(tx, routingScope(actual), authority)
		if e != nil {
			return e
		}
		if proof.Generation != r.ExpectedAuthority.AuthorityGeneration || proof.EvidenceHash != r.ExpectedAuthority.WriterEvidenceHash {
			return domain.ErrRoutingAuthorityLost
		}
		cfg, e := s.routingAccepted(tx, actual, r)
		if e != nil {
			return e
		}
		descriptor, deploymentKind, _ := s.routingInstalledAdapter()
		if s.authorRuntime && (!s.authorCapabilityInitialAllowed(tx, actual, r) || r.BudgetKind != "normal" || r.PriorAttempt != nil || r.PriorExecutionEvidence != nil) {
			return domain.ErrRoutingNotConfigured
		}
		for _, m := range r.FrozenSelection.OrderedModels {
			if m.Deployment.AdapterKey != descriptor.AdapterKey || m.Deployment.AdapterVersion != descriptor.AdapterVersion || m.Deployment.Deployment.DeploymentKind != deploymentKind || m.Deployment.Deployment.AuthorityIdentityHash != proof.EvidenceHash {
				return domain.ErrRoutingNotConfigured
			}
		}
		candidates, e := s.config.Store.ReadLockedRoutingCandidates(tx, command, r.FrozenSelection, r.HealthLocks)
		if e != nil {
			return e
		}
		now, e := s.config.Store.ReadRoutingClock(tx)
		if e != nil {
			return e
		}
		decision, e := domain.DecideRoutingAttempt(domain.RoutingDecisionInput{Request: r, Candidates: candidates, Budget: locked.Budget, AcceptedConfigurationHash: cfg}, now)
		if e != nil {
			return e
		}
		if s.authorRuntime && !s.authorCapabilityInitialSelectionAllowed(tx, actual, r, decision.Selected) {
			return domain.ErrRoutingFallbackUnsafe
		}
		stored, e := s.config.Store.AppendRoutingAttempt(tx, domain.PreparedRoutingAttempt{Authority: command, CanonicalRequestJSON: append([]byte{}, d.CanonicalRequestJSON...)})
		if e != nil {
			return e
		}
		original, e = s.routingStored(actual, d, decision, stored)
		if e != nil {
			return e
		}
		tail, after, e := s.routingWriter(tx, routingScope(actual), false)
		if e != nil {
			return e
		}
		consumed, e := domain.ParseRoutingTimestamp(original.Body.ConsumedAt)
		if e != nil || consumed.Before(now) || consumed.After(after) || tail.Generation != proof.Generation || tail.EvidenceHash != proof.EvidenceHash {
			return domain.ErrRoutingAuthorityLost
		}
		created = stored.CreatedInThisTransaction
		return nil
	})
	out.Knowledge = k
	if e = routingOutcomeError(k, e); e != nil {
		return out, e
	}
	out.Original = &original
	out.CreatedInThisTransaction = created
	return out, nil
}
