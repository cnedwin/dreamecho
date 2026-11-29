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

func playtestOrigin(p content.PlaytestAdmittedProjection) map[string]any {
	return map[string]any{"kind": "private_playtest_content", "contentOwner": map[string]any{"tenantId": p.Owner.TenantID, "principalId": p.Owner.PrincipalID, "region": p.Owner.Region}, "grantId": p.Grant.Metadata.GrantID, "issuedGrantRevision": 1, "version": playtestVersion(p.Grant.Metadata.Version)}
}
func playtestUnsupported(violation string) error {
	return DetailedPublicFailure{PublicFailure: PublicFailure{422, "DREAMECHO_PRIVATE_PLAYTEST_UNSUPPORTED_CONTENT", false}, Details: map[string]any{"reason": "private_playtest_unsupported_content", "violation": violation}}
}
func unavailableEntry(instance string) map[string]any {
	return map[string]any{"kind": "unavailable", "instanceId": instance}
}
func playtestScopeIdentity(s Scope) map[string]any {
	return map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": s.BranchID}
}

// entryViewInTransaction authorizes and serializes the entire public projection;
// it never reconstructs author-only cards, memories or a global starter hash.
func (p *PublicCore) entryViewInTransaction(ctx context.Context, r PublicRequest, s Scope) (map[string]any, error) {
	if p.config.EntryGate == nil || p.config.Memory == nil || p.config.World == nil {
		return nil, ErrAuthority
	}
	a, e := p.config.EntryGate.Admit(ctx, s)
	if privatePlaytestInactive(e) || errors.Is(e, world.ErrNotFound) {
		return unavailableEntry(s.InstanceID), nil
	}
	if e != nil {
		return nil, e
	}
	proof := a.proof
	if proof == nil {
		return nil, ErrAuthority
	}
	if proof.binding.Kind != "private_playtest" {
		return unavailableEntry(s.InstanceID), nil
	}
	if _, e = p.config.Memory.LockGovernance(ctx, memoryScope(s)); e != nil {
		if errors.Is(e, memory.ErrBlocked) {
			return unavailableEntry(s.InstanceID), nil
		}
		return nil, e
	}
	if _, e = p.config.World.LockBranch(ctx, worldScope(s)); e != nil {
		return nil, e
	}
	ingress, e := p.config.Memory.ReadPlaytestIngress(ctx, memoryScope(s))
	if e != nil {
		if errors.Is(e, memory.ErrBlocked) || errors.Is(e, memory.ErrNotFound) {
			return unavailableEntry(s.InstanceID), nil
		}
		return nil, e
	}
	state, e := p.config.World.Read(ctx, worldScope(s))
	if e != nil {
		return nil, e
	}
	if ingress.Source.SourceID != proof.binding.IngressSourceID || ingress.Source.ContentHash != proof.binding.IngressContentHash || !privateWorldSceneMatches(ingress.ProjectionJSON, state, ingress.SceneID) || (proof.grant.Metadata.Version.CompilerPolicy != content.PlaytestProjectionPolicyV5 && (len(ingress.CharacterIDs) != 2 || jsonHash(ingress.CharacterIDs) != jsonHash(state.PresentCharacterIDs))) {
		return nil, ErrInconsistent
	}
	if len(ingress.Manifest.Sources) != 1 || ingress.Manifest.Sources[0] != ingress.Source || ingress.Manifest.GovernanceRevision != ingress.Watermark.GovernanceRevision {
		return nil, ErrInconsistent
	}
	issued, e := p.config.EntryGate.Tail(ctx, s, a)
	if e != nil {
		if privatePlaytestInactive(e) {
			return unavailableEntry(s.InstanceID), nil
		}
		return nil, e
	}
	expires := issued.Add(15 * time.Second)
	if proof.grant.Metadata.ExpiresAt.Before(expires) {
		expires = proof.grant.Metadata.ExpiresAt
	}
	if r.Subject.ExpiresAt.Before(expires) {
		expires = r.Subject.ExpiresAt
	}
	if proof.authorizationExpiresAt.IsZero() {
		return nil, ErrAuthority
	}
	if proof.authorizationExpiresAt.Before(expires) {
		expires = proof.authorizationExpiresAt
	}
	if issued.IsZero() || !expires.After(issued) {
		return unavailableEntry(s.InstanceID), nil
	}
	readScene := state.SceneID
	displayRoster := ingress.CharacterIDs
	if proof.grant.Metadata.Version.CompilerPolicy == content.PlaytestProjectionPolicyV5 {
		if _, e := validateStoryStateV5(ingress.ProjectionJSON, state); e != nil {
			return nil, e
		}
		readScene = PresentationSceneID(state)
		displayRoster, e = storySceneRosterV5(ingress.ProjectionJSON, readScene)
		if e != nil {
			return nil, e
		}
	}
	scope := playtestScopeIdentity(s)
	read := map[string]any{"kind": "public_scene", "scope": scope, "sceneId": readScene, "observerCharacterIds": displayRoster, "purpose": "story_generation", "permissions": []string{"metadata.read", "private_body.read"}, "governanceRevision": ingress.Manifest.GovernanceRevision}
	audience := map[string]any{"kind": "public_scene", "scope": scope, "sceneId": PresentationSceneID(state), "participantCharacterIds": displayRoster, "audienceRevision": state.Revision}
	lease := map[string]any{"kind": "owner_bound", "principalId": r.Subject.PrincipalID, "sessionEpoch": r.Subject.SessionEpoch, "authorizationVersion": r.Subject.AuthorizationVersion, "entryBindingHash": proof.binding.BindingHash, "sourceManifestHash": ingress.Manifest.ManifestHash, "issuedAt": playtestTimestamp(issued), "expiresAt": playtestTimestamp(expires)}
	result := map[string]any{"kind": "available", "binding": json.RawMessage(proof.binding.JSON), "worldRevision": state.Revision, "projection": json.RawMessage(ingress.ProjectionJSON), "ingressSource": ingress.Source, "sourceManifest": ingress.Manifest, "watermark": ingress.Watermark, "readScope": read, "outputAudience": audience, "lease": lease}
	if proof.grant.Metadata.Version.CompilerPolicy == content.PlaytestProjectionPolicyV3 || proof.grant.Metadata.Version.CompilerPolicy == content.PlaytestProjectionPolicyV4 {
		current, e := validatedPublicChoiceState(ingress.ProjectionJSON, state)
		if e != nil {
			return nil, e
		}
		result["publicChoiceState"] = current
	}
	if proof.grant.Metadata.Version.CompilerPolicy == content.PlaytestProjectionPolicyV4 || proof.grant.Metadata.Version.CompilerPolicy == content.PlaytestProjectionPolicyV5 {
		current, e := validatedPublicSceneState(ingress.ProjectionJSON, state)
		if e != nil {
			return nil, e
		}
		result["publicSceneState"] = current
	}
	return result, nil
}

func (p *PublicCore) readPlaytestEntry(ctx context.Context, r PublicRequest, s Scope) (map[string]any, error) {
	var entry map[string]any
	k, e := p.config.UnitOfWork.Within(ctx, s, func(tx context.Context) error {
		var e error
		entry, e = p.entryViewInTransaction(tx, r, s)
		return e
	})
	if k != Committed {
		if e != nil && k == KnownNotCommitted {
			return nil, e
		}
		return nil, unavailable()
	}
	return entry, e
}
func (p *PublicCore) playtestLocated(ctx context.Context, r PublicRequest, receipt world.PlaytestCreationReceipt, status int, ref string) (PublicResponse, error) {
	s := ownerScope(r.Subject)
	s.InstanceID = receipt.Instance.InstanceID
	s.BranchID = receipt.Instance.RootBranchID
	entry, e := p.readPlaytestEntry(ctx, r, s)
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	return p.playtestResponse(status, ref, map[string]any{"kind": "located", "receipt": json.RawMessage(receipt.JSON), "entryView": entry})
}

func (p *PublicCore) createPrivatePlaytestWorld(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if e := p.playtestReady(); e != nil {
		return PublicResponse{}, e
	}
	if p.config.World == nil || p.config.Memory == nil || p.config.EntryGate == nil || p.config.PresentationAdmitter == nil {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 16384 || p.config.Validator.Validate("#/$defs/CreatePrivatePlaytestWorldRequest", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	grantID := r.Parameters["grantId"]
	fp, e := world.PlaytestCreationFingerprint(grantID, r.Body)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	var request struct {
		Locale             string
		ClientCapabilities json.RawMessage
	}
	if json.Unmarshal(r.Body, &request) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var receipt world.PlaytestCreationReceipt
	found := false
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		var e error
		receipt, e = p.config.World.InspectPlaytestCreation(tx, owner(r.Subject), grantID, r.IdempotencyKey, fp)
		if errors.Is(e, world.ErrNotFound) {
			return nil
		}
		found = e == nil
		return e
	})
	if k == Reconciling {
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if found {
		return p.playtestLocated(ctx, r, receipt, 201, "PrivatePlaytestWorldLocated")
	}
	ids := map[string]string{}
	for _, kind := range []string{"operation", "instance", "branch", "source"} {
		ids[kind], e = newPublicID(kind)
		if e != nil {
			return PublicResponse{}, unavailable()
		}
	}
	s := ownerScope(r.Subject)
	s.InstanceID = ids["instance"]
	s.BranchID = ids["branch"]
	wrote := false
	k, e = p.config.UnitOfWork.Within(ctx, s, func(tx context.Context) error {
		binding, _, e := p.config.Coordinator.playtestPair(tx, s, p.config.Identity)
		if e != nil {
			return e
		}
		if s.PrincipalID != binding.Pairing.ViewerPrincipalID {
			return ErrAuthority
		}
		admission, e := p.config.Content.AdmitPrivatePlaytest(tx, contentOwner(r), grantID, binding)
		if e != nil {
			return e
		}
		projected, e := p.config.Content.ReadPrivatePlaytestProjection(tx, contentOwner(r), admission)
		if e != nil {
			return e
		}
		var caps struct {
			Locale     string
			InputModes []string
		}
		if json.Unmarshal(request.ClientCapabilities, &caps) != nil {
			return ErrInvalid
		}
		if request.Locale != projected.Grant.Metadata.Version.ContentRevision.Locale || caps.Locale != request.Locale {
			return playtestUnsupported("locale")
		}
		if e = requirePrivatePlaytestPolicyCapability(request.ClientCapabilities, projected.Grant.Metadata.Version.CompilerPolicy); e != nil {
			return e
		}
		if privateChoicePolicy(projected.Grant.Metadata.Version.CompilerPolicy) {
			choiceInput := false
			for _, mode := range caps.InputModes {
				choiceInput = choiceInput || mode == "choice"
			}
			if !choiceInput {
				return playtestUnsupported("fallback")
			}
		}
		compat, e := p.config.PresentationAdmitter.Admit(request.ClientCapabilities, projected.Projection.CompatibilityJSON)
		if e != nil {
			return e
		}
		var decision struct{ Status string }
		if json.Unmarshal(compat, &decision) != nil {
			return ErrInvalid
		}
		if decision.Status != "admitted" {
			return playtestUnsupported("fallback")
		}
		origin, e := json.Marshal(playtestOrigin(projected))
		if e != nil {
			return e
		}
		var bootstrap *savedPlaytestBootstrapAuthority
		if projected.Grant.Metadata.Version.CompilerPolicy == content.PlaytestProjectionPolicyV5 {
			entries, err := p.config.Content.CapturePrivatePlaytestCharacterBootstraps(tx, contentOwner(r), admission)
			if err != nil {
				return err
			}
			bootstrap = captureSavedPlaytestBootstraps(memoryScope(s), entries)
		}
		receipt, e = p.config.World.CreatePlaytestWorld(tx, owner(r.Subject), world.PlaytestWorldCommand{OperationID: ids["operation"], GrantID: grantID, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp, InstanceID: s.InstanceID, RootBranchID: s.BranchID, IngressSourceID: ids["source"], OriginJSON: origin, ProjectionJSON: projected.Projection.JSON, RequestJSON: r.Body, CompatibilityJSON: compat})
		if e != nil {
			return e
		}
		if !receipt.Replayed {
			wrote = true
			if projected.Grant.Metadata.Version.CompilerPolicy == content.PlaytestProjectionPolicyV5 {
				e = p.config.Memory.InitializeStoryGovernance(tx, memoryScope(s))
			} else {
				e = p.config.Memory.InitializeGovernance(tx, memoryScope(s))
			}
			if e != nil {
				return e
			}
			if _, e = p.config.Memory.CreatePlaytestIngress(tx, memoryScope(s), memory.PlaytestIngressCommand{SourceID: ids["source"], OperationID: receipt.OperationID, OriginJSON: origin, ProjectionJSON: projected.Projection.JSON, ExpiresAt: projected.Grant.Metadata.ExpiresAt}); e != nil {
				return e
			}
			if bootstrap != nil {
				for _, id := range projected.Projection.CharacterIDs {
					if _, err := p.config.Memory.BootstrapFrom(tx, memoryScope(s), id, bootstrap); err != nil {
						return err
					}
				}
			}
		}
		// The metadata envelope must be deliverable before any durable write. A
		// fresh, independently authorized entry read follows an acknowledged COMMIT.
		if _, e = p.playtestResponse(201, "PrivatePlaytestWorldLocated", map[string]any{"kind": "located", "receipt": json.RawMessage(receipt.JSON), "entryView": unavailableEntry(receipt.Instance.InstanceID)}); e != nil {
			return e
		}
		return p.config.Content.CheckPrivatePlaytestAdmission(tx, contentOwner(r), admission)
	})
	if k == Reconciling {
		if wrote {
			return PublicResponse{}, privatePlaytestWriteUnknown(receipt.OperationID)
		}
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	return p.playtestLocated(ctx, r, receipt, 201, "PrivatePlaytestWorldLocated")
}

func (p *PublicCore) readPrivatePlaytestWorldOriginal(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if e := p.playtestReady(); e != nil {
		return PublicResponse{}, e
	}
	if p.config.World == nil {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 16384 || p.config.Validator.Validate("#/$defs/PrivatePlaytestWorldOriginalReadQuery", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var q struct{ TargetID, IdempotencyKey, RequestFingerprint string }
	if json.Unmarshal(r.Body, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var receipt world.PlaytestCreationReceipt
	found := false
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		var e error
		receipt, e = p.config.World.InspectPlaytestCreation(tx, owner(r.Subject), q.TargetID, q.IdempotencyKey, q.RequestFingerprint)
		if errors.Is(e, world.ErrNotFound) {
			return nil
		}
		found = e == nil
		return e
	})
	if k == Reconciling {
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if !found {
		return p.playtestResponse(200, "PrivatePlaytestWorldOriginalReadResult", map[string]any{"kind": "not_located", "resultIsNoncommitProof": false})
	}
	return p.playtestLocated(ctx, r, receipt, 200, "PrivatePlaytestWorldOriginalReadResult")
}

func (p *PublicCore) getWorldEntryView(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if e := p.playtestReady(); e != nil {
		return PublicResponse{}, e
	}
	if p.config.World == nil {
		return PublicResponse{}, unavailable()
	}
	var instance world.WorldInstance
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		var e error
		instance, e = p.config.World.FindWorld(tx, owner(r.Subject), r.Parameters["instanceId"])
		return e
	})
	if k == Reconciling {
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	s := ownerScope(r.Subject)
	s.InstanceID = instance.InstanceID
	s.BranchID = instance.RootBranchID
	if selected:=r.Parameters["branchId"];selected!=""&&selected!=s.BranchID {
		found,err:=p.locateBranch(ctx,r,selected);if err!=nil{return PublicResponse{},publicError(err)}
		if found.InstanceID!=s.InstanceID{return PublicResponse{},publicError(world.ErrNotFound)}
		s=found
	}
	entry, e := p.readPlaytestEntry(ctx, r, s)
	if e != nil {
		return PublicResponse{}, privatePlaytestError(e)
	}
	return p.playtestResponse(200, "WorldEntryView", entry)
}
