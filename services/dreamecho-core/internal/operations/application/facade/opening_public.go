package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

// readWorldOpening is a bounded read. Current world state is a separate snapshot
// from the original entry score, including after movement or a historical fork.
func (p *PublicCore) readWorldOpening(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if e := p.playtestReady(); e != nil {
		return PublicResponse{}, e
	}
	if c.World == nil || c.Memory == nil || c.EntryGate == nil || c.PresentationAdmitter == nil || c.Coordinator == nil || c.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	compiler, ok := c.Coordinator.config.PresentationCompiler.(InitialOpeningCompiler)
	if !ok {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 16384 || c.Validator.Validate("#/$defs/WorldOpeningReadQuery", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query struct {
		OpeningProtocol    string
		ClientCapabilities json.RawMessage
	}
	if json.Unmarshal(r.Body, &query) != nil || query.OpeningProtocol != InitialOpeningProtocol {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	current, e := p.locateBranch(ctx, r, r.Parameters["branchId"])
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	if current.InstanceID != r.Parameters["instanceId"] {
		return PublicResponse{}, publicError(world.ErrNotFound)
	}
	var instance world.WorldInstance
	var currentState world.WorldState
	k, e := c.UnitOfWork.Within(ctx, current, func(tx context.Context) error {
		var err error
		instance, err = c.World.FindWorld(tx, owner(r.Subject), current.InstanceID)
		if err != nil {
			return err
		}
		currentState, err = c.World.Read(tx, worldScope(current))
		return err
	})
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	root := current
	root.BranchID = instance.RootBranchID
	result := map[string]any{"kind": "unavailable", "instanceId": current.InstanceID, "currentBranchId": current.BranchID, "reason": "not_available"}
	k, e = c.UnitOfWork.Within(ctx, root, func(tx context.Context) error {
		admission, err := c.EntryGate.Admit(tx, root)
		if privatePlaytestInactive(err) || errors.Is(err, world.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		proof := admission.proof
		if proof == nil || proof.binding.Kind != "private_playtest" || proof.grant.Metadata.Version.CompilerPolicy != content.PlaytestProjectionPolicyV5 {
			return nil
		}
		if _, err = c.Memory.LockGovernance(tx, memoryScope(root)); err != nil {
			if errors.Is(err, memory.ErrBlocked) {
				return nil
			}
			return err
		}
		// Follow the established grant -> governance -> branch -> source order.
		if _, err = c.World.LockBranch(tx, worldScope(root)); err != nil {
			return err
		}
		evidence, err := c.Memory.ReadInitialOpeningEvidence(tx, memoryScope(root))
		if errors.Is(err, memory.ErrNotFound) || errors.Is(err, memory.ErrBlocked) {
			return nil
		}
		if err != nil {
			return err
		}
		if evidence.Ingress.Source.SourceID != proof.binding.IngressSourceID || evidence.Ingress.Source.ContentHash != proof.binding.IngressContentHash || proof.binding.ContentVersion != instance.ContentVersion {
			return ErrInconsistent
		}
		var caps struct{ Locale string }
		locale := proof.grant.Metadata.Version.ContentRevision.Locale
		if json.Unmarshal(query.ClientCapabilities, &caps) != nil || caps.Locale != locale {
			return ErrInvalid
		}
		command := InitialOpeningCommand{Scope: root, ContentVersion: proof.binding.ContentVersion, EntryBindingHash: proof.binding.BindingHash, Locale: locale, Evidence: evidence}
		artifact, err := compiler.CompileInitialOpening(command)
		if err != nil {
			return err
		}
		// Independently close the adapter output against the exact Core inputs.
		var plan struct{ CompatibilityRequirements json.RawMessage }
		if json.Unmarshal(artifact.JSON, &plan) != nil || c.Validator.Validate("#/$defs/InitialOpeningPlan", artifact.JSON) != nil {
			return ErrInconsistent
		}
		var requirements struct{ ApprovedFallbackSemanticIdentity string }
		if json.Unmarshal(plan.CompatibilityRequirements, &requirements) != nil {
			return ErrInconsistent
		}
		command.FallbackSemanticIdentity = requirements.ApprovedFallbackSemanticIdentity
		expected, err := BuildInitialOpeningPlan(command)
		if err != nil || artifact.BodyHash != hash(artifact.JSON) || artifact.BodyHash != expected.BodyHash {
			return ErrInconsistent
		}
		compat, err := c.PresentationAdmitter.Admit(query.ClientCapabilities, plan.CompatibilityRequirements)
		if err != nil {
			return err
		}
		var decision struct{ Status string }
		if json.Unmarshal(compat, &decision) != nil {
			return ErrInconsistent
		}
		if decision.Status == "upgrade_required" {
			result = map[string]any{"kind": "upgrade_required", "instanceId": current.InstanceID, "currentBranchId": current.BranchID, "admission": json.RawMessage(compat)}
			return nil
		}
		issued, err := c.EntryGate.Tail(tx, root, admission)
		if privatePlaytestInactive(err) {
			return nil
		}
		if err != nil {
			return err
		}
		expires := issued.Add(15 * time.Second)
		for _, limit := range []time.Time{proof.grant.Metadata.ExpiresAt, proof.authorizationExpiresAt, r.Subject.ExpiresAt, evidence.ValidUntil} {
			if limit.IsZero() {
				return ErrAuthority
			}
			if limit.Before(expires) {
				expires = limit
			}
		}
		if issued.IsZero() || !expires.After(issued) {
			return nil
		}
		result = map[string]any{"kind": "ready", "instanceId": current.InstanceID, "currentBranchId": current.BranchID, "currentWorldRevision": currentState.Revision, "presentationKind": "initial_entry_history", "plan": json.RawMessage(artifact.JSON), "planHash": artifact.BodyHash, "admission": json.RawMessage(compat), "lease": map[string]any{"principalId": r.Subject.PrincipalID, "sessionEpoch": r.Subject.SessionEpoch, "authorizationVersion": r.Subject.AuthorizationVersion, "entryBindingHash": proof.binding.BindingHash, "sourceManifestHash": evidence.Ingress.Manifest.ManifestHash, "issuedAt": playtestTimestamp(issued), "expiresAt": playtestTimestamp(expires)}}
		// Validate before the transaction is acknowledged; unknown read outcome
		// suppresses the prepared body and never manufactures a write operation.
		_, err = p.playtestResponse(200, "WorldOpeningReadResult", result)
		return err
	})
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	return p.playtestResponse(200, "WorldOpeningReadResult", result)
}
