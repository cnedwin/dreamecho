package facade

import (
	"bytes"
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"sync/atomic"
	"time"
)

type DispatchSpec = domain.DispatchSpec
type DispatchBudget = domain.DispatchBudget
type DispatchOutcome = domain.DispatchOutcome

var ErrDispatchPending = domain.ErrDispatchPending

type DispatchCommand struct {
	Identity                                                                Identity
	ProjectionScope                                                         Scope
	ProjectionPrincipalID                                                   string
	WorkingInputSourceID                                                    string
	DispatchID, ProviderCallID, StepID, ConsumptionOperationID              string
	RouteHash, ManifestHash, ContextHash                                    string
	PlanRevision, CallAttempt, Fence, AuthorityGeneration, ExpectedRevision uint64
	BudgetKind                                                              string
	Sources                                                                 []memory.SourceRef
	GovernanceRevision                                                      memory.GovernanceRevision
	LineagePlan                                                             *memory.LineagePlan
	playerText                                                              *playerTextDispatchContext
}

// DispatchAssembler is a pure local serializer/signing port. It must not perform
// network calls, acquire connections or mutate business state inside this UoW.
// Build binds the real post-consumption counters; Seal adds the actual send marker.
type DispatchAssembler interface {
	Build(DispatchCommand, DispatchBudget, time.Time) (requestHash string, draft []byte, err error)
	Seal(draft []byte, consumedAt time.Time) (payload []byte, err error)
}
type DispatchAdmission struct {
	Knowledge Knowledge
	Permit    *DispatchPermit
}
type DispatchPermit struct{ token *dispatchToken }
type dispatchToken struct {
	consumed atomic.Bool
	payload  []byte
	spec     domain.DispatchSpec
}
type DispatchPayload struct {
	Payload []byte
	Spec    DispatchSpec
}

// Consume cannot mint or reset a permit. A copy shares the same private token.
func (p *DispatchPermit) Consume() (DispatchPayload, error) {
	if p == nil || p.token == nil || !p.token.consumed.CompareAndSwap(false, true) {
		return DispatchPayload{}, ErrConflict
	}
	return DispatchPayload{Payload: bytes.Clone(p.token.payload), Spec: p.token.spec}, nil
}

func (s *Service) AdmitDispatch(ctx context.Context, v Scope, c DispatchCommand, builder DispatchAssembler) (DispatchAdmission, error) {
	out := DispatchAdmission{Knowledge: KnownNotCommitted}
	if !s.ready() || builder == nil || c.LineagePlan == nil || c.PlanRevision != 1 || c.CallAttempt != 1 || c.Fence == 0 || c.AuthorityGeneration == 0 || (c.BudgetKind != "NORMAL" && c.BudgetKind != "EXTRA") {
		return out, ErrInvalid
	}
	if c.ProjectionScope.TenantID != v.TenantID || c.ProjectionScope.InstanceID != v.InstanceID || c.ProjectionScope.BranchID != v.BranchID || (c.ProjectionPrincipalID != "" && c.ProjectionPrincipalID != v.PrincipalID) {
		return out, ErrInvalid
	}
	store, ok := s.config.Store.(ports.DispatchStore)
	if !ok {
		return out, ErrInvalid
	}
	var payload []byte
	var spec domain.DispatchSpec
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		entry, e := s.admitEntry(tx, v)
		if e != nil {
			return e
		}
		a, e := s.authority(tx, v, true)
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
		if s.worker != nil {
			if e = s.worker.authorizePhase(tx, v, c.Identity, turn, "execution"); e != nil {
				return e
			}
		}
		if terminal(turn) || turn.Prepared != nil || turn.ExecutionStatus == "RECONCILING" || a.Generation != c.AuthorityGeneration || turn.AuthorityGeneration != a.Generation || turn.Fence != c.Fence || branch.ActiveTurnID != c.Identity.TurnID || branch.Revision != c.ExpectedRevision || turn.Accepted.AcceptedRevision != c.ExpectedRevision || gate.Revision != c.GovernanceRevision {
			return ErrConflict
		}
		if c.WorkingInputSourceID != turn.Accepted.InputSourceID {
			return ErrInconsistent
		}
		foundInput := false
		seen := map[string]bool{}
		for _, source := range c.Sources {
			if seen[source.SourceID] {
				return ErrInvalid
			}
			seen[source.SourceID] = true
			current, e := s.config.Memory.ReadSource(tx, memoryScope(v), source.SourceID)
			if e != nil {
				return e
			}
			if current != source {
				return ErrConflict
			}
			if source.SourceID == turn.Accepted.InputSourceID {
				foundInput = true
			}
		}
		if !foundInput {
			return ErrInconsistent
		}
		{
			plan := *c.LineagePlan
			if plan.Identity != (memory.LineagePlanIdentity{TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, CommitKey: c.Identity.CommitKey, Fence: c.Fence, AuthorityGeneration: c.AuthorityGeneration, PlanRevision: c.PlanRevision}) {
				return ErrInconsistent
			}
			parents := make(map[string]memory.SourceRef, len(plan.Sources))
			for _, source := range plan.Sources {
				parents[source.SourceID] = source
			}
			for _, source := range c.Sources {
				if current, ok := parents[source.SourceID]; !ok || current != source {
					return ErrInconsistent
				}
			}
			reservation, err := s.config.Memory.ReserveLineage(tx, memoryScope(v), plan)
			if err != nil {
				return err
			}
			if reservation.State != "ACTIVE" || reservation.Identity != plan.Identity {
				return ErrConflict
			}
		}
		budget, e := store.DispatchBudget(tx, v, ownIdentity(c.Identity))
		if e != nil {
			return e
		}
		if c.BudgetKind == "NORMAL" {
			if budget.NormalUsed >= 4 {
				return ErrConflict
			}
			budget.NormalUsed++
		} else {
			if budget.ExtraUsed >= 1 {
				return ErrConflict
			}
			budget.ExtraUsed++
		}
		requestHash, draft, e := builder.Build(c, budget, s.config.Now())
		if e != nil {
			return e
		}
		spec = domain.DispatchSpec{Identity: ownIdentity(c.Identity), DispatchID: c.DispatchID, ProviderCallID: c.ProviderCallID, StepID: c.StepID, ConsumptionOperationID: c.ConsumptionOperationID, RequestHash: requestHash, RouteHash: c.RouteHash, ManifestHash: c.ManifestHash, ContextHash: c.ContextHash, PlanRevision: c.PlanRevision, CallAttempt: c.CallAttempt, Fence: c.Fence, AuthorityGeneration: c.AuthorityGeneration, BudgetKind: c.BudgetKind}
		consumed, e := store.ConsumeDispatch(tx, v, spec)
		if e != nil {
			return e
		}
		if consumed.Budget != budget {
			return ErrInconsistent
		}
		if turn.Accepted.RetailQuoteID != "" {
			if c.playerText == nil {
				return ErrPlayerTextBudgetUnavailable
			}
			if e = s.bindPlayerTextDispatch(tx, v, c, requestHash, draft); e != nil {
				return e
			}
		} else if c.playerText != nil {
			return ErrInvalid
		}
		payload, e = builder.Seal(draft, consumed.ConsumedAt)
		if e != nil {
			return e
		}
		return s.tailEntry(tx, v, entry)
	})
	out.Knowledge = k
	if e == nil && k == Committed {
		out.Permit = &DispatchPermit{&dispatchToken{payload: bytes.Clone(payload), spec: spec}}
	}
	return out, e
}

// FinalizeDispatch records transport/provider evidence only. It does not settle
// the player's reservation or change the original turn's business outcome.
func (s *Service) FinalizeDispatch(ctx context.Context, v Scope, o DispatchOutcome) (Knowledge, error) {
	if !s.ready() || (o.Outcome != "SUCCEEDED" && o.Outcome != "FAILED" && o.Outcome != "UNKNOWN") {
		return KnownNotCommitted, ErrInvalid
	}
	store, ok := s.config.Store.(ports.DispatchStore)
	if !ok {
		return KnownNotCommitted, ErrInvalid
	}
	if s.worker != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(s.worker.evidenceContext(ctx)), 5*time.Second)
		defer cancel()
	}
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
		turn, e := s.config.Interaction.LockTurn(tx, interactionScope(v), Identity(o.Identity))
		if e != nil {
			return e
		}
		if s.worker != nil {
			if e = s.worker.authorizePhase(tx, v, Identity(o.Identity), turn, "evidence"); e != nil {
				return e
			}
		}
		return store.FinalizeDispatch(tx, v, o)
	})
}
