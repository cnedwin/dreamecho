package facade

import (
	"context"
	"encoding/json"
	"errors"

	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

// createTimelineBranch is a deterministic Core command. It does not dispatch a
// model, accept a turn, reserve credits, copy a wallet or restart an old run.
func (p *PublicCore) createTimelineBranch(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.UnitOfWork == nil || c.Coordinator == nil || !c.Coordinator.ready() || c.World == nil || c.Memory == nil || c.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	if c.Validator.Validate("#/$defs/CreateTimelineBranchRequest", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var body struct {
		FromBranchID          string `json:"fromBranchId"`
		ForkAtEventSequence   uint64 `json:"forkAtEventSequence"`
		ExpectedWorldRevision uint64 `json:"expectedWorldRevision"`
	}
	if json.Unmarshal(r.Body, &body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	instance := r.Parameters["instanceId"]
	fingerprint, e := world.BranchForkFingerprint(instance, r.Body)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	var receipt world.BranchForkReceipt
	k, e := c.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		var e error
		receipt, e = c.World.InspectBranchFork(tx, owner(r.Subject), r.IdempotencyKey, fingerprint)
		return e
	})
	if e == nil && k == Committed {
		return timelineBranchResponse(receipt)
	}
	if e != nil && !errors.Is(e, world.ErrNotFound) {
		return PublicResponse{}, publicError(e)
	}
	if e == nil {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	scope, e := p.locateBranch(ctx, r, body.FromBranchID)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	if scope.InstanceID != instance {
		return PublicResponse{}, publicError(world.ErrNotFound)
	}
	child, e := newPublicID("branch")
	if e != nil {
		return PublicResponse{}, unavailable()
	}
	k, e = c.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		// Exact originals win after every possible wait. An unknown result is
		// reconciled by retrying THIS same command and key, never by creating a key.
		original, e := c.World.InspectBranchFork(tx, owner(r.Subject), r.IdempotencyKey, fingerprint)
		if e == nil {
			receipt = original
			return nil
		}
		if !errors.Is(e, world.ErrNotFound) {
			return e
		}
		if _, e = c.Coordinator.authority(tx, scope, true); e != nil {
			return e
		}
		entry, e := c.Coordinator.admitEntry(tx, scope)
		if e != nil {
			return e
		}
		if _, e = c.Memory.LockGovernance(tx, memoryScope(scope)); e != nil {
			return e
		}
		original, e = c.World.InspectBranchFork(tx, owner(r.Subject), r.IdempotencyKey, fingerprint)
		if e == nil {
			receipt = original
			return nil
		}
		if !errors.Is(e, world.ErrNotFound) {
			return e
		}
		basis, e := c.World.PrepareBranchFork(tx, worldScope(scope), body.ExpectedWorldRevision, body.ForkAtEventSequence)
		if e != nil {
			return e
		}
		plan, e := c.Memory.PrepareBranchFork(tx, memoryScope(scope), basis.Sequence, basis.CapturedAt)
		if e != nil {
			return e
		}
		receipt, e = c.World.CreateBranchFork(tx, worldScope(scope), world.BranchForkCommand{BranchID: child, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fingerprint, ExpectedRevision: body.ExpectedWorldRevision, Basis: basis})
		if e != nil {
			return e
		}
		if !receipt.Replayed {
			childScope := memoryScope(scope)
			childScope.BranchID = receipt.BranchID
			if e = c.Memory.MountBranchFork(tx, childScope, plan); e != nil {
				return e
			}
		}
		if e = c.Coordinator.tailEntry(tx, scope, entry); e != nil {
			return e
		}
		if !receipt.Replayed {
			return c.World.StageBranchForkValidation(tx, worldScope(scope), receipt)
		}
		return nil
	})
	if k != Committed {
		if k == Reconciling {
			return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
		}
		if e == nil {
			return PublicResponse{}, unavailable()
		}
	}
	if e != nil {
		if errors.Is(e, memory.ErrBudget) {
			return PublicResponse{}, DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_MEMORY_LINEAGE_LIMIT", false}, Details: map[string]any{"reason": "fork_inheritance_budget"}}
		}
		if errors.Is(e, world.ErrForkSnapshotUnavailable) {
			return PublicResponse{}, DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_WORLD_FORK_HISTORY_UNAVAILABLE", false}, Details: map[string]any{"reason": "exact_snapshot_unavailable", "fromBranchId": body.FromBranchID, "forkAtEventSequence": body.ForkAtEventSequence}}
		}
		if errors.Is(e, memory.ErrBlocked) {
			return PublicResponse{}, PublicFailure{403, "DREAMECHO_MEMORY_SOURCE_REVOKED", false}
		}
		return PublicResponse{}, publicError(e)
	}
	return timelineBranchResponse(receipt)
}
func timelineBranchResponse(receipt world.BranchForkReceipt) (PublicResponse, error) {
	return jsonResponse(201, map[string]any{"branchId": receipt.BranchID, "instanceId": receipt.InstanceID, "parentBranchId": receipt.ParentBranchID, "forkEventSequence": receipt.ForkEventSequence, "worldRevision": receipt.WorldRevision, "createdAt": receipt.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000Z")})
}
