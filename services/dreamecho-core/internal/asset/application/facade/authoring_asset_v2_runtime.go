package facade

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	identity "dreamecho.local/core/internal/identity/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
)

// The original approved text manifest stays independent. This separate manifest
// seals a real viewer material-use node; no acquisition or textual observation is
// minted, and cosmetic withdrawal never becomes a parent of the text delivery.
func (s *Service) bindAuthoringPresentationUse(ctx context.Context, v Scope, p domain.Plan, b CueBinding, ref Reference) (Reference, bool, error) {
	if !strings.HasPrefix(b.BindingID, "de_assetbinding_") {
		return ref, false, nil
	}
	if !s.config.AuthoringEnabled {
		return ref, true, ErrRevoked
	}
	source := strings.Replace(mediaCueID("authoring-asset-use-v2:"+p.RunID, v.TenantID+v.PrincipalID+v.Region+v.InstanceID+v.BranchID+b.BindingID), "de_cue_", "de_source_", 1)
	manifest, e := s.config.Memory.CreateAuthoringAssetUse(ctx, memoryScope(v), memory.AuthoringAssetUse{SourceID: source, ManifestID: strings.Replace(source, "de_source_", "de_manifest_", 1), BindingID: b.BindingID, AssetID: ref.AssetID, AssetVersion: ref.AssetVersion, ObjectVersionID: ref.ObjectVersionID, ContentHash: ref.ContentHash, LicenseVersion: ref.LicenseVersion, TurnID: p.TurnID, RunID: p.RunID, SourceManifest: p.SourceManifest, Audience: p.Audience})
	if errors.Is(e, memory.ErrBlocked) || errors.Is(e, memory.ErrNotFound) || errors.Is(e, memory.ErrConflict) || errors.Is(e, memory.ErrBudget) {
		return ref, true, ErrRevoked
	}
	if e != nil {
		return ref, true, e
	}
	ref.SourceManifest, _ = json.Marshal(manifest)
	ref.GovernanceRevision, _ = json.Marshal(manifest.GovernanceRevision)
	ref.Audience = append(json.RawMessage(nil), p.Audience...)
	if s.config.Validator.Validate("#/$defs/AssetRef", mustAuthoringJSON(ref)) != nil {
		return ref, true, ErrInvalid
	}
	return ref, true, nil
}
func mustAuthoringJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// A selected voice must already identify one real committed subtitle. Finite
// timing checks precede creation of the independent material compilation node.
func (s *Service) authoringCueEligible(b CueBinding, items []any, end, interactionAt uint64) bool {
	if !strings.HasPrefix(b.BindingID, "de_assetbinding_") {
		return true
	}
	at := b.AtOffsetMs
	switch b.Kind {
	case "background", "sound":
	case "voice":
		found := false
		for _, item := range items {
			d, ok := item.(map[string]any)
			if !ok {
				return false
			}
			text, _ := d["approvedText"].(string)
			if d["type"] == "dialogue" && d["speakerCharacterId"] == b.CharacterID && digest([]byte(text)) == b.ApprovedTextHash {
				at, found = number(d["startOffsetMs"])
				break
			}
		}
		if !found || b.SegmentEndMs <= b.SegmentStartMs || b.SegmentEndMs > 86400000 {
			return false
		}
	default:
		return false
	}
	return at < interactionAt && at <= end
}

func (s *Service) authoringPlanManifest(ctx context.Context, sub identity.Subject, v Scope, p domain.Plan, ref Reference) (bool, error) {
	if !s.config.AuthoringEnabled {
		return false, nil
	}
	r, ok := s.config.Repository.(ports.AuthoringRuntimeRepository)
	if !ok {
		return false, ErrUnavailable
	}
	var exact bool
	e := s.transactAs(ctx, v, sub, "PLAYER", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "PLAYER"); e != nil {
			return e
		}
		var e error
		exact, e = r.AuthoringPlanManifest(tx, v, p, ref)
		return e
	})
	return exact, e
}
