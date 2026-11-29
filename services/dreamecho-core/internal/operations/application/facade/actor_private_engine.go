package facade

import (
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"errors"
	"sort"
	"time"
)

// ActorPrivateStepSnapshot never crosses into a public Runtime as a whole.
// The adapter must construct the public request from its explicitly public
// Context, Certificate and Input members, omitting all private plan metadata.
type ActorPrivateStepSnapshot struct {
	Context     memory.CompiledContext
	Input       memory.SourceContent
	Certificate *ActorPublicCertificate
	Approval    ActorPrivateApproval
	Plan        ActorPrivateCastPlan
	PlanHash    string
	Stage       ActorPrivateStagePlan
	Route       ActorPrivateRuntimeRoute
	DeadlineAt  time.Time
}
type ActorPrivateStepFactory func(ActorPrivateStepSnapshot, DispatchCommand) (DispatchCommand, DispatchAssembler, memory.SourceManifest, error)
type ActorPrivateTurnEngineConfig struct {
	Coordinator      *Service
	Planner          *ActorPrivatePlannerService
	Store            ports.ActorPrivateDispatchStore
	ResolveRuntime   func(ActorPrivateRuntimeRoute) (ActorPrivateRuntimeInvoker, error)
	ResolutionReader ActorPrivateResolutionReader
	PrepareStep      ActorPrivateStepFactory
	Candidates       CandidateBuilder
	Validator        CanonicalValidator
	Deadline         time.Duration
}
type ActorPrivateTurnEngine struct{ config ActorPrivateTurnEngineConfig }

func NewActorPrivateTurnEngine(c ActorPrivateTurnEngineConfig) (*ActorPrivateTurnEngine, error) {
	if c.Coordinator == nil || !c.Coordinator.ready() || !routingDependencyPresent(c.Coordinator.config.ActorPrivateHasher) || c.Planner == nil || !routingDependencyPresent(c.Store) || c.ResolveRuntime == nil || c.PrepareStep == nil || c.Candidates == nil || !routingValidatorConfigured(c.Validator) || c.Deadline <= 0 || c.Deadline > 90*time.Second {
		return nil, domain.ErrActorPrivateUnavailable
	}
	return &ActorPrivateTurnEngine{c}, nil
}

// Process consumes each original quoted stage once. Any existing stage or
// uncertain transaction is original-identity reconciliation, never regeneration.
// The finite planner has no World/Commerce write capability. Only the final
// independently public aggregate enters the existing deterministic TxB path.
func (e *ActorPrivateTurnEngine) Process(ctx context.Context, v Scope, id Identity) (PhaseResult, error) {
	if e == nil {
		return PhaseResult{}, domain.ErrActorPrivateUnavailable
	}
	c := e.config
	s := c.Coordinator
	ctx, cancel := context.WithTimeout(ctx, c.Deadline)
	defer cancel()
	inspected, err := s.InspectOriginalCommit(ctx, v, id)
	if err != nil {
		return PhaseResult{Knowledge: Reconciling}, err
	}
	initial := inspected.Snapshot
	if terminal(initial) {
		return PhaseResult{Knowledge: Committed, Snapshot: initial}, nil
	}
	if initial.Prepared != nil {
		return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, ErrReconciliationRequired
	}
	reconcile := func() (PhaseResult, error) {
		out, e := s.InspectOriginalCommit(ctx, v, id)
		if e != nil {
			return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, e
		}
		if terminal(out.Snapshot) {
			return PhaseResult{Knowledge: Committed, Snapshot: out.Snapshot}, nil
		}
		return PhaseResult{Knowledge: Reconciling, Snapshot: out.Snapshot}, ErrReconciliationRequired
	}
	// Abort only under the existing shared deterministic noncommit barrier. The
	// dedicated SQL terminal guard independently retains any unknown dispatch.
	fail := func(cause error) (PhaseResult, error) {
		if errors.Is(cause, ErrConflict) || errors.Is(cause, ErrDispatchPending) || errors.Is(cause, ErrReconciliationRequired) {
			return reconcile()
		}
		out, e := s.Abort(ctx, v, AbortCommand{Identity: id, DecisionID: engineID("decision", id.TurnID, "actor_private_abort"), AbortDecisionID: engineID("abortdecision", id.TurnID, "actor_private_abort"), OutboxEventID: engineID("event", id.TurnID, "actor_private_abort"), Reason: "FAILED", AutomaticFailure: &AutomaticFailureGuard{owner: s, scope: v, identity: id, fence: initial.Fence, generation: initial.AuthorityGeneration}})
		if e != nil || out.Knowledge != Committed {
			return reconcile()
		}
		return out, cause
	}
	var plan ActorPrivateCastPlan
	var planHash string
	k, err := s.activeWithin(ctx, v, func(tx context.Context) error {
		a, b, t, e := s.lockPhase(tx, v, id)
		if e != nil {
			return e
		}
		if terminal(t) || t.Prepared != nil || a.Generation != initial.AuthorityGeneration || t.Fence != initial.Fence || b.Revision != initial.Accepted.AcceptedRevision || b.ActiveTurnID != id.TurnID {
			return ErrConflict
		}
		plan, planHash, e = c.Store.ReadActorPrivateAcceptedCast(tx, v, domain.Identity(id))
		if e != nil {
			return e
		}
		if plan.Validate(s.config.Now()) != nil {
			return domain.ErrActorPrivateUnavailable
		}
		w, e := s.config.World.Read(tx, worldScope(v))
		if e != nil {
			return e
		}
		roster := map[string]bool{}
		for _, a := range w.PresentCharacterIDs {
			roster[a] = true
		}
		if len(roster) != len(plan.Actors) {
			return domain.ErrActorPrivateUnavailable
		}
		for _, a := range plan.Actors {
			if !roster[a.ActorCharacterID] || a.Mode != "private_then_public" {
				return domain.ErrActorPrivateUnavailable
			}
			if _, e := c.Planner.boundary.ReadCurrentActorApproval(tx, v, domain.Identity(id), a.ActorCharacterID); e != nil {
				return e
			}
			for _, stage := range a.Stages {
				if _, e := c.Store.ReadActorPrivateStage(tx, v, stage.DispatchID); e == nil {
					return ErrDispatchPending
				} else if !errors.Is(e, domain.ErrNotFound) {
					return e
				}
				route, e := c.Store.ReadActorPrivateRuntimeRoute(tx, v, stage.Stage, stage.RouteHash)
				if e != nil {
					return e
				}
				if route.ModelKey != stage.ModelKey || route.OutputRightsHash != stage.OutputRightsHash || route.RuntimeAuthorization.SupplierCurrency != plan.SupplierCurrency || route.RuntimeAuthorization.MaxOutputTokens < stage.MaxOutputTokens || route.RuntimeAuthorization.SupplierUpperBoundMinor < stage.SupplierUpperBoundMinor {
					return domain.ErrActorPrivateUnavailable
				}
				if runtime, e := c.ResolveRuntime(route); e != nil || !routingDependencyPresent(runtime) {
					return domain.ErrActorPrivateUnavailable
				}
			}
		}
		return nil
	})
	if k == Reconciling {
		return reconcile()
	}
	if err != nil {
		return fail(err)
	}
	deadline, _ := ctx.Deadline()
	if plan.ExpiresAt.Before(deadline) {
		deadline = plan.ExpiresAt
	}
	claim, ok := ctx.Value(workerContextKey{}).(workerContext)
	if !ok || claim.token == nil {
		return reconcile()
	}
	if claim.token.job.LeaseUntil.Before(deadline) {
		deadline = claim.token.job.LeaseUntil
	}
	if claim.token.job.DeadlineAt.Before(deadline) {
		deadline = claim.token.job.DeadlineAt
	}
	base := func(actor string, stage ActorPrivateStagePlan) DispatchCommand {
		return DispatchCommand{Identity: id, DispatchID: stage.DispatchID, ProviderCallID: stage.ProviderCallID, StepID: engineID("step", id.TurnID, actor+":"+stage.Stage), ConsumptionOperationID: engineID("operation", id.TurnID, actor+":"+stage.Stage), RouteHash: stage.RouteHash, PlanRevision: 1, CallAttempt: 1, Fence: initial.Fence, AuthorityGeneration: initial.AuthorityGeneration, ExpectedRevision: initial.Accepted.AcceptedRevision, BudgetKind: "NORMAL", ProjectionScope: v}
	}
	execute := func(command DispatchCommand, builder DispatchAssembler, runtime ActorPrivateRuntimeInvoker) (ActorPrivateRuntimeOutcome, error) {
		admission, e := s.AdmitActorPrivateDispatch(ctx, v, command, builder)
		if e != nil || admission.Knowledge != Committed || admission.Permit == nil {
			return ActorPrivateRuntimeOutcome{}, ErrReconciliationRequired
		}
		result, callErr := runtime.Execute(ctx, admission.Permit)
		if result.DispatchID == "" {
			return result, ErrReconciliationRequired
		}
		knowledge, e := s.FinalizeActorPrivateDispatch(ctx, v, id, result, c.Validator)
		if e != nil || knowledge != Committed {
			return result, ErrReconciliationRequired
		}
		if result.Status != "proposed" && routingDependencyPresent(c.ResolutionReader) {
			resolved, proofErr := s.ResolveActorPrivateDispatch(ctx, v, id, result.ProviderCallID, c.ResolutionReader, c.Validator)
			if resolved == Reconciling {
				return result, ErrReconciliationRequired
			}
			if proofErr == nil && resolved == Committed {
				// Original remains consumed. Only the existing deterministic abort
				// may now release its business hold; no replacement call is made.
				return result, domain.ErrActorPrivateRejected
			}
		}
		if result.Status == "unknown" {
			return result, ErrReconciliationRequired
		}
		if callErr != nil || result.Status != "proposed" {
			return result, domain.ErrActorPrivateRejected
		}
		return result, nil
	}
	certificates := map[string]ActorPublicCertificate{}
	for _, actor := range plan.Actors {
		stage := actor.Stages[0]
		var snap ActorPrivateStepSnapshot
		var command DispatchCommand
		var builder DispatchAssembler
		k, err = s.activeWithin(ctx, v, func(tx context.Context) error {
			raw, record, e := c.Planner.Prepare(tx, v, id, plan, actor.ActorCharacterID)
			if e != nil {
				return e
			}
			context, e := actorPrivateCompiled(raw)
			if e != nil {
				return e
			}
			approval, e := c.Planner.boundary.ReadCurrentActorApproval(tx, v, domain.Identity(id), actor.ActorCharacterID)
			if e != nil {
				return e
			}
			if approval.ContextHash != record.ContextHash || approval.ManifestHash != record.ManifestHash {
				return ErrConflict
			}
			route, e := c.Store.ReadActorPrivateRuntimeRoute(tx, v, stage.Stage, stage.RouteHash)
			if e != nil {
				return e
			}
			input, e := s.config.Memory.ReadSourceBody(tx, memoryScope(v), initial.Accepted.InputSourceID)
			if e != nil {
				return e
			}
			until := deadline
			if route.ValidUntil.Before(until) {
				until = route.ValidUntil
			}
			if approval.ValidUntil.Before(until) {
				until = approval.ValidUntil
			}
			snap = ActorPrivateStepSnapshot{Context: context, Input: input, Approval: approval, Plan: plan, PlanHash: planHash, Stage: stage, Route: route, DeadlineAt: until}
			command, builder, _, e = c.PrepareStep(snap, base(actor.ActorCharacterID, stage))
			return e
		})
		if k == Reconciling {
			return reconcile()
		}
		if err != nil {
			return fail(err)
		}
		runtime, err := c.ResolveRuntime(snap.Route)
		if err != nil || !routingDependencyPresent(runtime) {
			return fail(domain.ErrActorPrivateUnavailable)
		}
		result, err := execute(command, builder, runtime)
		if err != nil {
			return fail(err)
		}
		certID, err := newPublicID("publiccert")
		if err != nil {
			return fail(err)
		}
		k, err = s.activeWithin(ctx, v, func(tx context.Context) error {
			cert, e := c.Planner.Declassify(tx, v, id, actor.ActorCharacterID, stage.DispatchID, certID, result.Selection)
			if e == nil {
				certificates[actor.ActorCharacterID] = cert
			}
			return e
		})
		if k == Reconciling {
			return reconcile()
		}
		if err != nil {
			return fail(err)
		}
	}
	// All declassification writes precede all public compilations. This keeps one
	// fresh governance revision and excludes private source closure from receipts.
	type publicStep struct {
		command DispatchCommand
		builder DispatchAssembler
		receipt ActorContextReceipt
		runtime ActorPrivateRuntimeInvoker
	}
	steps := []publicStep{}
	receipts := []ActorContextReceipt{}
	sources := map[string]memory.SourceRef{}
	var governance *memory.GovernanceRevision
	k, err = s.activeWithin(ctx, v, func(tx context.Context) error {
		a, b, t, e := s.lockPhase(tx, v, id)
		if e != nil {
			return e
		}
		if terminal(t) || t.Prepared != nil || a.Generation != initial.AuthorityGeneration || t.Fence != initial.Fence || b.Revision != initial.Accepted.AcceptedRevision || b.ActiveTurnID != id.TurnID {
			return ErrConflict
		}
		input, e := s.config.Memory.ReadSourceBody(tx, memoryScope(v), initial.Accepted.InputSourceID)
		if e != nil {
			return e
		}
		for _, actor := range plan.Actors {
			stage := actor.Stages[1]
			cert := certificates[actor.ActorCharacterID]
			raw, e := c.Planner.PublicInput(tx, v, id, cert)
			if e != nil {
				return e
			}
			var public struct{ ContextPack json.RawMessage }
			if json.Unmarshal(raw, &public) != nil {
				return ErrInvalid
			}
			compiled, e := actorPrivateCompiled(public.ContextPack)
			if e != nil {
				return e
			}
			route, e := c.Store.ReadActorPrivateRuntimeRoute(tx, v, stage.Stage, stage.RouteHash)
			if e != nil {
				return e
			}
			until := deadline
			if route.ValidUntil.Before(until) {
				until = route.ValidUntil
			}
			snap := ActorPrivateStepSnapshot{Context: compiled, Input: input, Certificate: &cert, Stage: stage, Route: route, DeadlineAt: until}
			command, builder, manifest, e := c.PrepareStep(snap, base(actor.ActorCharacterID, stage))
			if e != nil {
				return e
			}
			if governance == nil {
				g := manifest.GovernanceRevision
				governance = &g
			} else if *governance != manifest.GovernanceRevision {
				return ErrConflict
			}
			for _, src := range manifest.Sources {
				if old, exists := sources[src.SourceID]; exists && old != src {
					return ErrConflict
				}
				sources[src.SourceID] = src
			}
			receipt, e := actorPrivatePublicReceipt(public.ContextPack, command, actor.ActorCharacterID, manifest)
			if e != nil {
				return e
			}
			runtime, e := c.ResolveRuntime(route)
			if e != nil || !routingDependencyPresent(runtime) {
				return domain.ErrActorPrivateUnavailable
			}
			if e = c.Store.PrepareActorPrivateStage(tx, ports.ActorPrivateStageRecord{Scope: v, Identity: domain.Identity(id), ActorCharacterID: actor.ActorCharacterID, Stage: stage.Stage, PlanHash: planHash, DispatchID: stage.DispatchID, ProviderCallID: stage.ProviderCallID, ContextHash: command.ContextHash, ManifestHash: manifest.ManifestHash, Fence: initial.Fence, AuthorityGeneration: initial.AuthorityGeneration, State: "PREPARED"}); e != nil {
				return e
			}
			steps = append(steps, publicStep{command, builder, receipt, runtime})
			receipts = append(receipts, receipt)
		}
		return nil
	})
	if k == Reconciling {
		return reconcile()
	}
	if err != nil {
		return fail(err)
	}
	manifest := memory.SourceManifest{Sources: []memory.SourceRef{}, GovernanceRevision: *governance}
	for _, src := range sources {
		manifest.Sources = append(manifest.Sources, src)
	}
	sort.Slice(manifest.Sources, func(i, j int) bool { return manifest.Sources[i].SourceID < manifest.Sources[j].SourceID })
	manifest.ManifestHash = jsonHash(struct {
		Sources    []memory.SourceRef        `json:"sources"`
		Governance memory.GovernanceRevision `json:"governanceRevision"`
	}{manifest.Sources, manifest.GovernanceRevision})
	aggregateContextID, err := newPublicID("context")
	if err != nil {
		return fail(err)
	}
	sourceID := engineID("source", id.TurnID, "candidate")
	lineage := memory.LineagePlan{Identity: memory.LineagePlanIdentity{TurnID: id.TurnID, RunID: id.RunID, CommitKey: id.CommitKey, Fence: initial.Fence, AuthorityGeneration: initial.AuthorityGeneration, PlanRevision: 1}, CandidateSourceID: sourceID, DeliverySourceID: engineID("source", id.TurnID, "commit"), ContextBindingHash: jsonHash(receipts), Sources: manifest.Sources}
	proposals := []json.RawMessage{}
	for _, step := range steps {
		command := step.command
		command.LineagePlan = &lineage
		result, e := execute(command, step.builder, step.runtime)
		if e != nil {
			return fail(e)
		}
		proposal, e := actorPrivatePublicProposal(command, step.receipt, result.Items, c.Validator)
		if e != nil {
			return fail(e)
		}
		proposals = append(proposals, proposal)
	}
	binding := CandidateBinding{Identity: id, CandidateID: engineID("candidate", id.TurnID, "final"), CommitAttemptID: engineID("commitattempt", id.TurnID, "final"), ContextReceiptID: aggregateContextID, ContextHash: jsonHash(receipts), SourceManifestHash: manifest.ManifestHash, ExpectedRevision: initial.Accepted.AcceptedRevision, Fence: initial.Fence, AuthorityGeneration: initial.AuthorityGeneration, PlanRevision: 1}
	raw, err := c.Candidates.BuildCandidate(binding, receipts, proposals, manifest)
	if err != nil {
		return fail(err)
	}
	raw, err = canonical(raw)
	if err != nil {
		return fail(err)
	}
	digest, err := proposalSelfDigest(raw)
	if err != nil {
		return fail(err)
	}
	receiptID := engineID("receipt", id.TurnID, "commit")
	worldEventID := engineID("event", id.TurnID, "world_commit")
	k, err = s.activeWithinAdmission(ctx, v, func(tx context.Context, entry EntryAdmission) error {
		a, b, t, e := s.lockPhase(tx, v, id)
		if e != nil {
			return e
		}
		if terminal(t) || t.Prepared != nil || a.Generation != initial.AuthorityGeneration || t.Fence != initial.Fence || b.Revision != binding.ExpectedRevision || b.ActiveTurnID != id.TurnID {
			return ErrConflict
		}
		if _, e = s.config.Memory.LockGovernance(tx, memoryScope(v)); e != nil {
			return e
		}
		// Existing candidate decoder, presentation policy and World rule preflight
		// approve actual public dialogue before any public stage becomes APPROVED.
		if e = s.preflightPresentation(tx, v, entry, binding, raw, manifest, initial.Accepted.Locale, receiptID, worldEventID); e != nil {
			return e
		}
		if _, e = s.config.Memory.CreateInputSource(tx, memoryScope(v), memory.InputSource{SourceID: sourceID, Kind: "context", BodyHash: hash(raw), Text: string(raw), OriginTurnID: id.TurnID, OriginRunID: id.RunID}); e != nil {
			return e
		}
		for _, src := range manifest.Sources {
			if e = s.config.Memory.AddDependency(tx, memoryScope(v), src.SourceID, sourceID); e != nil {
				return e
			}
		}
		for _, step := range steps {
			if e = c.Store.TransitionActorPrivateStage(tx, v, step.command.DispatchID, "RECEIVED", "APPROVED"); e != nil {
				return e
			}
		}
		return nil
	})
	if k == Reconciling {
		return reconcile()
	}
	if err != nil {
		return fail(err)
	}
	prepared, err := s.Prepare(ctx, v, PrepareCommand{Identity: id, CommitAttemptID: binding.CommitAttemptID, CandidateID: binding.CandidateID, CandidateSourceID: sourceID, CandidateContentHash: hash(raw), ProposalDigest: digest, ManifestID: engineID("manifest", id.TurnID, "final"), ContextReceiptID: aggregateContextID, ContextHash: binding.ContextHash, Sources: manifest.Sources, ManifestGovernanceRevision: governance, ExpectedRevision: binding.ExpectedRevision, Fence: binding.Fence, AuthorityGeneration: binding.AuthorityGeneration})
	if err != nil || prepared.Knowledge != Committed {
		return reconcile()
	}
	committed, err := s.Commit(ctx, v, CommitCommand{Identity: id, CommitAttemptID: binding.CommitAttemptID, ReceiptID: receiptID, WorldEventID: worldEventID, OutboxEventID: engineID("event", id.TurnID, "outbox_commit"), Permit: prepared.Permit})
	if committed.Knowledge == KnownNotCommitted && err != nil {
		return reconcile()
	}
	return committed, err
}

func actorPrivateCompiled(raw json.RawMessage) (memory.CompiledContext, error) {
	var v struct {
		ContextReceipt     struct{ ContextHash string }
		SourceManifest     memory.SourceManifest
		GovernanceRevision memory.GovernanceRevision
	}
	if json.Unmarshal(raw, &v) != nil || !engineHash(v.ContextReceipt.ContextHash) || v.SourceManifest.GovernanceRevision != v.GovernanceRevision {
		return memory.CompiledContext{}, ErrInvalid
	}
	return memory.CompiledContext{JSON: append([]byte(nil), raw...), ContextHash: v.ContextReceipt.ContextHash, SourceManifest: v.SourceManifest, Governance: memory.Governance{Revision: v.GovernanceRevision}}, nil
}
func actorPrivatePublicReceipt(raw json.RawMessage, c DispatchCommand, actor string, m memory.SourceManifest) (ActorContextReceipt, error) {
	var p struct {
		ContextID                 string
		ReadScope, OutputAudience json.RawMessage
		PublicEvidenceGroups      []struct{ GroupID string }
	}
	if json.Unmarshal(raw, &p) != nil {
		return ActorContextReceipt{}, ErrInvalid
	}
	groups := []string{}
	for _, g := range p.PublicEvidenceGroups {
		groups = append(groups, g.GroupID)
	}
	return ActorContextReceipt{StepID: c.StepID, ContextID: p.ContextID, ContextHash: c.ContextHash, ObserverCharacterID: actor, ReadScope: p.ReadScope, OutputAudience: p.OutputAudience, EvidenceGroupIDs: groups, SourceManifest: m}, nil
}
func actorPrivatePublicProposal(c DispatchCommand, r ActorContextReceipt, items json.RawMessage, v CanonicalValidator) (json.RawMessage, error) {
	var values []json.RawMessage
	if json.Unmarshal(items, &values) != nil || len(values) < 1 || len(values) > 32 {
		return nil, domain.ErrActorPrivateRejected
	}
	for _, item := range values {
		var view struct{ Kind, SpeakerCharacterID string }
		if json.Unmarshal(item, &view) != nil || view.Kind != "dialogue" || view.SpeakerCharacterID != r.ObserverCharacterID || v.Validate("#/$defs/DialogueProposal", item) != nil {
			return nil, domain.ErrActorPrivateRejected
		}
	}
	p := map[string]any{"schemaVersion": "1", "candidateId": engineID("candidate", c.Identity.TurnID, c.StepID), "turnId": c.Identity.TurnID, "runId": c.Identity.RunID, "planRevision": 1, "stepId": c.StepID, "expectedWorldRevision": c.ExpectedRevision, "expectedFence": c.Fence, "expectedAuthorityGeneration": c.AuthorityGeneration, "contextId": r.ContextID, "contextHash": r.ContextHash, "outputAudience": r.OutputAudience, "items": values, "sourceManifest": r.SourceManifest, "governanceRevision": r.SourceManifest.GovernanceRevision}
	p["proposalDigest"] = jsonHash(p)
	raw, e := json.Marshal(p)
	if e != nil || v.Validate("#/$defs/AgentProposal", raw) != nil {
		return nil, domain.ErrActorPrivateRejected
	}
	return raw, nil
}
