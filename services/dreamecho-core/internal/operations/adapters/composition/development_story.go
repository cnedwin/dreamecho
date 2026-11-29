package composition

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
)

type DevelopmentStory struct {
	validator    *wire.Validator
	admitter     core.PublicPresentationAdmitter
	hash         string
	scene        string
	actors       []string
	requirements []byte
}

func NewDevelopmentStory(explicit bool, raw []byte, v *wire.Validator, admitter core.PublicPresentationAdmitter) (*DevelopmentStory, error) {
	if !explicit || v == nil || admitter == nil || v.Validate("#/$defs/ContentDefinition", raw) != nil {
		return nil, errors.New("explicit canonical development story required")
	}
	var story struct {
		Characters []struct{ CharacterID string }
		Scenes     []struct {
			SceneID      string
			CharacterIDs []string
		}
		CompatibilityRequirements json.RawMessage
	}
	if json.Unmarshal(raw, &story) != nil || len(story.Scenes) != 1 || len(story.Characters) < 2 || len(story.Characters) > 3 || len(story.Scenes[0].CharacterIDs) != len(story.Characters) {
		return nil, core.ErrInvalid
	}
	known := map[string]bool{}
	for _, actor := range story.Characters {
		if known[actor.CharacterID] {
			return nil, core.ErrInvalid
		}
		known[actor.CharacterID] = true
	}
	for _, actor := range story.Scenes[0].CharacterIDs {
		if !known[actor] {
			return nil, core.ErrInvalid
		}
		delete(known, actor)
	}
	hash, e := wire.CanonicalHash(raw)
	if e != nil {
		return nil, e
	}
	return &DevelopmentStory{v, admitter, hash, story.Scenes[0].SceneID, append([]string(nil), story.Scenes[0].CharacterIDs...), append([]byte(nil), story.CompatibilityRequirements...)}, nil
}
func (s *DevelopmentStory) ContentHash() string { return s.hash }
func (s *DevelopmentStory) ResolveWorld(ctx context.Context, subject identity.Subject, raw []byte) (core.WorldEntry, error) {
	if s == nil || s.validator.Validate("#/$defs/CreateWorldInstanceRequest", raw) != nil {
		return core.WorldEntry{}, core.ErrInvalid
	}
	var request struct {
		PublishedContentVersion string
		ClientCapabilities      json.RawMessage
	}
	if json.Unmarshal(raw, &request) != nil || request.PublishedContentVersion != s.hash {
		return core.WorldEntry{}, core.ErrInvalid
	}
	admission, e := s.admitter.Admit(request.ClientCapabilities, s.requirements)
	if e != nil {
		return core.WorldEntry{}, e
	}
	var status struct{ Status string }
	if json.Unmarshal(admission, &status) != nil {
		return core.WorldEntry{}, core.ErrInvalid
	}
	if status.Status == "upgrade_required" {
		return core.WorldEntry{}, core.PublicFailure{Status: 422, Code: "DREAMECHO_PRESENTATION_INCOMPATIBLE", Retryable: false}
	}
	return core.WorldEntry{Setup: world.SetupCommand{DevelopmentFixture: true, State: world.WorldState{SceneID: s.scene, PresentCharacterIDs: append([]string(nil), s.actors...)}}, CompatibilityJSON: admission}, nil
}

type DevelopmentPricePolicy struct{ version string }

func NewDevelopmentPricePolicy(explicit bool) (*DevelopmentPricePolicy, error) {
	if !explicit {
		return nil, core.ErrPricePolicy
	}
	raw, _ := json.Marshal(map[string]any{"policy": "dreamecho.development.fixed-price.v1", "currency": "CREDIT", "units": "1"})
	hash, e := wire.CanonicalHash(raw)
	if e != nil {
		return nil, e
	}
	return &DevelopmentPricePolicy{hash}, nil
}
func (p *DevelopmentPricePolicy) Version() string { return p.version }
func (p *DevelopmentPricePolicy) Price(ctx context.Context, s core.Scope, intent world.Intent, action []byte) (core.ServerPrice, error) {
	if p == nil {
		return core.ServerPrice{}, core.ErrPricePolicy
	}
	var binding struct {
		BranchID string
		Intent   struct{ Type string }
	}
	if json.Unmarshal(action, &binding) != nil || binding.BranchID != s.BranchID || binding.Intent.Type != intent.Kind {
		return core.ServerPrice{}, core.ErrPricePolicy
	}
	hash, e := wire.CanonicalHash(action)
	if e != nil {
		return core.ServerPrice{}, core.ErrPricePolicy
	}
	return core.ServerPrice{Binding: commerce.ActionBinding{ActionType: "TURN", TargetID: s.BranchID, ActionFingerprint: hash}, Currency: "CREDIT", Version: p.version, Units: 1, Free: false}, nil
}
