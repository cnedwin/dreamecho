package facade

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"errors"
	"time"
)

func (p *PublicCore) readDirectorGuidance(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if err := p.playtestReady(); err != nil {
		return PublicResponse{}, err
	}
	if c.World == nil || c.Memory == nil || c.EntryGate == nil || c.Validator == nil || c.PresentationAdmitter == nil {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 16384 || c.Validator.Validate("#/$defs/DirectorGuidanceReadQueryV1", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query struct {
		Protocol           string
		ClientCapabilities json.RawMessage
	}
	if json.Unmarshal(r.Body, &query) != nil || query.Protocol != DirectorProtocol {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	s, e := p.locateBranch(ctx, r, r.Parameters["branchId"])
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	if s.InstanceID != r.Parameters["instanceId"] {
		return PublicResponse{}, publicError(world.ErrNotFound)
	}
	result := map[string]any{"kind": "unavailable", "instanceId": s.InstanceID, "branchId": s.BranchID, "reason": "source_unavailable"}
	k, e := c.UnitOfWork.Within(ctx, s, func(tx context.Context) error {
		entry, err := c.EntryGate.Admit(tx, s)
		if privatePlaytestInactive(err) {
			return nil
		}
		if err != nil {
			return err
		}
		proof := entry.proof
		if proof == nil || proof.binding.Kind != "private_playtest" || proof.grant.Metadata.Version.CompilerPolicy != content.PlaytestProjectionPolicyV5 {
			return nil
		}
		if _, err = c.Memory.LockGovernance(tx, memoryScope(s)); err != nil {
			if errors.Is(err, memory.ErrBlocked) {
				return nil
			}
			return err
		}
		branch, err := c.World.LockBranch(tx, worldScope(s))
		if err != nil {
			return err
		}
		if branch.ActiveTurnID != "" {
			result["reason"] = "turn_in_progress"
			return nil
		}
		state, err := c.World.Read(tx, worldScope(s))
		if err != nil {
			return err
		}
		source, err := c.Memory.ReadDirectorPublicSource(tx, memoryScope(s), memory.DirectorSourceCommand{SceneID: state.SceneID, WorldRevision: state.Revision, CharacterIDs: state.PresentCharacterIDs})
		if errors.Is(err, memory.ErrBlocked) || errors.Is(err, memory.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if source.Ingress.Source.SourceID != proof.binding.IngressSourceID || source.Ingress.Source.ContentHash != proof.binding.IngressContentHash {
			return ErrInconsistent
		}
		now := c.Coordinator.config.Now().UTC()
		input, configuration, err := BuildDirectorPublicInput(s, source.Ingress, state, now)
		if errors.Is(err, ErrDirectorNotConfigured) {
			result["reason"] = "not_configured"
			return nil
		}
		if err != nil {
			return err
		}
		methodDeadline, parseErr := time.Parse(time.RFC3339Nano, input.Budget.DeadlineAt)
		if parseErr != nil {
			return ErrInvalid
		}
		for _, limit := range []time.Time{r.Subject.ExpiresAt, proof.authorizationExpiresAt, proof.grant.Metadata.ExpiresAt, source.ValidUntil} {
			if limit.IsZero() {
				return ErrAuthority
			}
			if limit.Before(methodDeadline) {
				methodDeadline = limit
			}
		}
		input.Budget.DeadlineAt = methodDeadline.UTC().Format(time.RFC3339Nano)
		if configuration.Method.Mode == "requires_model_dispatch" {
			result["reason"] = "model_dispatch_authorization_required"
			return nil
		}
		var caps struct{ Locale string }
		if json.Unmarshal(query.ClientCapabilities, &caps) != nil || caps.Locale != proof.grant.Metadata.Version.ContentRevision.Locale {
			return ErrInvalid
		}
		proposal, err := ProposeLocalDirector(input, configuration, c.Coordinator.config.Now().UTC())
		if err != nil {
			result["reason"] = "method_unavailable"
			return nil
		}
		if c.Validator.Validate("#/$defs/DirectorMethodPublicInputV1", mustPolicyJSON(input)) != nil || c.Validator.Validate("#/$defs/DirectorProposalV1", mustPolicyJSON(proposal)) != nil || ValidateDirectorProposal(input, configuration, proposal) != nil {
			return ErrInconsistent
		}
		for _, candidate := range proposal.Candidates {
			if candidate.Kind != "existing_intent" {
				continue
			}
			for _, slot := range input.AvailableIntents {
				if slot.SlotID != candidate.SlotID {
					continue
				}
				intent, err := decodeIntent(slot.Intent)
				if err != nil {
					return err
				}
				if _, err = c.World.ValidateAction(tx, worldScope(s), world.Intent{Kind: intent.Kind, Text: intent.Text, DecisionPointID: intent.DecisionPointID, OptionID: intent.OptionID, ItemID: intent.ItemID, TargetCharacterID: intent.TargetCharacterID, SceneID: intent.SceneID, HotspotID: intent.HotspotID}, world.Proposal{}); err != nil {
					return err
				}
			}
		}
		plan := directorGuidancePlan(input, configuration, proposal, proof.binding.ContentVersion)
		if c.Validator.Validate("#/$defs/DirectorGuidancePlanV1", mustPolicyJSON(plan)) != nil {
			return ErrInconsistent
		}
		if !methodDeadline.After(c.Coordinator.config.Now().UTC()) {
			result["reason"] = "method_unavailable"
			return nil
		}
		var projection struct{ CompatibilityRequirements json.RawMessage }
		if json.Unmarshal(source.Ingress.ProjectionJSON, &projection) != nil {
			return ErrInvalid
		}
		compat, err := c.PresentationAdmitter.Admit(query.ClientCapabilities, projection.CompatibilityRequirements)
		if err != nil {
			return err
		}
		var decision struct{ Status string }
		if json.Unmarshal(compat, &decision) != nil {
			return ErrInconsistent
		}
		if decision.Status == "upgrade_required" {
			result["reason"] = "unsupported_client"
			return nil
		}
		issued, err := c.EntryGate.Tail(tx, s, entry)
		if privatePlaytestInactive(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !methodDeadline.After(issued) {
			result["reason"] = "method_unavailable"
			return nil
		}
		expires := issued.Add(15 * time.Second)
		for _, limit := range []time.Time{r.Subject.ExpiresAt, proof.authorizationExpiresAt, proof.grant.Metadata.ExpiresAt, source.ValidUntil} {
			if limit.IsZero() {
				return ErrAuthority
			}
			if limit.Before(expires) {
				expires = limit
			}
		}
		if !expires.After(issued) {
			return nil
		}
		result = map[string]any{"kind": "ready", "instanceId": s.InstanceID, "branchId": s.BranchID, "worldRevision": state.Revision, "plan": plan, "planHash": jsonHash(plan), "admission": json.RawMessage(compat), "lease": map[string]any{"kind": "owner_bound", "principalId": r.Subject.PrincipalID, "sessionEpoch": r.Subject.SessionEpoch, "authorizationVersion": r.Subject.AuthorizationVersion, "entryBindingHash": proof.binding.BindingHash, "sourceManifestHash": source.Ingress.Manifest.ManifestHash, "issuedAt": playtestTimestamp(issued), "expiresAt": playtestTimestamp(expires)}}
		_, err = p.playtestResponse(200, "DirectorGuidanceReadResultV1", result)
		return err
	})
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	return p.playtestResponse(200, "DirectorGuidanceReadResultV1", result)
}
