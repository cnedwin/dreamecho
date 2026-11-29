package facade

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"time"
)

func approvedExperimentReaderPolicy(raw json.RawMessage) (string, error) {
	var caps struct{ SupportedApprovedExperimentPolicies []string }
	if json.Unmarshal(raw, &caps) != nil || len(caps.SupportedApprovedExperimentPolicies) < 1 || len(caps.SupportedApprovedExperimentPolicies) > 2 {
		return "", approvedExperimentUnsupported("reader_policy")
	}
	seen := map[string]bool{}
	selected := content.ApprovedExperimentPolicyV1
	for _, policy := range caps.SupportedApprovedExperimentPolicies {
		if seen[policy] || (policy != content.ApprovedExperimentPolicyV1 && policy != content.ApprovedExperimentPolicyV2) {
			return "", approvedExperimentUnsupported("reader_policy")
		}
		seen[policy] = true
		if policy == content.ApprovedExperimentPolicyV2 {
			selected = policy
		}
	}
	return selected, nil
}

func approvedExperimentRequestedPolicies(raw json.RawMessage) ([]string, error) {
	selected, e := approvedExperimentReaderPolicy(raw)
	if e != nil {
		return nil, e
	}
	result := []string{selected}
	var c struct{ SupportedApprovedExperimentPolicies []string }
	if json.Unmarshal(raw, &c) != nil {
		return nil, ErrInvalid
	}
	if selected == content.ApprovedExperimentPolicyV2 {
		for _, policy := range c.SupportedApprovedExperimentPolicies {
			if policy == content.ApprovedExperimentPolicyV1 {
				result = append(result, policy)
			}
		}
	}
	return result, nil
}

func approvedExperimentReceiptV2(raw []byte) bool {
	var q struct {
		EntryBinding struct {
			Origin struct {
				Grant struct{ CompilerPolicy string }
			}
		}
	}
	return json.Unmarshal(raw, &q) == nil && q.EntryBinding.Origin.Grant.CompilerPolicy == content.ApprovedExperimentPolicyV2
}
func approvedExperimentEntryVersionV2(v map[string]any) bool {
	raw, e := json.Marshal(v["binding"])
	if e != nil {
		return false
	}
	var q struct {
		Origin struct {
			Grant struct{ CompilerPolicy string }
		}
	}
	return json.Unmarshal(raw, &q) == nil && q.Origin.Grant.CompilerPolicy == content.ApprovedExperimentPolicyV2
}

func (p *PublicCore) approvedExperimentEntryV2(ctx context.Context, r PublicRequest, s Scope, a EntryAdmission, ingress memory.ApprovedExperimentIngress, state world.WorldState) (map[string]any, error) {
	proof := a.proof
	if proof == nil || proof.approved == nil || ingress.Source.SourceID != proof.binding.IngressSourceID || ingress.Source.ContentHash != proof.binding.IngressContentHash || len(ingress.Manifest.Sources) != 1 || ingress.Manifest.Sources[0] != ingress.Source {
		return nil, ErrInconsistent
	}
	full, e := content.DecodeApprovedExperimentProjectionV2(ingress.ProjectionJSON)
	if e != nil {
		return nil, e
	}
	view, e := content.CurrentApprovedExperimentViewV2(full, state.SceneID, state.PresentCharacterIDs)
	if e != nil {
		return nil, ErrInconsistent
	}
	raw, e := json.Marshal(view)
	if e != nil {
		return nil, e
	}
	viewHash, e := canonicalHash(raw)
	if e != nil {
		return nil, e
	}
	var displayActors []string
	for _, scene := range full.Scenes {
		if scene.SceneID == PresentationSceneID(state) {
			displayActors = scene.CharacterIDs
		}
	}
	display, e := content.CurrentApprovedExperimentViewV2(full, PresentationSceneID(state), displayActors)
	if e != nil {
		return nil, ErrInconsistent
	}
	displayRaw, e := json.Marshal(display)
	if e != nil {
		return nil, e
	}
	displayHash, e := canonicalHash(displayRaw)
	if e != nil {
		return nil, e
	}
	openingRaw, e := json.Marshal(full.WorldStory.Opening)
	if e != nil {
		return nil, e
	}
	openingHash, e := canonicalHash(openingRaw)
	if e != nil {
		return nil, e
	}
	issued, e := p.config.EntryGate.Tail(ctx, s, a)
	if e != nil {
		return nil, e
	}
	expiry := issued.Add(15 * time.Second)
	for _, u := range []time.Time{proof.approved.Grant.ExpiresAt, r.Subject.ExpiresAt, proof.authorizationExpiresAt} {
		if u.Before(expiry) {
			expiry = u
		}
	}
	if issued.IsZero() || !expiry.After(issued) {
		return unavailableEntry(s.InstanceID), nil
	}
	scope := playtestScopeIdentity(s)
	actors := append([]string{}, state.PresentCharacterIDs...)
	read := map[string]any{"kind": "public_scene", "scope": scope, "sceneId": state.SceneID, "observerCharacterIds": actors, "purpose": "story_generation", "permissions": []string{"metadata.read", "private_body.read"}, "governanceRevision": ingress.Manifest.GovernanceRevision}
	audience := map[string]any{"kind": "public_scene", "scope": scope, "sceneId": state.SceneID, "participantCharacterIds": actors, "audienceRevision": state.Revision}
	displayRevision := state.Revision
	if displayRevision > 0 {
		displayRevision--
	}
	displayAudience := map[string]any{"kind": "public_scene", "scope": scope, "sceneId": PresentationSceneID(state), "participantCharacterIds": displayActors, "audienceRevision": displayRevision}
	lease := map[string]any{"kind": "owner_bound", "principalId": r.Subject.PrincipalID, "sessionEpoch": r.Subject.SessionEpoch, "authorizationVersion": r.Subject.AuthorizationVersion, "entryBindingHash": proof.binding.BindingHash, "sourceManifestHash": ingress.Manifest.ManifestHash, "issuedAt": playtestTimestamp(issued), "expiresAt": playtestTimestamp(expiry)}
	return map[string]any{"kind": "available", "binding": json.RawMessage(proof.binding.JSON), "worldRevision": state.Revision, "projection": view, "presentationProjection": display, "presentationProjectionHash": displayHash, "presentationAudience": displayAudience, "sourceProjectionHash": ingress.Source.ContentHash, "projectionHash": viewHash, "initialOpening": map[string]any{"kind": "authored_initial_history", "entrySceneId": full.Scene.SceneID, "sourceProjectionHash": ingress.Source.ContentHash, "openingHash": openingHash, "opening": full.WorldStory.Opening}, "ingressSource": ingress.Source, "sourceManifest": ingress.Manifest, "watermark": ingress.Watermark, "readScope": read, "outputAudience": audience, "lease": lease}, nil
}
