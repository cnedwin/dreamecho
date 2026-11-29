package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"time"
)

type AuthorRuntimeServiceConfig struct {
	Execution  *AuthorExecutionService
	Routing    *PerformanceRoutingService
	Store      ports.AuthorRuntimeStore
	SigningKey []byte
}
type AuthorRuntimeService struct{ config AuthorRuntimeServiceConfig }
type AuthorRuntimePreparation struct {
	Knowledge domain.Knowledge
	Original  *domain.RoutingAttempt
	Permit    *AuthorRuntimePermit
}

// No public route/readiness installation occurs here. An explicit deployment
// with a real writer and unique durable consumption is still required per call.
func NewAuthorRuntimeService(c AuthorRuntimeServiceConfig) (*AuthorRuntimeService, error) {
	if c.Execution == nil || c.Routing == nil || !c.Routing.authorRuntime || !routingDependencyPresent(c.Store) || len(c.SigningKey) < 32 {
		return nil, domain.ErrRoutingNotConfigured
	}
	c.SigningKey = bytes.Clone(c.SigningKey)
	return &AuthorRuntimeService{config: c}, nil
}

func (s *AuthorRuntimeService) Prepare(ctx context.Context, cap *AuthorExecutionCapability, actual domain.RoutingOriginalAuthority, rawRouting []byte) (AuthorRuntimePreparation, error) {
	out := AuthorRuntimePreparation{Knowledge: domain.KnownNotCommitted}
	if s == nil || s.config.Execution == nil || s.config.Routing == nil {
		return out, domain.ErrRoutingNotConfigured
	}
	token, e := s.config.Execution.token(cap)
	if e != nil {
		return out, e
	}
	lease := token.lease
	if lease.Scope != routingScope(actual) || lease.OperationID != actual.Anchor.OperationID {
		return out, domain.ErrRoutingInvalid
	}
	d, e := s.config.Routing.codec.DecodeAdmission(rawRouting)
	if e != nil {
		return out, e
	}
	admitted, e := s.config.Routing.Admit(ctx, actual, rawRouting)
	out.Knowledge = admitted.Knowledge
	if e != nil || admitted.Original == nil {
		return out, e
	}
	original := domain.CloneRoutingAttempt(*admitted.Original)
	out.Original = &original
	if !token.started.CompareAndSwap(false, true) {
		return out, domain.ErrRoutingAuthorityLost
	}
	var captured AuthorRuntimeRequest
	inserted := false
	k, e := s.config.Execution.config.BaseUnitOfWork.Within(ctx, lease.Scope, func(tx context.Context) error {
		source, e := s.config.Execution.authorRuntimeSourceInTransaction(tx, lease)
		if e != nil {
			return e
		}
		b := original.Body.Binding
		if b.AttemptNumber != 1 || b.BudgetKind != "normal" || original.Body.ProbeLease != nil || source.Task.ContextHash != d.Request.FrozenSelection.ContextHash || source.ManifestHash != d.Request.FrozenSelection.ManifestHash {
			return domain.ErrRoutingInvalid
		}
		deployment, e := s.config.Store.ReadAuthorRuntimeDeployment(tx, domain.RoutingDeploymentLookup{Identity: b.SelectedDeployment.Identity, Reference: b.SelectedDeployment.Deployment.Reference, AdapterKey: AuthorRuntimeAdapterKey, AdapterVersion: AuthorRuntimeAdapterVersion})
		if e != nil {
			return e
		}
		var task struct {
			Parameters struct{ MaxOutputTokens uint64 }
		}
		if json.Unmarshal(source.CanonicalTaskJSON, &task) != nil || task.Parameters.MaxOutputTokens < 1 || task.Parameters.MaxOutputTokens > deployment.MaxOutputTokens {
			return domain.ErrRoutingBudget
		}
		deadline, e := domain.ParseRoutingTimestamp(b.EffectiveDeadlineAt)
		if e != nil {
			return e
		}
		until := source.ClockAt.Add(120 * time.Second)
		for _, bound := range []time.Time{source.Task.LeaseUntil, source.Task.DeadlineAt, deadline} {
			if bound.Before(until) {
				until = bound
			}
		}
		until, e = s.config.Execution.authorCapabilityInitialUntil(tx, source.Task, until)
		if e != nil {
			return e
		}
		if !source.ClockAt.Before(until) {
			return domain.ErrRoutingDeadlineElapsed
		}
		auth := AuthorRuntimeAuthorization{SchemaVersion: "1", Kind: "dreamecho.author_runtime.text_consumption.v1", Audience: "dreamecho-author-runtime", Permission: "authoring.text.generate", Anchor: b.Anchor, TaskID: source.Task.TaskID, TaskHash: source.Task.TaskHash, ContextHash: source.Task.ContextHash, ContextCanonicalBytes: source.Task.ContextCanonicalBytes, ConfigurationHash: source.Task.ConfigurationHash, DependencyManifestHash: source.ManifestHash, TargetField: source.TargetField, RoutingAttemptID: string(b.AttemptID), DispatchAuthorizationID: string(b.DispatchID), ProviderCallID: string(b.ProviderCallID), ProviderIdempotencyKey: b.ProviderIdempotencyKey, ProviderIdentity: deployment.ProviderIdentity, WorkerID: source.Task.WorkerID, AssignmentID: source.Task.AssignmentID, WriterID: source.Task.WriterID, ControlVersion: source.Task.ControlVersion, ExecutionFence: source.Task.Fence, AuthorityGeneration: source.Task.AuthorityGeneration, BudgetVersion: original.Body.BudgetAfterConsume.BudgetVersion, AttemptNumber: b.AttemptNumber, BudgetKind: string(b.BudgetKind), IssuedAt: source.ClockAt.UTC().Format(time.RFC3339Nano), ExpiresAt: until.UTC().Format(time.RFC3339Nano), AdapterKey: AuthorRuntimeAdapterKey, AdapterVersion: AuthorRuntimeAdapterVersion}
		captured, e = authorRuntimeSeal(s.config.Routing.config.Validator, s.config.SigningKey, source.CanonicalTaskJSON, source.CanonicalContextJSON, auth)
		if e != nil {
			return e
		}
		captured.EndpointBindingHash = b.SelectedDeployment.Deployment.EndpointBindingHash
		inserted, e = s.config.Store.ConsumeAuthorRuntime(tx, domain.AuthorRuntimeConsumption{Scope: lease.Scope, CanonicalRequestJSON: captured.CanonicalJSON, ClaimID: lease.ClaimID, LeaseEpoch: lease.LeaseEpoch})
		if e != nil {
			return e
		}
		_, proof, identity, after, e := s.config.Execution.verifyWriterInTransaction(tx, lease.Scope, false)
		if e != nil {
			return e
		}
		if identity != lease.AuthorityIdentityHash || proof.Generation != lease.AuthorityGeneration || !after.Before(until) {
			return domain.ErrRoutingAuthorityLost
		}
		return nil
	})
	out.Knowledge = k
	if e = routingOutcomeError(k, e); e != nil {
		out.Original = nil
		return out, e
	}
	// This is the actual INSERT result, never the routing audit CreatedHere fact.
	if inserted {
		out.Permit = &AuthorRuntimePermit{request: cloneAuthorRuntimeRequest(captured), owner: s, lease: lease}
	}
	return out, nil
}

type AuthorRuntimeObserved struct {
	Knowledge domain.Knowledge
	Candidate *AuthorRuntimeCandidate
}

// Observe rechecks the real claimed worker and complete governed sources after
// HTTP, then commits metadata only. It does not write a RESULT, prepare funding,
// settle the user, issue a supplier receipt, or classify cost finality.
func (s *AuthorRuntimeService) Observe(ctx context.Context, permit *AuthorRuntimePermit, rawResult []byte) (AuthorRuntimeObserved, error) {
	out := AuthorRuntimeObserved{Knowledge: domain.KnownNotCommitted}
	if s == nil || permit == nil || permit.owner != s || !permit.consumed.Load() {
		return out, domain.ErrRoutingAuthorityLost
	}
	candidate, e := DecodeAuthorRuntimeCandidate(s.config.Routing.config.Validator, rawResult, permit.request)
	if e != nil {
		return out, e
	}
	metadata, e := canonical(mustPolicyJSON(map[string]any{"schemaVersion": "1", "requestHash": permit.request.Authorization.RequestHash, "status": candidate.Status, "candidateHash": func() any {
		if candidate.CandidateHash == "" {
			return nil
		}
		return candidate.CandidateHash
	}(), "resultHash": domain.PerformancePolicyRawHash(candidate.CanonicalResultJSON), "transport": json.RawMessage(candidate.CanonicalTransportJSON)}))
	if e != nil {
		return out, domain.ErrRoutingInvalid
	}
	k, e := s.config.Execution.config.BaseUnitOfWork.Within(ctx, permit.lease.Scope, func(tx context.Context) error {
		source, e := s.config.Execution.authorRuntimeSourceInTransaction(tx, permit.lease)
		if e != nil {
			return e
		}
		if source.Task.ContextHash != permit.request.Authorization.ContextHash || source.Task.TaskHash != permit.request.Authorization.TaskHash || source.ManifestHash != permit.request.Authorization.DependencyManifestHash {
			return domain.ErrRoutingInvalid
		}
		e = s.config.Store.RecordAuthorRuntimeObservation(tx, domain.AuthorRuntimeObservationCommand{Scope: source.Task.Scope, OperationID: source.Task.OperationID, Outcome: candidate.Status, CanonicalObservationJSON: metadata})
		if e != nil {
			return e
		}
		_, proof, identity, _, e := s.config.Execution.verifyWriterInTransaction(tx, permit.lease.Scope, false)
		if e != nil {
			return e
		}
		if identity != permit.lease.AuthorityIdentityHash || proof.Generation != permit.lease.AuthorityGeneration {
			return domain.ErrRoutingAuthorityLost
		}
		return nil
	})
	out.Knowledge = k
	if e = routingOutcomeError(k, e); e != nil {
		return out, e
	}
	out.Candidate = &candidate
	return out, nil
}
