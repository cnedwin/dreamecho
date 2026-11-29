package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

type AuthorCapabilitySender interface {
	SendAuthorCapability(context.Context, *AuthorCapabilityPermit) ([]byte, error)
}
type AuthorCapabilityConfig struct {
	Enabled          bool
	Execution        *AuthorExecutionService
	Store            ports.AuthorCapabilityStore
	Validator        CanonicalValidator
	Sender           AuthorCapabilitySender
	ResolutionReader ports.CapabilityExecutionResolutionReader
	SigningKey       []byte
}

// Continue makes at most one newly authorized generation. Audit reads resolve
// the original actual call independently; they never replay that call.
func (s *AuthorCapabilityService) Continue(ctx context.Context, lease domain.AuthorExecutionLease) (AuthorRuntimeCompletionResult, error) {
	out := AuthorRuntimeCompletionResult{Knowledge: domain.KnownNotCommitted, Outcome: "unknown"}
	if s == nil || !s.config.Enabled {
		return out, domain.ErrRoutingNotConfigured
	}
	if s.config.ResolutionReader != nil {
		store, ok := s.config.Store.(ports.CapabilityExecutionResolutionStore)
		if !ok {
			return out, domain.ErrRoutingNotConfigured
		}
		var snapshot domain.AuthorCapabilitySnapshot
		k, e := s.config.Execution.config.BaseUnitOfWork.Within(ctx, lease.Scope, func(tx context.Context) error {
			var e error
			snapshot, e = s.config.Store.LockAuthorCapability(tx, lease)
			return e
		})
		out.Knowledge = k
		if e = routingOutcomeError(k, e); e != nil {
			return out, e
		}
		for _, prior := range snapshot.History {
			if prior.Execution != "unknown" {
				continue
			}
			var lookup domain.CapabilityExecutionResolutionLookup
			k, e = s.config.Execution.config.BaseUnitOfWork.Within(ctx, lease.Scope, func(tx context.Context) error {
				var e error
				lookup, e = store.ReadResolutionLookup(tx, lease.Scope, prior.ProviderCallID)
				return e
			})
			if routingOutcomeError(k, e) != nil {
				continue
			}
			raw, e := s.config.ResolutionReader.LookupExecutionResolution(ctx, lookup)
			if e != nil {
				continue
			}
			k, e = s.config.Execution.config.BaseUnitOfWork.Within(ctx, lease.Scope, func(tx context.Context) error {
				current, e := store.ReadResolutionLookup(tx, lease.Scope, prior.ProviderCallID)
				if e != nil {
					return e
				}
				now, e := s.config.Execution.config.Store.ReadClock(tx)
				if e != nil {
					return e
				}
				proof, e := domain.VerifyCapabilityExecutionResolution(s.config.Validator, canonical, raw, current.Authority, current.Binding, now)
				if e != nil {
					return e
				}
				return store.RecordExecutionResolution(tx, lease.Scope, proof)
			})
			if k == domain.Reconciling {
				return AuthorRuntimeCompletionResult{Knowledge: k, Outcome: "unknown"}, routingOutcomeError(k, e)
			}
		}
	}
	prepared, e := s.Prepare(ctx, lease)
	out.Knowledge = prepared.Knowledge
	if e != nil {
		return out, e
	}
	if prepared.Permit == nil {
		return out, domain.ErrRoutingOriginalConflict
	}
	return s.Run(ctx, prepared.Permit)
}

type AuthorCapabilityService struct{ config AuthorCapabilityConfig }
type AuthorCapabilityPrepared struct {
	Knowledge domain.Knowledge
	Permit    *AuthorCapabilityPermit
}

func NewAuthorCapabilityService(c AuthorCapabilityConfig) (*AuthorCapabilityService, error) {
	if c.Enabled && (c.Execution == nil || c.Execution.executionKind() != "production" || !routingDependencyPresent(c.Store) || !routingDependencyPresent(c.Validator) || !routingDependencyPresent(c.Sender) || len(c.SigningKey) < 32 || len(c.SigningKey) > 64) {
		return nil, domain.ErrRoutingNotConfigured
	}
	c.SigningKey = bytes.Clone(c.SigningKey)
	return &AuthorCapabilityService{config: c}, nil
}

// authorCapabilityObjectHash preserves RFC8785 hashing of the original object,
// and propagates encoding/canonicalization failures instead of inventing a hash.
func authorCapabilityObjectHash(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return canonicalHash(raw)
}

// Called by the quote coordinator after IssueQuote and before its UOW commits.
// The earlier quoted terms already include the complete pool, models and bounds.
func (s *AuthorCapabilityService) FreezeQuoteInTransaction(ctx context.Context, scope Scope, quote commerce.PerformanceQuoteWrite, plan domain.CapabilityProcurementPlan, backends []domain.AuthorCapabilityBackend) error {
	if s == nil || !s.config.Enabled || plan.RequiredRole != "AUTHOR" || (plan.Capability != "ugc_text" && plan.Capability != "ugc_tags") || plan.Validate() != nil || len(backends) != len(plan.Models) || plan.Pool.ReadOnlyPollCallLimit != 0 {
		return domain.ErrRoutingNotConfigured
	}
	terms, e := capabilityQuoteProcurement(plan)
	if e != nil || quote.Quote.Metadata.QuoteID != plan.QuoteID || quote.Quote.Metadata.ContentHash != plan.QuoteContentHash || quote.Quote.Terms.Price.ChargeUnits.String() != plan.UserChargeUnits || !jsonEqual(mustPolicyJSON(terms), mustPolicyJSON(quote.Quote.Terms.Procurement)) {
		return domain.ErrCapabilityProcurementInvalid
	}
	for i, b := range backends {
		if !jsonEqual(mustPolicyJSON(b.Model), mustPolicyJSON(plan.Models[i])) || b.MaxOutputTokens < 1 || b.MaxCallsPerMinute < 1 {
			return domain.ErrCapabilityProcurementInvalid
		}
	}
	planHash, e := authorCapabilityObjectHash(plan)
	if e != nil {
		return e
	}
	return s.config.Store.StoreAuthorCapabilityQuote(ctx, domain.AuthorCapabilityFrozenQuote{Scope: scope, Plan: plan, PlanHash: planHash, Backends: backends, QuoteJSON: mustPolicyJSON(quote)})
}

// A follow-on attempt consumes a fresh call only under the original claimed
// AUTHOR lease. Inspection of first dispatch or unknown COMMIT cannot mint it.
func (s *AuthorCapabilityService) Prepare(ctx context.Context, lease domain.AuthorExecutionLease) (AuthorCapabilityPrepared, error) {
	out := AuthorCapabilityPrepared{Knowledge: domain.KnownNotCommitted}
	if s == nil || !s.config.Enabled || domain.ValidateAuthorExecutionLocator(lease.AuthorExecutionLocator) != nil {
		return out, domain.ErrRoutingNotConfigured
	}
	var request AuthorCapabilityRequest
	inserted := false
	k, e := s.config.Execution.config.BaseUnitOfWork.Within(ctx, lease.Scope, func(tx context.Context) error {
		source, e := s.config.Execution.authorCapabilitySourceInTransaction(tx, lease)
		if e != nil {
			return e
		}
		snapshot, e := s.config.Store.LockAuthorCapability(tx, lease)
		if e != nil {
			return e
		}
		p, first := snapshot.Plan, snapshot.First
		planHash, hashErr := authorCapabilityObjectHash(p)
		if hashErr != nil {
			return hashErr
		}
		if p.Validate() != nil || p.RequiredRole != "AUTHOR" || len(snapshot.History) < 1 || len(snapshot.Health) != len(p.Models) || len(snapshot.Backends) != len(p.Models) || first.OperationID != lease.OperationID || first.TaskID != lease.TaskID || snapshot.PlanHash != planHash {
			return domain.ErrCapabilityFallbackUnproven
		}
		var original AuthorRuntimeAuthorization
		if json.Unmarshal(snapshot.FirstAuthorizationJSON, &original) != nil || original.Anchor.OperationID != lease.OperationID || original.TaskID != lease.TaskID || original.ContextHash != source.Task.ContextHash || original.TaskHash != source.Task.TaskHash || original.DependencyManifestHash != source.ManifestHash || original.ProviderCallID != first.ProviderCallID || original.DispatchAuthorizationID != first.DispatchID || original.RequestHash != first.RequestHash || original.AttemptNumber != 1 || original.BudgetKind != "normal" {
			return domain.ErrCapabilityFallbackUnproven
		}
		if p.InputHash != original.Anchor.InputSource.ContentHash || p.OwnerScopeHash != original.Anchor.OwnerScopeHash {
			return domain.ErrCapabilityProcurementInvalid
		}
		health := make([]domain.CapabilityCircuitWitness, len(snapshot.Health))
		for i, h := range snapshot.Health {
			m := p.Models[i]
			if h.Identity.TenantID != lease.Scope.TenantID || h.Identity.Region != lease.Scope.Region || h.Identity.Capability != p.Capability || h.Identity.ProviderProfileKey != m.ProviderProfileKey || h.Identity.DeploymentID != m.DeploymentID {
				return domain.ErrCapabilityFallbackUnproven
			}
			health[i] = domain.CapabilityCircuitWitness{ModelIndex: uint32(i), Revision: h.Revision, Generation: h.Generation, State: h.State, CooldownUntil: h.CooldownUntil, ProbeID: h.ProbeCallID}
		}
		decision, e := domain.DecideCapabilityProcurementWithHealth(p, snapshot.PlanHash, snapshot.History, health, snapshot.ClockAt)
		if e != nil {
			return e
		}
		if decision.AttemptNumber < 2 {
			return domain.ErrCapabilityFallbackUnproven
		}
		backend := snapshot.Backends[decision.ModelIndex]
		model := p.Models[decision.ModelIndex]
		var task struct {
			Parameters struct{ MaxOutputTokens uint64 }
		}
		if json.Unmarshal(source.CanonicalTaskJSON, &task) != nil || task.Parameters.MaxOutputTokens < 1 || task.Parameters.MaxOutputTokens > backend.MaxOutputTokens || !jsonEqual(mustPolicyJSON(model), mustPolicyJSON(backend.Model)) {
			return domain.ErrRoutingBudget
		}
		call, e := newPublicID("providercall")
		if e != nil {
			return e
		}
		dispatch, e := newPublicID("dispatch")
		if e != nil {
			return e
		}
		attempt, e := newPublicID("routeattempt")
		if e != nil {
			return e
		}
		next, e := domain.ConsumeCapabilityHealth(snapshot.Health[decision.ModelIndex], p.CircuitPolicy, call, backend.MaxCallsPerMinute, snapshot.ClockAt)
		if e != nil {
			return e
		}
		until := mediaLeaseLimit(snapshot.ClockAt, source.Task.LeaseUntil, source.Task.DeadlineAt, p.DeadlineAt, p.ValidUntil, model.ValidUntil, snapshot.ClockAt.Add(120*time.Second))
		if !snapshot.ClockAt.Before(until) {
			return domain.ErrRoutingDeadlineElapsed
		}
		firstHash, e := authorCapabilityObjectHash(first)
		if e != nil {
			return e
		}
		a := AuthorCapabilityAuthorization{SchemaVersion: "2", Kind: "dreamecho.author_capability.text_consumption.v2", Audience: "dreamecho-author-capability-runtime", Permission: "authoring.text.generate", Anchor: original.Anchor, TaskID: source.Task.TaskID, TaskHash: source.Task.TaskHash, ContextHash: source.Task.ContextHash, ContextCanonicalBytes: source.Task.ContextCanonicalBytes, ConfigurationHash: source.Task.ConfigurationHash, DependencyManifestHash: source.ManifestHash, TargetField: source.TargetField, RoutingAttemptID: attempt, DispatchAuthorizationID: dispatch, ProviderCallID: call, ProviderIdempotencyKey: "dreamecho-provider-" + call, ProviderIdentity: model.ProviderIdentity, WorkerID: source.Task.WorkerID, AssignmentID: source.Task.AssignmentID, WriterID: source.Task.WriterID, ControlVersion: source.Task.ControlVersion, ExecutionFence: source.Task.Fence, AuthorityGeneration: source.Task.AuthorityGeneration, BudgetVersion: snapshot.PlanHash, AttemptNumber: uint64(decision.AttemptNumber), BudgetKind: decision.BudgetKind, IssuedAt: snapshot.ClockAt.UTC().Format(time.RFC3339Nano), ExpiresAt: until.UTC().Format(time.RFC3339Nano), AdapterKey: AuthorCapabilityAdapterKey, AdapterVersion: AuthorCapabilityAdapterVersion, PlanHash: snapshot.PlanHash, FirstDispatchHash: firstHash, ModelIndex: decision.ModelIndex, ProviderProfileKey: model.ProviderProfileKey, ProviderModelKey: model.ProviderModelKey, ProviderConfigurationHash: model.ConfigurationHash, DeploymentID: model.DeploymentID, DeploymentRevision: model.DeploymentRevision, PhysicalBindingHash: model.PhysicalBindingHash, ClaimID: lease.ClaimID, LeaseEpoch: lease.LeaseEpoch}
		request, e = authorCapabilitySeal(s.config.Validator, s.config.SigningKey, source.CanonicalTaskJSON, source.CanonicalContextJSON, a, p, first)
		if e != nil {
			return e
		}
		request.EndpointBindingHash = backend.EndpointBindingHash
		inserted, e = s.config.Store.ConsumeAuthorCapability(tx, domain.AuthorCapabilityConsumption{Lease: lease, CanonicalRequestJSON: request.CanonicalJSON, Health: next})
		if e != nil {
			return e
		}
		_, proof, identity, now, e := s.config.Execution.verifyWriterInTransaction(tx, lease.Scope, false)
		if e != nil {
			return e
		}
		if identity != lease.AuthorityIdentityHash || proof.Generation != lease.AuthorityGeneration || !now.Before(until) {
			return domain.ErrRoutingAuthorityLost
		}
		return nil
	})
	out.Knowledge = k
	if e = routingOutcomeError(k, e); e != nil {
		return out, e
	}
	if inserted {
		out.Permit = &AuthorCapabilityPermit{request: cloneAuthorCapabilityRequest(request), owner: s, lease: lease}
	}
	return out, nil
}
