package facade

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"sort"
	"strconv"

	"dreamecho.local/core/internal/asset/domain"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

type CueBinding = domain.CueBinding

func (s *Service) BindCue(ctx context.Context, sub identity.Subject, c CueBinding) error {
	if e := s.ready(); e != nil {
		return e
	}
	if !typed(c.BindingID, "cue") || !typed(c.GrantID, "playtestgrant") || !typed(c.SceneID, "scene") || !typed(c.AssetID, "asset") || c.AssetVersion < 1 || c.AssetVersion > 9007199254740991 || c.AtOffsetMs > 86400000 {
		return ErrInvalid
	}
	switch c.Kind {
	case "background":
		if (c.Fit != "cover" && c.Fit != "contain") || c.CharacterID != "" || c.ApprovedTextHash != "" || c.Channel != "" || c.SegmentEndMs != 0 {
			return ErrInvalid
		}
	case "sound":
		if (c.Channel != "music" && c.Channel != "effect" && c.Channel != "ambient") || c.VolumePercent > 100 || c.CharacterID != "" || c.ApprovedTextHash != "" || c.Fit != "" || c.SegmentEndMs != 0 {
			return ErrInvalid
		}
	case "voice":
		if !typed(c.CharacterID, "character") || !hashPattern.MatchString(c.ApprovedTextHash) || c.SegmentEndMs <= c.SegmentStartMs || c.SegmentEndMs > 86400000 || c.Channel != "" || c.Fit != "" || c.Loop {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		return s.config.Repository.BindCue(tx, owner(sub), c)
	})
}
func mediaCueID(plan, binding string) string {
	h := sha256.Sum256([]byte("dreamecho.media.cue.v1\x00" + plan + "\x00" + binding))
	return "de_cue_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(h[:16])
}
func number(v any) (uint64, bool) {
	switch n := v.(type) {
	case uint64:
		return n, n <= 9007199254740991
	case int:
		if n < 0 {
			return 0, false
		}
		return uint64(n), uint64(n) <= 9007199254740991
	case json.Number:
		x, e := strconv.ParseUint(string(n), 10, 53)
		return x, e == nil
	}
	return 0, false
}

// AttachPresentationMedia runs only inside Core's existing TxB after its text
// artifact was independently verified. It does no storage/provider/network I/O,
// changes no dialogue, choices or SourceManifest, and never edits a committed plan.
// An unavailable optional asset is omitted, leaving the original approved text.
func (s *Service) AttachPresentationMedia(ctx context.Context, v Scope, original []byte) ([]byte, error) {
	if s == nil || !s.config.Enabled {
		return bytes.Clone(original), nil
	}
	if s.config.Validator.Validate("#/$defs/PresentationPlan", original) != nil {
		return nil, ErrInvalid
	}
	var p domain.Plan
	if json.Unmarshal(original, &p) != nil || len(p.AssetManifest.Assets) != 0 {
		return nil, ErrInvalid
	}
	var audience struct {
		Kind  string
		Scope struct{ TenantID, InstanceID, BranchID string }
	}
	if json.Unmarshal(p.Audience, &audience) != nil || audience.Kind != "public_scene" || audience.Scope.TenantID != v.TenantID || audience.Scope.InstanceID != v.InstanceID || audience.Scope.BranchID != v.BranchID {
		return nil, ErrInvalid
	}
	if e := s.checkManifest(ctx, v, p.SourceManifest); e != nil {
		return bytes.Clone(original), nil
	}
	var plan map[string]any
	decoder := json.NewDecoder(bytes.NewReader(original))
	decoder.UseNumber()
	if decoder.Decode(&plan) != nil {
		return nil, ErrInvalid
	}
	items, ok := plan["orderedCues"].([]any)
	if !ok {
		return nil, ErrInvalid
	}
	scene := ""
	end := uint64(0)
	interactionAt := uint64(86400001)
	for _, item := range items {
		cue, ok := item.(map[string]any)
		if !ok {
			return nil, ErrInvalid
		}
		at, valid := number(cue["startOffsetMs"])
		duration, validDuration := number(cue["durationMs"])
		if !valid || !validDuration {
			return nil, ErrInvalid
		}
		if cue["type"] == "scene" {
			scene, _ = cue["sceneId"].(string)
		}
		if cue["type"] == "dialogue" && at+duration > end {
			end = at + duration
		}
		if cue["type"] == "interaction" && at < interactionAt {
			interactionAt = at
		}
	}
	if !typed(scene, "scene") {
		return nil, ErrInvalid
	}
	bindings, e := s.config.Repository.PresentationMedia(ctx, v, scene)
	if e != nil {
		return nil, e
	}
	if len(bindings) > 8 {
		return bytes.Clone(original), nil
	}
	refs := []Reference{}
	seen := map[string]bool{}
	kinds := map[string]bool{}
	for _, selected := range bindings {
		b, ref := selected.Binding, selected.Reference
		if !s.authoringCueEligible(b, items, end, interactionAt) {
			continue
		}
		var authored bool
		ref, authored, e = s.bindAuthoringPresentationUse(ctx, v, p, b, ref)
		if e != nil {
			if errors.Is(e, ErrUnavailable) || errors.Is(e, ErrRevoked) {
				continue
			}
			return nil, e
		}
		if !authored {
			ref.Audience = bytes.Clone(p.Audience)
			ref.SourceManifest = bytes.Clone(p.SourceManifest)
			var manifest struct {
				GovernanceRevision json.RawMessage `json:"governanceRevision"`
			}
			if json.Unmarshal(p.SourceManifest, &manifest) != nil {
				return nil, ErrInvalid
			}
			ref.GovernanceRevision = manifest.GovernanceRevision
		}
		a, e := s.config.Repository.Authorize(ctx, v, ref)
		if e != nil {
			if errors.Is(e, ErrUnavailable) || errors.Is(e, ErrRevoked) {
				continue
			}
			return nil, e
		}
		at := b.AtOffsetMs
		cue := map[string]any{"cueId": mediaCueID(p.PlanID, b.BindingID), "type": b.Kind, "startOffsetMs": at, "durationMs": 0, "asset": ref}
		switch b.Kind {
		case "background":
			if a.Version.MediaType != "IMAGE" && a.Version.MediaType != "VIDEO" {
				continue
			}
			cue["fit"] = b.Fit
		case "sound":
			if a.Version.MediaType != "AUDIO" {
				continue
			}
			cue["channel"], cue["volumePercent"], cue["loop"] = b.Channel, b.VolumePercent, b.Loop
		case "voice":
			if a.Version.MediaType != "AUDIO" {
				continue
			}
			found := false
			for _, item := range items {
				d := item.(map[string]any)
				text, _ := d["approvedText"].(string)
				if d["type"] == "dialogue" && d["speakerCharacterId"] == b.CharacterID && digest([]byte(text)) == b.ApprovedTextHash {
					at, _ = number(d["startOffsetMs"])
					cue["startOffsetMs"], cue["durationMs"], cue["characterId"], cue["segmentStartMs"], cue["segmentEndMs"], cue["subtitleCueId"], cue["availability"], cue["fallback"] = at, b.SegmentEndMs-b.SegmentStartMs, b.CharacterID, b.SegmentStartMs, b.SegmentEndMs, d["cueId"], "ready", "text_only"
					found = true
					break
				}
			}
			if !found {
				continue
			}
		default:
			continue
		}
		if at >= interactionAt || at > end {
			continue
		}
		items = append(items, cue)
		kinds[b.Kind] = true
		key := ref.AssetID + "/" + strconv.FormatUint(ref.AssetVersion, 10)
		if !seen[key] {
			seen[key] = true
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 {
		return bytes.Clone(original), nil
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, _ := number(items[i].(map[string]any)["startOffsetMs"])
		b, _ := number(items[j].(map[string]any)["startOffsetMs"])
		return a < b
	})
	// Original values are json.Number; newly admitted cue offsets are uint64.
	// Convert only these finite numeric fields, preserving original text/choices.
	for i, item := range items {
		item.(map[string]any)["sequence"] = i
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].AssetID == refs[j].AssetID {
			return refs[i].AssetVersion < refs[j].AssetVersion
		}
		return refs[i].AssetID < refs[j].AssetID
	})
	manifest := map[string]any{"assets": refs, "governanceRevision": plan["governanceRevision"]}
	version, e := canonical(manifest)
	if e != nil {
		return nil, e
	}
	manifest["manifestVersion"] = version
	plan["assetManifest"], plan["assetManifestVersion"], plan["orderedCues"] = manifest, version, items
	requirements, ok := plan["compatibilityRequirements"].(map[string]any)
	if !ok {
		return nil, ErrInvalid
	}
	required, ok := requirements["requiredCueKinds"].([]any)
	if !ok {
		return nil, ErrInvalid
	}
	for _, kind := range []string{"background", "sound", "voice"} {
		if kinds[kind] {
			present := false
			for _, old := range required {
				if old == kind {
					present = true
				}
			}
			if !present {
				required = append(required, kind)
			}
		}
	}
	requirements["requiredCueKinds"] = required
	out, e := json.Marshal(plan)
	if e == nil {
		out, e = jsoncanonicalizer.Transform(out)
	}
	if e != nil || s.config.Validator.Validate("#/$defs/PresentationPlan", out) != nil {
		return nil, ErrInvalid
	}
	// Finite optional media additions cannot rewrite approved story material.
	var final domain.Plan
	if json.Unmarshal(out, &final) != nil || final.PlanID != p.PlanID || final.RunID != p.RunID || final.TurnID != p.TurnID || !equal(final.SourceManifest, p.SourceManifest) || !equal(final.Audience, p.Audience) {
		return nil, ErrInvalid
	}
	return out, nil
}
