package facade

import (
	"context"
	"crypto/sha256"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type RuntimeStepSnapshot struct {
	Context    memory.CompiledContext
	Input      memory.SourceContent
	IntentJSON []byte
}
type RuntimeInvoker interface {
	Execute(context.Context, *DispatchPermit) (RuntimeExecution, error)
}
type RuntimeStepFactory func(RuntimeStepSnapshot, DispatchCommand) (DispatchCommand, DispatchAssembler, memory.SourceManifest, error)
type TurnEngineConfig struct {
	Coordinator                             *Service
	Runtime                                 RuntimeInvoker
	PlayerText                              *PlayerTextExecutionService
	Candidates                              CandidateBuilder
	PrepareStep                             RuntimeStepFactory
	PolicyVersion, BudgetVersion, RouteHash string
	MaxContextBytes                         int
	Deadline                                time.Duration
}
type TurnEngine struct{ config TurnEngineConfig }

func NewTurnEngine(c TurnEngineConfig) (*TurnEngine, error) {
	if c.Coordinator == nil || !c.Coordinator.ready() || c.Runtime == nil || c.Candidates == nil || c.PrepareStep == nil || !engineHash(c.PolicyVersion) || !engineHash(c.BudgetVersion) || !engineHash(c.RouteHash) || c.MaxContextBytes < 1024 || c.MaxContextBytes > 65536 || c.Deadline <= 0 || c.Deadline > 90*time.Second {
		return nil, ErrInvalid
	}
	return &TurnEngine{c}, nil
}
func engineHash(v string) bool {
	if !strings.HasPrefix(v, "sha256:") || len(v) != 71 || v != strings.ToLower(v) {
		return false
	}
	_, e := hex.DecodeString(v[7:])
	return e == nil
}
func engineID(kind, turn, actor string) string {
	sum := sha256.Sum256([]byte(turn + ":" + actor))
	return "de_" + kind + "_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(sum[:16])
}

// Process executes one original accepted run. It never retries a consumed call,
// replays TxB, or treats a transaction probe's rollback as the original outcome.
// All actors use separate public pre-turn projections; another actor's hidden
// memories and this turn's uncommitted generated prose are never implicit input.
func (e *TurnEngine) Process(ctx context.Context, v Scope, id Identity) (PhaseResult, error) {
	if e == nil {
		return PhaseResult{}, ErrInvalid
	}
	c := e.config
	s := c.Coordinator
	ctx, cancel := context.WithTimeout(ctx, c.Deadline)
	defer cancel()
	inspection, err := s.InspectOriginalCommit(ctx, v, id)
	if err != nil {
		return PhaseResult{Knowledge: Reconciling}, err
	}
	if terminal(inspection.Snapshot) {
		return PhaseResult{Knowledge: Committed, Snapshot: inspection.Snapshot}, nil
	}
	if inspection.Snapshot.Prepared != nil {
		return PhaseResult{Knowledge: Reconciling, Snapshot: inspection.Snapshot}, ErrReconciliationRequired
	}
	initial := inspection.Snapshot
	accepted := initial.Accepted
	var actors []string
	var playerExecution *preparedPlayerTextExecution
	retail := accepted.RetailQuoteID != ""
	if retail && c.PlayerText == nil {
		return e.abortPlayerTextBeforeDispatch(ctx, v, id, initial, ErrPlayerTextBudgetUnavailable)
	}
	initialKnowledge, err := s.activeWithin(ctx, v, func(tx context.Context) error {
		if _, err := s.authority(tx, v, false); err != nil {
			return err
		}
		state, err := s.config.World.Read(tx, worldScope(v))
		if err != nil {
			return err
		}
		if state.Revision != accepted.AcceptedRevision || len(state.PresentCharacterIDs) < 1 || len(state.PresentCharacterIDs) > 128 {
			return ErrConflict
		}
		actors = append([]string(nil), state.PresentCharacterIDs...)
		sort.Strings(actors)
		// The complete scene roster stays in World and each authorized ContextPack.
		// Core deterministically freezes only the current turn speaking subset.
		if len(actors) > 3 {
			start := int(accepted.AcceptedRevision % uint64(len(actors)))
			selected := make([]string, 0, 3)
			for n := 0; n < 3; n++ {
				selected = append(selected, actors[(start+n)%len(actors)])
			}
			actors = selected
			sort.Strings(actors)
		}
		if retail {
			deadline, _ := ctx.Deadline()
			playerExecution, err = c.PlayerText.resolve(tx, s, v, id, initial, actors, deadline)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if retail && initialKnowledge == KnownNotCommitted {
			return e.abortPlayerTextBeforeDispatch(ctx, v, id, initial, err)
		}
		if s.config.EntryGate != nil && knownPlaytestInterruption(err) {
			return e.abortInterruptedBeforeDispatch(ctx, v, id, initial, err)
		}
		return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, err
	}
	if initialKnowledge != Committed {
		return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, ErrReconciliationRequired
	}
	if playerExecution != nil {
		actors = nil
		for _, actor := range playerExecution.budget.Value().Body.Actors {
			actors = append(actors, actor.ActorCharacterID)
		}
		c.PrepareStep = playerExecution.prepare
		c.RouteHash = playerExecution.routeHash
		c.Runtime = playerExecution.owner.config.Runtime
	}
	privateStages := []memory.PrivatePersonaStage{}
	proposals := []json.RawMessage{}
	receipts := []ActorContextReceipt{}
	type preparedRuntimeStep struct {
		command  DispatchCommand
		builder  DispatchAssembler
		manifest memory.SourceManifest
	}
	steps := make([]preparedRuntimeStep, 0, len(actors))
	sources := map[string]memory.SourceRef{}
	var governance *memory.GovernanceRevision
	ownedExecution := false
	reconcile := func() (PhaseResult, error) {
		current, err := s.InspectOriginalCommit(ctx, v, id)
		result := PhaseResult{Knowledge: Reconciling, Snapshot: current.Snapshot}
		if err != nil {
			return result, err
		}
		if terminal(current.Snapshot) {
			result.Knowledge = Committed
			return result, nil
		}
		return result, ErrReconciliationRequired
	}
	failKnown := func(cause error) (PhaseResult, error) {
		if !ownedExecution && retail {
			return e.abortPlayerTextBeforeDispatch(ctx, v, id, initial, cause)
		}
		if !ownedExecution && s.config.EntryGate != nil && knownPlaytestInterruption(cause) {
			return e.abortInterruptedBeforeDispatch(ctx, v, id, initial, cause)
		}
		// A stale/duplicate worker owns no execution simply because it inspected
		// OPEN. Shared-state conflicts are always original-identity inspection.
		if !ownedExecution || errors.Is(cause, ErrConflict) || errors.Is(cause, memory.ErrConflict) || errors.Is(cause, world.ErrConflict) || errors.Is(cause, interaction.ErrPreparedImmutable) || errors.Is(cause, ErrReconciliationRequired) || errors.Is(cause, ErrDispatchPending) {
			return reconcile()
		}
		decision := engineID("decision", id.TurnID, "abort")
		abort := engineID("abortdecision", id.TurnID, "abort")
		event := engineID("event", id.TurnID, "abort")
		// The fresh shared lock barrier establishes known noncommit and fences late
		// candidates before releasing the user's hold. Supplier usage is separate.
		result, err := s.Abort(ctx, v, AbortCommand{Identity: id, DecisionID: decision, AbortDecisionID: abort, OutboxEventID: event, Reason: "FAILED", AutomaticFailure: &AutomaticFailureGuard{owner: s, scope: v, identity: id, fence: initial.Fence, generation: initial.AuthorityGeneration}})
		if err != nil {
			return reconcile()
		}
		return result, cause
	}
	for _, actor := range actors {
		contextID, err := newPublicID("context")
		if err != nil {
			return failKnown(err)
		}
		var snap RuntimeStepSnapshot
		k, err := s.activeWithin(ctx, v, func(tx context.Context) error {
			authority, branch, turn, err := s.lockPhase(tx, v, id)
			if err != nil {
				return err
			}
			if terminal(turn) || turn.Prepared != nil || turn.Fence != initial.Fence || authority.Generation != initial.AuthorityGeneration || branch.ActiveTurnID != id.TurnID || branch.Revision != accepted.AcceptedRevision {
				return ErrConflict
			}
			state, err := s.config.World.Read(tx, worldScope(v))
			if err != nil {
				return err
			}
			visibleItems := []string{}
			for _, item := range state.Inventory {
				if item.Quantity > 0 {
					visibleItems = append(visibleItems, item.ItemID)
				}
			}
			// Allowed actions are possibilities, never proof that this intent is legal;
			// World.ValidateAction remains the deterministic final authority.
			personaPolicy := ""
			relationshipPolicy := ""
			if playerExecution != nil {
				relationshipPolicy = playerExecution.relationshipLearningPolicy
				personaPolicy = playerExecution.personaLearningPolicy
			}
			snap.Context, err = s.config.Memory.Compile(tx, memoryScope(v), memory.CompileCommand{ContextID: contextID, RunID: id.RunID, TurnID: id.TurnID, SceneID: state.SceneID, Role: "actor", Projection: "public", ObserverID: actor, Purpose: "character_response", RelationshipLearningPolicy: relationshipPolicy, PersonaLearningPolicy: personaPolicy, PolicyVersion: c.PolicyVersion, BudgetVersion: c.BudgetVersion, ParticipantCharacterIDs: state.PresentCharacterIDs, World: memory.WorldPerception{SceneID: state.SceneID, WorldRevision: state.Revision, VisibleCharacterIDs: state.PresentCharacterIDs, VisibleItemIDs: visibleItems, AllowedActions: []string{"say", "choose", "explore", "use_item"}, ObservationRefs: []string{}, Sources: []memory.SourceRef{}}, MaxBytes: c.MaxContextBytes})
			if err != nil {
				return err
			}
			snap.Input, err = s.config.Memory.ReadSourceBody(tx, memoryScope(v), accepted.InputSourceID)
			if err != nil {
				return err
			}
			snap.IntentJSON = []byte(snap.Input.Text)
			return nil
		})
		if k == Reconciling {
			return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, ErrReconciliationRequired
		}
		if err != nil {
			return failKnown(err)
		}
		dispatchID := engineID("dispatch", id.TurnID, actor)
		providerID := engineID("providercall", id.TurnID, actor)
		operationID := engineID("operation", id.TurnID, actor)
		command, builder, manifest, err := c.PrepareStep(snap, DispatchCommand{Identity: id, DispatchID: dispatchID, ProviderCallID: providerID, ConsumptionOperationID: operationID, StepID: engineID("step", id.TurnID, actor), RouteHash: c.RouteHash, PlanRevision: 1, CallAttempt: 1, Fence: initial.Fence, AuthorityGeneration: initial.AuthorityGeneration, ExpectedRevision: accepted.AcceptedRevision, BudgetKind: "NORMAL"})
		if err != nil {
			return failKnown(err)
		}
		if playerExecution != nil {
			command.playerText = &playerTextDispatchContext{execution: playerExecution, actor: actor, context: snap.Context}
		}
		if governance == nil {
			g := manifest.GovernanceRevision
			governance = &g
		} else if *governance != manifest.GovernanceRevision {
			return failKnown(ErrConflict)
		}
		for _, source := range manifest.Sources {
			if old, ok := sources[source.SourceID]; ok && old != source {
				return failKnown(ErrConflict)
			}
			sources[source.SourceID] = source
		}
		var projection struct {
			ContextID                 string
			ReadScope, OutputAudience json.RawMessage
			PublicEvidenceGroups      []struct{ GroupID string }
		}
		if json.Unmarshal(snap.Context.JSON, &projection) != nil {
			return failKnown(ErrInvalid)
		}
		groups := []string{}
		for _, group := range projection.PublicEvidenceGroups {
			groups = append(groups, group.GroupID)
		}
		receipts = append(receipts, ActorContextReceipt{StepID: command.StepID, ContextID: projection.ContextID, ContextHash: snap.Context.ContextHash, ObserverCharacterID: actor, ReadScope: projection.ReadScope, OutputAudience: projection.OutputAudience, EvidenceGroupIDs: groups, SourceManifest: manifest})
		steps = append(steps, preparedRuntimeStep{command: command, builder: builder, manifest: manifest})
	}
	manifest := memory.SourceManifest{Sources: []memory.SourceRef{}, GovernanceRevision: *governance}
	for _, source := range sources {
		manifest.Sources = append(manifest.Sources, source)
	}
	sort.Slice(manifest.Sources, func(i, j int) bool { return manifest.Sources[i].SourceID < manifest.Sources[j].SourceID })
	manifest.ManifestHash = jsonHash(struct {
		Sources    []memory.SourceRef        `json:"sources"`
		Governance memory.GovernanceRevision `json:"governanceRevision"`
	}{manifest.Sources, manifest.GovernanceRevision})
	candidateID := engineID("candidate", id.TurnID, "final")
	aggregateContextID, err := newPublicID("context")
	if err != nil {
		return failKnown(err)
	}
	attemptID := engineID("commitattempt", id.TurnID, "final")
	manifestID := engineID("manifest", id.TurnID, "final")
	sourceID := engineID("source", id.TurnID, "candidate")
	// Freeze every actor's authorized source closure before the first send. The
	// same exact topology is reserved atomically with dispatch consumption; later
	// memory writes cannot steal capacity needed for candidate AND delivery.
	lineage := memory.LineagePlan{
		Identity:          memory.LineagePlanIdentity{TurnID: id.TurnID, RunID: id.RunID, CommitKey: id.CommitKey, Fence: initial.Fence, AuthorityGeneration: initial.AuthorityGeneration, PlanRevision: 1},
		CandidateSourceID: sourceID, DeliverySourceID: engineID("source", id.TurnID, "commit"),
		ContextBindingHash: jsonHash(receipts), Sources: manifest.Sources,
	}
	if playerExecution != nil {
		if err = playerTextPlanWindow(s.config.Now(), playerExecution.deadline, len(steps), playerExecution.perCall, playerExecution.owner.config.LocalReserve); err != nil {
			return failKnown(err)
		}
	}
	for _, step := range steps {
		command := step.command
		command.LineagePlan = &lineage
		admission, err := s.AdmitDispatch(ctx, v, command, step.builder)
		if errors.Is(err, memory.ErrLineageCapacity) && admission.Knowledge == KnownNotCommitted && !ownedExecution {
			// A private failure capability is useful only while the original has
			// zero consumed dispatches. Abort rechecks that under its control locks;
			// a concurrent successful dispatcher can never be refunded by this path.
			result, abortErr := s.Abort(ctx, v, AbortCommand{Identity: id, DecisionID: engineID("decision", id.TurnID, "capacity"), AbortDecisionID: engineID("abortdecision", id.TurnID, "capacity"), OutboxEventID: engineID("event", id.TurnID, "capacity"), Reason: "FAILED", AutomaticFailure: &AutomaticFailureGuard{owner: s, scope: v, identity: id, fence: initial.Fence, generation: initial.AuthorityGeneration, beforeDispatch: true}})
			if abortErr != nil {
				return reconcile()
			}
			return result, err
		}
		if err != nil || admission.Knowledge != Committed || admission.Permit == nil {
			if err != nil && admission.Knowledge == KnownNotCommitted && !ownedExecution && retail {
				return failKnown(err)
			}
			if err != nil && admission.Knowledge == KnownNotCommitted && s.config.EntryGate != nil && knownPlaytestInterruption(err) {
				return failKnown(err)
			}
			return reconcile()
		}
		ownedExecution = true
		result, callErr := c.Runtime.Execute(ctx, admission.Permit)
		if result.Outcome.DispatchID == "" {
			return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, ErrReconciliationRequired
		}
		if playerExecution != nil && len(result.TextObservations) > 0 {
			k, observationErr := s.finalizePlayerTextObservation(ctx, v, id, playerExecution, result)
			if observationErr != nil || k != Committed {
				return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, ErrReconciliationRequired
			}
		}
		finalKnowledge, finalErr := s.FinalizeDispatch(ctx, v, result.Outcome)
		if finalErr != nil || finalKnowledge != Committed || result.Outcome.Outcome == "UNKNOWN" {
			return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, ErrReconciliationRequired
		}
		if callErr != nil || result.Status != "proposed" || len(result.Proposals) != 1 {
			return failKnown(ErrInvalid)
		}
		if command.playerText != nil {
			if err := validatePlayerTextRelationshipCandidates(command.playerText.context.JSON, result.Proposals[0]); err != nil {
				return failKnown(fmt.Errorf("public relationship candidate admission: %w", err))
			}
		}
		personaExpected := false
		if command.playerText != nil {
			var header struct{ PersonaLearning json.RawMessage }
			if json.Unmarshal(command.playerText.context.JSON, &header) != nil {
				return failKnown(ErrInvalid)
			}
			personaExpected = len(header.PersonaLearning) > 0
		}
		if personaExpected {
			if len(result.PrivatePersonaResults) != 1 {
				return failKnown(ErrInvalid)
			}
			if err := validatePrivatePersonaResult(command.playerText.context.JSON, result.PrivatePersonaResults[0]); err != nil {
				return failKnown(err)
			}
			privateStages = append(privateStages, memory.PrivatePersonaStage{ObserverID: command.playerText.actor, SourceID: engineID("source", id.TurnID, "private_persona_"+command.playerText.actor), ContextJSON: command.playerText.context.JSON, ResultJSON: result.PrivatePersonaResults[0], Parents: step.manifest.Sources})
		} else if len(result.PrivatePersonaResults) > 0 {
			return failKnown(ErrInvalid)
		}
		proposals = append(proposals, result.Proposals[0])
	}
	binding := CandidateBinding{Identity: id, CandidateID: candidateID, CommitAttemptID: attemptID, ContextReceiptID: aggregateContextID, ContextHash: jsonHash(receipts), SourceManifestHash: manifest.ManifestHash, ExpectedRevision: accepted.AcceptedRevision, Fence: initial.Fence, AuthorityGeneration: initial.AuthorityGeneration, PlanRevision: 1}
	raw, err := c.Candidates.BuildCandidate(binding, receipts, proposals, manifest)
	if err != nil {
		return failKnown(fmt.Errorf("committed candidate construction: %w", err))
	}
	raw, err = canonical(raw)
	if err != nil {
		return failKnown(err)
	}
	digest, err := proposalSelfDigest(raw)
	if err != nil {
		return failKnown(err)
	}
	receiptID := engineID("receipt", id.TurnID, "commit")
	worldEventID := engineID("event", id.TurnID, "world_commit")
	outboxEventID := engineID("event", id.TurnID, "outbox_commit")
	k, err := s.activeWithinAdmission(ctx, v, func(tx context.Context, entry EntryAdmission) error {
		authority, branch, turn, err := s.lockPhase(tx, v, id)
		if err != nil {
			return err
		}
		if terminal(turn) || turn.Prepared != nil || authority.Generation != initial.AuthorityGeneration || turn.Fence != initial.Fence || branch.Revision != accepted.AcceptedRevision || branch.ActiveTurnID != id.TurnID {
			return ErrConflict
		}
		if _, err = s.config.Memory.LockGovernance(tx, memoryScope(v)); err != nil {
			return err
		}
		if err = s.preflightPresentation(tx, v, entry, binding, raw, manifest, accepted.Locale, receiptID, worldEventID); err != nil {
			return err
		}
		if _, err = s.config.Memory.CreateInputSource(tx, memoryScope(v), memory.InputSource{SourceID: sourceID, Kind: "context", BodyHash: hash(raw), Text: string(raw), OriginTurnID: id.TurnID, OriginRunID: id.RunID}); err != nil {
			return err
		}
		for _, source := range manifest.Sources {
			if err = s.config.Memory.AddDependency(tx, memoryScope(v), source.SourceID, sourceID); err != nil {
				return err
			}
		}
		for _, stage := range privateStages {
			stage.Binding = memory.PrivatePersonaBinding{TurnID: id.TurnID, RunID: id.RunID, CommitKey: id.CommitKey, PublicCandidateSourceID: sourceID, Fence: binding.Fence, AuthorityGeneration: binding.AuthorityGeneration, PlanRevision: binding.PlanRevision}
			if err = s.config.Memory.StagePrivatePersona(tx, memoryScope(v), stage); err != nil {
				return fmt.Errorf("private persona stage: %w", err)
			}
		}
		return nil
	})
	if k == Reconciling {
		return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, ErrReconciliationRequired
	}
	if err != nil {
		return failKnown(err)
	}
	prepared, err := s.Prepare(ctx, v, PrepareCommand{Identity: id, CommitAttemptID: attemptID, CandidateID: candidateID, CandidateSourceID: sourceID, CandidateContentHash: hash(raw), ProposalDigest: digest, ManifestID: manifestID, ContextReceiptID: aggregateContextID, ContextHash: binding.ContextHash, Sources: manifest.Sources, ManifestGovernanceRevision: governance, ExpectedRevision: binding.ExpectedRevision, Fence: binding.Fence, AuthorityGeneration: binding.AuthorityGeneration})
	if prepared.Knowledge == Reconciling {
		return prepared, ErrReconciliationRequired
	}
	if err != nil {
		if prepared.Knowledge == KnownNotCommitted && s.config.EntryGate != nil && knownPlaytestInterruption(err) {
			return failKnown(err)
		}
		return reconcile()
	}
	committed, err := s.Commit(ctx, v, CommitCommand{Identity: id, CommitAttemptID: attemptID, ReceiptID: receiptID, WorldEventID: worldEventID, OutboxEventID: outboxEventID, Permit: prepared.Permit})
	if committed.Knowledge == KnownNotCommitted && err != nil {
		return reconcile()
	}
	return committed, err
}
