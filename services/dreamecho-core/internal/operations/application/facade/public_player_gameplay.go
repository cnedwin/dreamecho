package facade

import (
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"sort"
	"time"
)

// This is an owner-scoped view of committed World facts. Hidden author rules,
// private character memory, generated candidates and provider state are absent.
func (p *PublicCore) getPlayerGameplayState(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.Coordinator == nil || c.World == nil || c.Memory == nil || c.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	scope, e := p.locateBranch(ctx, r, r.Parameters["branchId"])
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	var body map[string]any
	k, e := c.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		entry, e := c.Coordinator.admitEntry(tx, scope)
		if e != nil {
			return e
		}
		if _, e = c.Memory.LockGovernanceMetadata(tx, memoryScope(scope)); e != nil {
			return e
		}
		status, e := c.Memory.ReadGovernanceStatus(tx, memoryScope(scope))
		if e != nil {
			return e
		}
		if !status.ReadReady {
			return memory.ErrBlocked
		}
		branch, e := c.World.LockBranch(tx, worldScope(scope))
		if e != nil {
			return e
		}
		state, e := c.World.Read(tx, worldScope(scope))
		if e != nil {
			return e
		}
		expires := c.Coordinator.config.Now().UTC().Add(30 * time.Second)
		if r.Subject.ExpiresAt.Before(expires) {
			expires = r.Subject.ExpiresAt
		}
		if entry.proof != nil && !entry.proof.authorizationExpiresAt.IsZero() && entry.proof.authorizationExpiresAt.Before(expires) {
			expires = entry.proof.authorizationExpiresAt
		}
		if !c.Coordinator.config.Now().Before(expires) {
			return ErrAuthority
		}
		characters := append([]string{}, state.PresentCharacterIDs...)
		sort.Strings(characters)
		items := []map[string]any{}
		quantities := map[string]uint64{}
		for _, item := range state.Inventory {
			quantities[item.ItemID] = item.Quantity
			if item.Quantity > 0 {
				items = append(items, map[string]any{"itemId": item.ItemID, "quantity": item.Quantity})
			}
		}
		hotspots := []map[string]any{}
		for _, h := range state.Hotspots {
			if h.Visible && h.SceneID == state.SceneID {
				hotspots = append(hotspots, map[string]any{"hotspotId": h.ID, "sceneId": h.SceneID})
			}
		}
		decisions := []map[string]any{}
		for _, d := range state.Decisions {
			if d.Resolved {
				continue
			}
			if len(state.DecisionScenes) > 0 {
				matches, current := 0, false
				for _, binding := range state.DecisionScenes {
					if binding.DecisionPointID == d.ID {
						matches++
						current = binding.SceneID == state.SceneID
					}
				}
				if matches != 1 || !current {
					continue
				}
			}
			options := []string{}
			for _, o := range d.Options {
				if o.Available && (o.RequiredItemID == "" || quantities[o.RequiredItemID] > 0) {
					options = append(options, o.ID)
				}
			}
			if len(options) > 0 {
				sort.Strings(options)
				decisions = append(decisions, map[string]any{"decisionPointId": d.ID, "availableOptionIds": options})
			}
		}
		sort.Slice(items, func(i, j int) bool { return items[i]["itemId"].(string) < items[j]["itemId"].(string) })
		sort.Slice(hotspots, func(i, j int) bool { return hotspots[i]["hotspotId"].(string) < hotspots[j]["hotspotId"].(string) })
		body = map[string]any{"schemaVersion": "1", "instanceId": scope.InstanceID, "branchId": scope.BranchID, "worldRevision": state.Revision, "sceneId": state.SceneID, "presentCharacterIds": characters, "items": items, "hotspots": hotspots, "decisions": decisions, "turnInProgress": branch.ActiveTurnID != "", "expiresAt": expires.UTC().Format(time.RFC3339Nano)}
		if c.Validator.Validate("#/$defs/PlayerGameplayStateV1", mustPolicyJSON(body)) != nil {
			return ErrInvalid
		}
		return c.Coordinator.tailEntry(tx, scope, entry)
	})
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	return jsonResponse(200, body)
}
