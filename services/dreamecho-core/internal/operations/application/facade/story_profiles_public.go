package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

func storyProfileObserverInWorld(state world.WorldState, observer string) bool {
	for _, id := range state.PresentCharacterIDs {
		if id == observer {
			return true
		}
	}
	for _, scene := range state.SceneCatalog {
		for _, id := range scene.CharacterIDs {
			if id == observer {
				return true
			}
		}
	}
	return false
}

func (p *PublicCore) readStoryProfiles(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if p == nil || p.config.UnitOfWork == nil || p.config.Coordinator == nil || !p.config.Coordinator.ready() {
		return PublicResponse{}, unavailable()
	}
	c := p.config
	if c.Memory == nil || c.World == nil || c.Identity == nil || c.EntryGate == nil || c.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 4096 || c.Validator.Validate("#/$defs/StoryProfilesReadQueryV1", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query struct{ Protocol, ObserverCharacterID string }
	if json.Unmarshal(r.Body, &query) != nil || query.Protocol != memory.StoryProfilesProtocol {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	s, err := p.locateBranch(ctx, r, r.Parameters["branchId"])
	if err != nil {
		return PublicResponse{}, privatePlaytestError(err)
	}
	if s.InstanceID != r.Parameters["instanceId"] {
		return PublicResponse{}, publicError(world.ErrNotFound)
	}
	result := map[string]any{"kind": "unavailable", "instanceId": s.InstanceID, "branchId": s.BranchID, "observerCharacterId": query.ObserverCharacterID, "reason": "source_unavailable"}
	knowledge, err := c.UnitOfWork.Within(ctx, s, func(tx context.Context) error {
		if err := c.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now()); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, false); err != nil {
			return err
		}
		// The current Content gate precedes governance -> branch -> source locks.
		entry, err := c.EntryGate.Admit(tx, s)
		if privatePlaytestInactive(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err = c.Memory.LockGovernanceMetadata(tx, memoryScope(s)); err != nil {
			return err
		}
		if _, err = c.World.LockBranch(tx, worldScope(s)); err != nil {
			return err
		}
		state, err := c.World.Read(tx, worldScope(s))
		if err != nil {
			return err
		}
		if !storyProfileObserverInWorld(state, query.ObserverCharacterID) {
			result["reason"] = "observer_unavailable"
			return nil
		}
		snapshot, err := c.Memory.ReadStoryProfiles(tx, memoryScope(s), memory.StoryProfilesQuery{ObserverID: query.ObserverCharacterID, SceneID: state.SceneID, WorldRevision: state.Revision})
		if errors.Is(err, memory.ErrBudget) {
			result["reason"] = "complete_view_limit"
			return nil
		}
		if errors.Is(err, memory.ErrBlocked) || errors.Is(err, memory.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		authorityUntil, err := c.Identity.AuthorizedUntilInTransaction(tx, r.Subject, "PLAYER", time.Now())
		if err != nil {
			return err
		}
		expires := snapshot.ExpiresAt
		limits := []time.Time{r.Subject.ExpiresAt, authorityUntil, snapshot.IssuedAt.Add(30 * time.Second)}
		if proof := entry.proof; proof == nil {
			return ErrAuthority
		} else if proof.binding.Kind == "private_playtest" {
			limits = append(limits, proof.authorizationExpiresAt, proof.grant.Metadata.ExpiresAt)
		}
		for _, limit := range limits {
			if limit.IsZero() {
				return ErrAuthority
			}
			if limit.Before(expires) {
				expires = limit
			}
		}
		if _, err = c.EntryGate.Tail(tx, s, entry); privatePlaytestInactive(err) {
			return nil
		} else if err != nil {
			return err
		}
		if proof := entry.proof; proof != nil && proof.binding.Kind == "private_playtest" && proof.authorizationExpiresAt.Before(expires) {
			expires = proof.authorizationExpiresAt
		}
		if !time.Now().Before(expires) || !snapshot.IssuedAt.Before(expires) {
			return nil
		}
		result = map[string]any{"kind": "ready", "instanceId": s.InstanceID, "branchId": s.BranchID, "observerCharacterId": query.ObserverCharacterID, "snapshot": json.RawMessage(snapshot.JSON), "snapshotHash": jsonHash(json.RawMessage(snapshot.JSON)), "lease": map[string]any{"kind": "owner_bound", "principalId": r.Subject.PrincipalID, "sessionEpoch": r.Subject.SessionEpoch, "authorizationVersion": r.Subject.AuthorizationVersion, "sourceManifestHash": snapshot.SourceManifest.ManifestHash, "issuedAt": playtestTimestamp(snapshot.IssuedAt), "expiresAt": playtestTimestamp(expires)}}
		if _, err = p.playtestResponse(200, "StoryProfilesReadResultV1", result); err != nil {
			return err
		}
		if err = p.contentAuthority(tx, r, false); err != nil {
			return err
		}
		return c.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now())
	})
	if err != nil {
		return PublicResponse{}, memoryPublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	response, err := p.playtestResponse(200, "StoryProfilesReadResultV1", result)
	if err != nil {
		return PublicResponse{}, err
	}
	response.Headers = map[string]string{"Cache-Control": "no-store"}
	return response, nil
}
