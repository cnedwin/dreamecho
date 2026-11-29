package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"

	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

// preflightPrivateChoice runs only for a fresh command, after its original and
// branch barriers and before pricing/reservation. V1 retains its old path.
func (s *Service) preflightPrivateChoice(ctx context.Context, scope Scope, entry EntryAdmission, declared string, intent world.Intent) error {
	if s.config.EntryGate != nil {
		p := entry.proof
		if p == nil || p.gate != s.config.EntryGate || p.scope != scope {
			return ErrAuthority
		}
	}
	if err := checkPrivateChoicePolicy(entry, declared); err != nil {
		return err
	}
	if entry.proof == nil || entry.proof.binding.Kind != "private_playtest" || !privateChoicePolicy(entry.proof.grant.Metadata.Version.CompilerPolicy) {
		return nil
	}
	if s.config.World == nil || s.config.Memory == nil {
		return ErrInvalid
	}
	// This is the owning World's current legality check. An empty proposal grants
	// no model effects and writes no decision, event, metric, item or transition.
	approved, err := s.config.World.ValidateAction(ctx, worldScope(scope), intent, world.Proposal{})
	if errors.Is(err, world.ErrUnavailable) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	_, err = s.readApprovedPrivateChoices(ctx, scope, entry, approved.State(), nil)
	return err
}

func turnPrivateChoicePolicy(c AcceptCommand) (string, error) {
	var request struct {
		Policy json.RawMessage `json:"privatePlaytestCompilerPolicy"`
	}
	if json.Unmarshal(c.RequestJSON, &request) != nil {
		return "", ErrInvalid
	}
	return decodePrivatePlaytestPolicy(request.Policy)
}

// readApprovedPrivateChoices consumes the already captured admission. It never
// reacquires a grant after governance/branch locks or fetches an author body.
// A nil manifest is permitted only to the fresh quote/TxA pre-context callers.
func (s *Service) readApprovedPrivateChoices(ctx context.Context, scope Scope, entry EntryAdmission, state world.WorldState, manifest *memory.SourceManifest) ([]ApprovedPublicChoice, error) {
	p := entry.proof
	if s == nil || s.config.EntryGate == nil || p == nil || p.gate != s.config.EntryGate || p.scope != scope {
		return nil, ErrAuthority
	}
	if p.binding.Kind != "private_playtest" || !privateChoicePolicy(p.grant.Metadata.Version.CompilerPolicy) {
		return nil, ErrInconsistent
	}
	if s.config.Memory == nil || s.config.World == nil {
		return nil, ErrInvalid
	}
	ingress, err := s.config.Memory.ReadPlaytestIngress(ctx, memoryScope(scope))
	if err != nil {
		return nil, err
	}
	bindings, err := s.config.World.ReadPrivatePlaytestChoiceBindings(ctx, worldScope(scope))
	if err != nil {
		return nil, err
	}
	return validateApprovedPrivateChoices(scope, entry, ingress, state, bindings, manifest)
}

// These are binding checks over current facade reads, not a way to manufacture
// EntryAdmission. Labels always come from the exact governed public projection.
func validateApprovedPrivateChoices(scope Scope, entry EntryAdmission, ingress memory.PlaytestIngress, state world.WorldState, bindings []world.PrivatePlaytestChoiceBinding, manifest *memory.SourceManifest) ([]ApprovedPublicChoice, error) {
	p := entry.proof
	if p == nil || p.gate == nil || p.scope != scope || p.binding.Kind != "private_playtest" || !privateChoicePolicy(p.grant.Metadata.Version.CompilerPolicy) {
		return nil, ErrAuthority
	}
	v := p.grant.Metadata.Version
	if p.grantID == "" || p.grantID != p.grant.Metadata.GrantID || p.grant.Metadata.ExpiresAt.IsZero() || p.binding.ContentVersion != v.ContentVersion || p.binding.IngressContentHash != v.ProjectionHash || ingress.Source.SourceID != p.binding.IngressSourceID || ingress.Source.SourceRevision != 1 || ingress.Source.ContentHash != v.ProjectionHash || len(ingress.ProjectionJSON) == 0 || len(ingress.ProjectionJSON) > int(p.grant.Metadata.Limits.MaxProjectionBytes) || hash(ingress.ProjectionJSON) != v.ProjectionHash {
		return nil, ErrInconsistent
	}
	canonicalProjection, err := canonical(ingress.ProjectionJSON)
	if err != nil || !bytes.Equal(canonicalProjection, ingress.ProjectionJSON) {
		return nil, ErrInconsistent
	}
	originHash, err := canonicalHash(ingress.OriginJSON)
	boundOriginHash, boundErr := canonicalHash(p.binding.OriginJSON)
	if err != nil || boundErr != nil || originHash != boundOriginHash {
		return nil, ErrInconsistent
	}
	var origin struct {
		Kind, GrantID string
		Version       content.PlaytestVersionMetadata
	}
	if json.Unmarshal(ingress.OriginJSON, &origin) != nil || origin.Kind != "private_playtest_content" || origin.GrantID != p.grantID || origin.Version != v {
		return nil, ErrInconsistent
	}
	if v.CompilerPolicy == content.PlaytestProjectionPolicyV5 {
		return validateApprovedStoryChoicesV5(entry, ingress, state, bindings, manifest)
	}
	var projection struct {
		SchemaVersion, CompilerPolicy, Title, Synopsis string
		Scene                                          struct {
			SceneID, Title             string
			AuthoredChoices            []content.AuthoredChoiceTemplate
			AuthoredChoiceConsequences []content.AuthoredChoiceConsequences
			AuthoredSceneTransitions   []content.AuthoredSceneTransitions
		}
		NextScene                             struct{ SceneID string }
		Characters, CompatibilityRequirements json.RawMessage
	}
	if json.Unmarshal(ingress.ProjectionJSON, &projection) != nil || projection.SchemaVersion != map[string]string{content.PlaytestProjectionPolicyV2: "2", content.PlaytestProjectionPolicyV3: "3", content.PlaytestProjectionPolicyV4: "4"}[v.CompilerPolicy] || projection.CompilerPolicy != v.CompilerPolicy || len(projection.Scene.AuthoredChoices) != 1 || projection.Scene.AuthoredChoices[0].Validate() != nil || projection.Scene.SceneID != ingress.SceneID || !privateWorldSceneMatches(ingress.ProjectionJSON, state, ingress.SceneID) {
		return nil, ErrInconsistent
	}
	castHash, castErr := canonicalHash(projection.Characters)
	capabilityHash, capErr := canonicalHash(projection.CompatibilityRequirements)
	if castErr != nil || capErr != nil || castHash != v.CastHash || capabilityHash != v.CapabilityHash {
		return nil, ErrInconsistent
	}
	var cast []struct{ CharacterID string }
	if json.Unmarshal(projection.Characters, &cast) != nil || len(cast) != 2 || cast[0].CharacterID >= cast[1].CharacterID || !samePrivateChoiceRoster([]string{cast[0].CharacterID, cast[1].CharacterID}, ingress.CharacterIDs) || !samePrivateChoiceRoster(ingress.CharacterIDs, state.PresentCharacterIDs) {
		return nil, ErrInconsistent
	}
	if (projection.CompilerPolicy == content.PlaytestProjectionPolicyV3 || projection.CompilerPolicy == content.PlaytestProjectionPolicyV4) && (len(projection.Scene.AuthoredChoiceConsequences) != 1 || content.ValidateAuthoredChoiceConsequences(projection.Scene.AuthoredChoices, projection.Scene.AuthoredChoiceConsequences, ingress.CharacterIDs) != nil) {
		return nil, ErrInconsistent
	}
	template := projection.Scene.AuthoredChoices[0]
	if len(bindings) != 1 || bindings[0].DecisionPointID != template.DecisionPointID || bindings[0].SceneID != projection.Scene.SceneID || len(state.Decisions) != 1 || state.Decisions[0].ID != template.DecisionPointID || len(state.Decisions[0].Options) != len(template.Options) {
		return nil, ErrInconsistent
	}
	actualOptions := make(map[string]bool, len(template.Options))
	for _, option := range state.Decisions[0].Options {
		if actualOptions[option.ID] || !option.Available || option.RequiredItemID != "" {
			return nil, ErrInconsistent
		}
		actualOptions[option.ID] = true
	}
	result := ApprovedPublicChoice{DecisionPointID: template.DecisionPointID, SceneID: PresentationSceneID(state), ValidUntil: p.grant.Metadata.ExpiresAt, Source: ingress.Source, Options: make([]ApprovedPublicChoiceOption, 0, len(template.Options))}
	for _, option := range template.Options {
		if !actualOptions[option.OptionID] {
			return nil, ErrInconsistent
		}
		result.Options = append(result.Options, ApprovedPublicChoiceOption{OptionID: option.OptionID, Label: option.Label})
	}
	if manifest != nil {
		matches := 0
		for _, source := range manifest.Sources {
			if source.SourceID == ingress.Source.SourceID {
				if source.SourceRevision != ingress.Source.SourceRevision || source.ContentHash != ingress.Source.ContentHash {
					return nil, ErrInconsistent
				}
				matches++
			}
		}
		if matches != 1 {
			return nil, ErrInconsistent
		}
	}
	// Include resolved templates too: V2 compatibility remains truthful while the
	// presentation compiler omits the consumed point using ApprovedWorld state.
	return []ApprovedPublicChoice{result}, nil
}

func samePrivateChoiceRoster(first, second []string) bool {
	if len(first) != 2 || len(second) != 2 || first[0] == first[1] || second[0] == second[1] {
		return false
	}
	a, b := append([]string(nil), first...), append([]string(nil), second...)
	sort.Strings(a)
	sort.Strings(b)
	return a[0] == b[0] && a[1] == b[1]
}
