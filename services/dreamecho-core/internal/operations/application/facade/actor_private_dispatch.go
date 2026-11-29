package facade

import (
	"bytes"
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"time"
)

type ActorPrivateRuntimeOutcome = domain.ActorPrivateRuntimeOutcome
type ActorPrivateRuntimeRoute = domain.ActorPrivateRuntimeRoute
type ActorPrivateRuntimeInvoker interface {
	Execute(context.Context, *DispatchPermit) (ActorPrivateRuntimeOutcome, error)
}

// Dedicated full-cast admission. This deliberately shares the actual Core
// authority/worker/World locks, but never consumes the legacy 4+1 counters or
// places private ContextPack sources into the final public delivery lineage.
func (s *Service) AdmitActorPrivateDispatch(ctx context.Context, v Scope, c DispatchCommand, builder DispatchAssembler) (DispatchAdmission, error) {
	out := DispatchAdmission{Knowledge: KnownNotCommitted}
	if !s.ready() || !routingDependencyPresent(s.config.ActorPrivateHasher) || s.worker == nil || builder == nil || c.PlanRevision != 1 || c.CallAttempt != 1 || c.BudgetKind != "NORMAL" || c.ProjectionScope != v {
		return out, domain.ErrActorPrivateUnavailable
	}
	store, ok := s.config.Store.(ports.ActorPrivateDispatchStore)
	if !ok {
		return out, domain.ErrActorPrivateUnavailable
	}
	claim, ok := ctx.Value(workerContextKey{}).(workerContext)
	if !ok || claim.mode != "execution" || claim.token == nil || claim.token.owner != s.worker || claim.token.job.Scope != v || claim.token.job.Identity != domain.Identity(c.Identity) {
		return out, ErrAuthority
	}
	var payload []byte
	var spec domain.DispatchSpec
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		entry, e := s.admitEntry(tx, v)
		if e != nil {
			return e
		}
		authority, e := s.authority(tx, v, true)
		if e != nil {
			return e
		}
		gate, e := s.config.Memory.LockGovernance(tx, memoryScope(v))
		if e != nil {
			return e
		}
		branch, e := s.config.World.LockBranch(tx, worldScope(v))
		if e != nil {
			return e
		}
		turn, e := s.config.Interaction.LockTurn(tx, interactionScope(v), c.Identity)
		if e != nil {
			return e
		}
		if e = s.worker.authorizePhase(tx, v, c.Identity, turn, "execution"); e != nil {
			return e
		}
		if terminal(turn) || turn.Prepared != nil || turn.ExecutionStatus == "RECONCILING" || authority.Generation != c.AuthorityGeneration || turn.AuthorityGeneration != authority.Generation || turn.Fence != c.Fence || branch.ActiveTurnID != c.Identity.TurnID || branch.Revision != c.ExpectedRevision || turn.Accepted.AcceptedRevision != c.ExpectedRevision {
			return ErrConflict
		}
		stage, e := store.ReadActorPrivateStage(tx, v, c.DispatchID)
		if e != nil {
			return e
		}
		if stage.State != "PREPARED" {
			return ErrDispatchPending
		}
		if stage.Identity != domain.Identity(c.Identity) || stage.ContextHash != c.ContextHash || stage.ManifestHash != c.ManifestHash || stage.ProviderCallID != c.ProviderCallID || stage.Fence != c.Fence || stage.AuthorityGeneration != c.AuthorityGeneration {
			return domain.ErrActorPrivateStale
		}
		plan, planHash, e := store.ReadActorPrivateAcceptedCast(tx, v, domain.Identity(c.Identity))
		if e != nil {
			return e
		}
		if plan.Validate(s.config.Now()) != nil || planHash != stage.PlanHash {
			return domain.ErrActorPrivateStale
		}
		var quoted *domain.ActorPrivateStagePlan
		for _, actor := range plan.Actors {
			if actor.ActorCharacterID == stage.ActorCharacterID {
				for _, step := range actor.Stages {
					if step.DispatchID == c.DispatchID {
						copy := step
						quoted = &copy
					}
				}
			}
		}
		if quoted == nil || quoted.Stage != stage.Stage || quoted.RouteHash != c.RouteHash {
			return domain.ErrActorPrivateStale
		}
		route, e := store.ReadActorPrivateRuntimeRoute(tx, v, stage.Stage, c.RouteHash)
		if e != nil {
			return e
		}
		if route.ModelKey != quoted.ModelKey || route.OutputRightsHash != quoted.OutputRightsHash || route.RuntimeAuthorization.WorkerID != claim.token.job.LeaseOwner || route.RuntimeAuthorization.SupplierCurrency != plan.SupplierCurrency || quoted.SupplierUpperBoundMinor > route.RuntimeAuthorization.SupplierUpperBoundMinor || quoted.MaxOutputTokens > route.RuntimeAuthorization.MaxOutputTokens {
			return domain.ErrActorPrivateUnavailable
		}
		if stage.Stage == "private_planner" {
			if c.LineagePlan != nil || c.WorkingInputSourceID != turn.Accepted.InputSourceID {
				return domain.ErrActorPrivateRejected
			}
			gate, e = s.config.Memory.LockActorPrivatePlanningGovernance(tx, memoryScope(v), stage.ActorCharacterID, plan.ReleaseHash)
			if e != nil {
				return e
			}
			if gate.Revision != c.GovernanceRevision {
				return domain.ErrActorPrivateStale
			}
		} else {
			if gate.Revision != c.GovernanceRevision {
				return domain.ErrActorPrivateStale
			}
			if c.LineagePlan == nil || c.WorkingInputSourceID != turn.Accepted.InputSourceID {
				return domain.ErrActorPrivateRejected
			}
			lineage := *c.LineagePlan
			if lineage.Identity != (memory.LineagePlanIdentity{TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, CommitKey: c.Identity.CommitKey, Fence: c.Fence, AuthorityGeneration: c.AuthorityGeneration, PlanRevision: 1}) {
				return domain.ErrActorPrivateStale
			}
			parents := map[string]memory.SourceRef{}
			for _, ref := range lineage.Sources {
				if _, seen := parents[ref.SourceID]; seen {
					return ErrInvalid
				}
				actual, e := s.config.Memory.ReadSource(tx, memoryScope(v), ref.SourceID)
				if e != nil {
					return e
				}
				if actual != ref {
					return ErrConflict
				}
				parents[ref.SourceID] = ref
			}
			for _, ref := range c.Sources {
				if parents[ref.SourceID] != ref {
					return ErrInconsistent
				}
			}
			if _, ok := parents[turn.Accepted.InputSourceID]; !ok {
				return ErrInconsistent
			}
			reserved, e := s.config.Memory.ReserveLineage(tx, memoryScope(v), lineage)
			if e != nil {
				return e
			}
			if reserved.State != "ACTIVE" || reserved.Identity != lineage.Identity {
				return ErrConflict
			}
		}
		requestHash, draft, e := builder.Build(c, DispatchBudget{}, s.config.Now())
		if e != nil {
			return e
		}
		if e = store.BindActorPrivateStageRequest(tx, v, c.DispatchID, requestHash); e != nil {
			return e
		}
		attempt, e := newPublicID("routeattempt")
		if e != nil {
			return e
		}
		job := claim.token.job
		consumed, e := store.ConsumeActorPrivateDispatch(tx, domain.ActorPrivateDispatchConsumption{Scope: v, Identity: domain.Identity(c.Identity), DispatchID: c.DispatchID, ProviderCallID: c.ProviderCallID, AttemptID: attempt, DraftJSON: draft, Job: domain.PlayerTextJobBinding{JobID: job.JobID, ClaimID: job.ClaimID, WorkerID: job.LeaseOwner, LeaseGeneration: job.LeaseGeneration, LeaseServiceVersion: job.LeaseServiceVersion}})
		if e != nil {
			return e
		}
		if e = store.TransitionActorPrivateStage(tx, v, c.DispatchID, "PREPARED", "SENT"); e != nil {
			return e
		}
		payload, e = builder.Seal(draft, consumed)
		if e != nil {
			return e
		}
		spec = domain.DispatchSpec{Identity: domain.Identity(c.Identity), DispatchID: c.DispatchID, ProviderCallID: c.ProviderCallID, StepID: c.StepID, ConsumptionOperationID: c.ConsumptionOperationID, RequestHash: requestHash, RouteHash: c.RouteHash, ManifestHash: c.ManifestHash, ContextHash: c.ContextHash, PlanRevision: 1, CallAttempt: 1, Fence: c.Fence, AuthorityGeneration: c.AuthorityGeneration, BudgetKind: "NORMAL"}
		return s.tailEntry(tx, v, entry)
	})
	out.Knowledge = k
	if e == nil && k == Committed {
		out.Permit = &DispatchPermit{token: &dispatchToken{payload: bytes.Clone(payload), spec: spec}}
	}
	return out, e
}

// Results are original-call evidence. Revocation/lease expiry does not erase a
// provider obligation or authorize another call. Only finite selection metadata
// is retained here; public candidate bodies go through governed Memory later.
func (s *Service) FinalizeActorPrivateDispatch(ctx context.Context, v Scope, id Identity, result ActorPrivateRuntimeOutcome, validator CanonicalValidator) (Knowledge, error) {
	if !s.ready() || s.worker == nil || !routingDependencyPresent(s.config.ActorPrivateHasher) || !routingValidatorConfigured(validator) {
		return KnownNotCommitted, domain.ErrActorPrivateUnavailable
	}
	store, ok := s.config.Store.(ports.ActorPrivateDispatchStore)
	if !ok {
		return KnownNotCommitted, domain.ErrActorPrivateUnavailable
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.worker.evidenceContext(ctx)), 5*time.Second)
	defer cancel()
	return s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if _, e := s.authority(tx, v, true); e != nil {
			return e
		}
		if _, e := s.config.Memory.LockGovernanceMetadata(tx, memoryScope(v)); e != nil {
			return e
		}
		if _, e := s.config.World.LockBranch(tx, worldScope(v)); e != nil {
			return e
		}
		turn, e := s.config.Interaction.LockTurn(tx, interactionScope(v), id)
		if e != nil {
			return e
		}
		if e = s.worker.authorizePhase(tx, v, id, turn, "evidence"); e != nil {
			return e
		}
		stage, e := store.ReadActorPrivateStage(tx, v, result.DispatchID)
		if e != nil {
			return e
		}
		if stage.Identity != domain.Identity(id) || stage.State != "SENT" || stage.ProviderCallID != result.ProviderCallID || stage.RequestHash != result.RequestHash {
			return domain.ErrActorPrivateStale
		}
		body := map[string]any{"schemaVersion": result.SchemaVersion, "status": result.Status, "dispatchId": result.DispatchID, "providerCallId": result.ProviderCallID, "requestHash": result.RequestHash, "transport": result.Transport}
		definition := "ActorPrivateRuntimeResultV1"
		if stage.Stage == "private_planner" {
			body["selection"] = result.Selection
		} else {
			definition = "ActorPublicRuntimeResultV1"
			body["items"] = result.Items
		}
		raw, e := json.Marshal(body)
		if e != nil || validator.Validate("#/$defs/"+definition, raw) != nil {
			return domain.ErrActorPrivateRejected
		}
		selected := ""
		if stage.Stage == "private_planner" && result.Status == "proposed" {
			options, e := store.ReadActorPrivateStageOptions(tx, v, result.DispatchID)
			if e != nil {
				return e
			}
			selection, e := domain.DecodeActorPrivateSelection(result.Selection, options)
			if e != nil {
				return e
			}
			selected = selection.OptionIDs[0]
		}
		responseHash, e := s.config.ActorPrivateHasher.CanonicalHash(raw)
		if e != nil {
			return e
		}
		if e = store.RecordActorPrivateDispatchOutcome(tx, domain.ActorPrivateOutcomeRecord{Scope: v, Identity: domain.Identity(id), DispatchID: result.DispatchID, ProviderCallID: result.ProviderCallID, RequestHash: result.RequestHash, ResponseHash: responseHash, Status: result.Status, SelectedOptionID: selected, Transport: bytes.Clone(result.Transport)}); e != nil {
			return e
		}
		next := "REJECTED"
		if result.Status == "unknown" {
			next = "UNKNOWN"
		} else if result.Status == "proposed" {
			next = "RECEIVED"
			if stage.Stage == "private_planner" {
				if e = store.RecordActorPrivateSelection(tx, v, result.DispatchID, result.Selection); e != nil {
					return e
				}
			}
		}
		return store.TransitionActorPrivateStage(tx, v, result.DispatchID, "SENT", next)
	})
}
