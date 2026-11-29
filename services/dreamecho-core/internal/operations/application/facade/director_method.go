package facade

import (
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"sort"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

const DirectorProtocol = "dreamecho.director_method.v1"

var ErrDirectorModelDispatchRequired = errors.New("independently funded one-use director dispatch required")
var ErrDirectorNotConfigured = errors.New("director method not configured")

// A future model adapter returns structured candidates only. A port is not a
// procurement capability; the current read path never invokes it in model mode.
type DirectorProposalAdapter interface {
	ProposeDirector(publicInputJSON, methodJSON []byte) ([]byte, error)
}
type DirectorActionSlot struct {
	SlotID string          `json:"slotId"`
	Kind   string          `json:"kind"`
	Label  string          `json:"label"`
	Intent json.RawMessage `json:"intent"`
}
type DirectorPublicScene struct {
	SceneID     string `json:"sceneId"`
	Title       string `json:"title"`
	Description string `json:"description"`
}
type DirectorMethodBudget struct {
	Kind           string `json:"kind"`
	ProviderCalls  uint64 `json:"providerCalls"`
	Depth          uint64 `json:"depth"`
	MaxDepth       uint64 `json:"maxDepth"`
	MaxSuggestions uint64 `json:"maxSuggestions"`
	DeadlineAt     string `json:"deadlineAt"`
}
type DirectorPublicInput struct {
	SchemaVersion      string                           `json:"schemaVersion"`
	Protocol           string                           `json:"protocol"`
	ReadScope          map[string]any                   `json:"readScope"`
	OutputAudience     map[string]any                   `json:"outputAudience"`
	WorldRevision      uint64                           `json:"worldRevision"`
	Scene              DirectorPublicScene              `json:"scene"`
	Characters         []content.PublicWorldCharacterV5 `json:"characters"`
	AvailableIntents   []DirectorActionSlot             `json:"availableIntents"`
	ConfiguredPrompts  []content.DirectorPrompt         `json:"configuredPrompts"`
	SourceManifest     memory.SourceManifest            `json:"sourceManifest"`
	GovernanceRevision memory.GovernanceRevision        `json:"governanceRevision"`
	MethodVersion      string                           `json:"methodVersion"`
	Budget             DirectorMethodBudget             `json:"budget"`
}
type DirectorCandidate struct {
	Kind        string  `json:"kind"`
	SlotID      string  `json:"slotId,omitempty"`
	CharacterID string  `json:"characterId,omitempty"`
	Expression  string  `json:"expression,omitempty"`
	Gesture     string  `json:"gesture,omitempty"`
	Intensity   *uint64 `json:"intensity,omitempty"`
	PromptID    string  `json:"promptId,omitempty"`
}
type DirectorProposal struct {
	SchemaVersion         string                `json:"schemaVersion"`
	Protocol              string                `json:"protocol"`
	MethodVersion         string                `json:"methodVersion"`
	PublicInputHash       string                `json:"publicInputHash"`
	ExpectedWorldRevision uint64                `json:"expectedWorldRevision"`
	SourceManifest        memory.SourceManifest `json:"sourceManifest"`
	OutputAudience        map[string]any        `json:"outputAudience"`
	Candidates            []DirectorCandidate   `json:"candidates"`
}

func directorID(kind string, value any) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return "de_" + kind + "_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(sum[:16])
}

// BuildDirectorPublicInput starts at the explicit public Content projection.
// It has no actor context argument and cannot read private bodies then redact.
func BuildDirectorPublicInput(s Scope, ingress memory.PlaytestIngress, state world.WorldState, now time.Time) (DirectorPublicInput, content.DirectorConfiguration, error) {
	var configSource struct {
		WorldStory struct {
			DirectorConfiguration *content.DirectorConfiguration
		}
	}
	var empty DirectorPublicInput
	if json.Unmarshal(ingress.ProjectionJSON, &configSource) != nil {
		return empty, content.DirectorConfiguration{}, ErrInvalid
	}
	if configSource.WorldStory.DirectorConfiguration == nil {
		return empty, content.DirectorConfiguration{}, ErrDirectorNotConfigured
	}
	configuration := *configSource.WorldStory.DirectorConfiguration
	p, err := validateStoryStateV5(ingress.ProjectionJSON, state)
	if err != nil {
		return empty, configuration, err
	}
	sceneIDs := []string{}
	for _, scene := range p.Scenes {
		sceneIDs = append(sceneIDs, scene.SceneID)
	}
	if configuration.Validate(sceneIDs) != nil {
		return empty, configuration, ErrInvalid
	}
	var current *content.PublicWorldSceneV5
	for n := range p.Scenes {
		if p.Scenes[n].SceneID == state.SceneID {
			current = &p.Scenes[n]
			break
		}
	}
	if current == nil {
		return empty, configuration, ErrInconsistent
	}
	actors := append([]string{}, state.PresentCharacterIDs...)
	sort.Strings(actors)
	cast := []content.PublicWorldCharacterV5{}
	for _, id := range actors {
		found := false
		for _, character := range p.Characters {
			if character.CharacterID == id {
				cast = append(cast, character)
				found = true
				break
			}
		}
		if !found {
			return empty, configuration, ErrInconsistent
		}
	}
	quantities := map[string]uint64{}
	for _, item := range state.Inventory {
		quantities[item.ItemID] = item.Quantity
	}
	slots := []DirectorActionSlot{}
	add := func(kind, label string, intent map[string]any) {
		raw, _ := json.Marshal(intent)
		slots = append(slots, DirectorActionSlot{SlotID: jsonHash(map[string]any{"kind": kind, "intent": intent}), Kind: kind, Label: label, Intent: raw})
	}
	for _, choice := range current.AuthoredChoices {
		for _, d := range state.Decisions {
			if d.ID != choice.DecisionPointID || d.Resolved {
				continue
			}
			for _, option := range choice.Options {
				for _, actual := range d.Options {
					if actual.ID == option.OptionID && actual.Available && (actual.RequiredItemID == "" || quantities[actual.RequiredItemID] > 0) {
						add("choice", option.Label, map[string]any{"type": "choose", "decisionPointId": d.ID, "optionId": option.OptionID})
					}
				}
			}
		}
	}
	if gameplay := p.WorldStory.Gameplay; gameplay != nil {
		for _, item := range gameplay.Items {
			if quantities[item.ItemID] > 0 {
				add("item", item.DisplayName, map[string]any{"type": "use_item", "itemId": item.ItemID})
			}
		}
		for _, hotspot := range gameplay.Hotspots {
			if hotspot.SceneID != state.SceneID {
				continue
			}
			for _, actual := range state.Hotspots {
				if actual.ID == hotspot.HotspotID && actual.SceneID == state.SceneID && actual.Visible {
					add("exploration", hotspot.Title, map[string]any{"type": "explore", "sceneId": state.SceneID, "hotspotId": hotspot.HotspotID})
				}
			}
		}
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i].SlotID < slots[j].SlotID })
	if len(slots) > 32 {
		slots = slots[:32]
	}
	prompts := []content.DirectorPrompt{}
	for _, prompt := range configuration.Prompts {
		if prompt.SceneID == state.SceneID {
			prompts = append(prompts, prompt)
		}
	}
	sort.Slice(prompts, func(i, j int) bool { return prompts[i].PromptID < prompts[j].PromptID })
	scope := playtestScopeIdentity(s)
	audience := map[string]any{"kind": "public_scene", "scope": scope, "sceneId": state.SceneID, "participantCharacterIds": actors, "audienceRevision": state.Revision}
	read := map[string]any{"kind": "public_scene", "scope": scope, "sceneId": state.SceneID, "observerCharacterIds": actors, "purpose": "story_generation", "permissions": []string{"metadata.read", "generation.use"}, "governanceRevision": ingress.Manifest.GovernanceRevision}
	input := DirectorPublicInput{SchemaVersion: "1", Protocol: DirectorProtocol, ReadScope: read, OutputAudience: audience, WorldRevision: state.Revision, Scene: DirectorPublicScene{current.SceneID, current.Title, current.Description}, Characters: cast, AvailableIntents: slots, ConfiguredPrompts: prompts, SourceManifest: ingress.Manifest, GovernanceRevision: ingress.Manifest.GovernanceRevision, MethodVersion: jsonHash(configuration), Budget: DirectorMethodBudget{Kind: "unfunded_pre_turn_read", ProviderCalls: 0, Depth: 1, MaxDepth: configuration.Method.MaxDepth, MaxSuggestions: configuration.Method.MaxSuggestions, DeadlineAt: now.Add(time.Duration(configuration.Method.DeadlineMS) * time.Millisecond).UTC().Format(time.RFC3339Nano)}}
	return input, configuration, nil
}

func ProposeLocalDirector(input DirectorPublicInput, c content.DirectorConfiguration, now time.Time) (DirectorProposal, error) {
	if c.Method.Mode == "requires_model_dispatch" {
		return DirectorProposal{}, ErrDirectorModelDispatchRequired
	}
	if c.Method.Mode != "deterministic_local" || c.Method.MethodID != "builtin.public_scene_guidance" || c.Method.MaxSuggestions < 1 || c.Method.MaxSuggestions > 4 || c.Method.MaxDepth < 1 || c.Method.MaxDepth > 2 || c.Method.DeadlineMS < 1 || c.Method.DeadlineMS > 1000 {
		return DirectorProposal{}, ErrInvalid
	}
	deadline, err := time.Parse(time.RFC3339Nano, input.Budget.DeadlineAt)
	if err != nil || !deadline.After(now) || input.Budget.Kind != "unfunded_pre_turn_read" || input.Budget.ProviderCalls != 0 || input.Budget.Depth != 1 || input.Budget.MaxDepth != c.Method.MaxDepth || input.Budget.MaxSuggestions != c.Method.MaxSuggestions || input.MethodVersion != jsonHash(c) {
		return DirectorProposal{}, ErrInvalid
	}
	candidates := []DirectorCandidate{}
	addStage := func() {
		if len(input.Characters) > 0 {
			intensity := c.Method.Intensity
			candidates = append(candidates, DirectorCandidate{Kind: "public_stage", CharacterID: input.Characters[int(input.WorldRevision%uint64(len(input.Characters)))].CharacterID, Expression: c.Method.Expression, Gesture: c.Method.Gesture, Intensity: &intensity})
		}
	}
	if c.Method.Focus == "dialogue" {
		addStage()
	}
	for _, slot := range input.AvailableIntents {
		if c.Method.Focus == "decision" && slot.Kind != "choice" || c.Method.Focus == "exploration" && slot.Kind == "choice" {
			continue
		}
		candidates = append(candidates, DirectorCandidate{Kind: "existing_intent", SlotID: slot.SlotID})
	}
	for _, prompt := range input.ConfiguredPrompts {
		candidates = append(candidates, DirectorCandidate{Kind: "configured_prompt", PromptID: prompt.PromptID})
	}
	if c.Method.Focus != "dialogue" {
		addStage()
	}
	if len(candidates) > int(c.Method.MaxSuggestions) {
		candidates = candidates[:c.Method.MaxSuggestions]
	}
	return DirectorProposal{SchemaVersion: "1", Protocol: DirectorProtocol, MethodVersion: input.MethodVersion, PublicInputHash: jsonHash(input), ExpectedWorldRevision: input.WorldRevision, SourceManifest: input.SourceManifest, OutputAudience: input.OutputAudience, Candidates: candidates}, nil
}

// Core independently accepts only exact current public catalog references and
// the configured public static direction. Acceptance remains display guidance.
func ValidateDirectorProposal(input DirectorPublicInput, c content.DirectorConfiguration, p DirectorProposal) error {
	if p.SchemaVersion != "1" || p.Protocol != DirectorProtocol || p.MethodVersion != input.MethodVersion || p.PublicInputHash != jsonHash(input) || p.ExpectedWorldRevision != input.WorldRevision || jsonHash(p.SourceManifest) != jsonHash(input.SourceManifest) || jsonHash(p.OutputAudience) != jsonHash(input.OutputAudience) || len(p.Candidates) > int(c.Method.MaxSuggestions) {
		return ErrInconsistent
	}
	seen := map[string]bool{}
	for _, candidate := range p.Candidates {
		key := jsonHash(candidate)
		if seen[key] {
			return ErrInvalid
		}
		seen[key] = true
		switch candidate.Kind {
		case "existing_intent":
			found := false
			for _, slot := range input.AvailableIntents {
				found = found || slot.SlotID == candidate.SlotID
			}
			if !found || candidate.CharacterID != "" || candidate.PromptID != "" || candidate.Expression != "" || candidate.Gesture != "" || candidate.Intensity != nil {
				return ErrInvalid
			}
		case "configured_prompt":
			found := false
			for _, prompt := range input.ConfiguredPrompts {
				found = found || prompt.PromptID == candidate.PromptID
			}
			if !found || candidate.SlotID != "" || candidate.CharacterID != "" || candidate.Expression != "" || candidate.Gesture != "" || candidate.Intensity != nil {
				return ErrInvalid
			}
		case "public_stage":
			found := false
			for _, character := range input.Characters {
				found = found || character.CharacterID == candidate.CharacterID
			}
			if !found || candidate.SlotID != "" || candidate.PromptID != "" || candidate.Expression != c.Method.Expression || candidate.Gesture != c.Method.Gesture || candidate.Intensity == nil || *candidate.Intensity != c.Method.Intensity {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
	}
	return nil
}

func directorGuidancePlan(input DirectorPublicInput, c content.DirectorConfiguration, p DirectorProposal, contentVersion string) map[string]any {
	skill := map[string]any{"skillId": directorID("skill", input.MethodVersion), "version": input.MethodVersion, "responsibility": "director", "inputSchemaRef": "urn:dreamecho:schema:root:v1#/$defs/DirectorMethodPublicInputV1", "outputSchemaRef": "urn:dreamecho:schema:root:v1#/$defs/DirectorProposalV1", "sourceManifest": input.SourceManifest, "allowedActions": []string{"context.read", "proposal.submit"}, "maxDepth": c.Method.MaxDepth, "deadlineMs": c.Method.DeadlineMS, "budgetOwner": "parent_turn", "failurePolicy": c.Method.FailurePolicy}
	return map[string]any{"planId": directorID("plan", []any{input.MethodVersion, p.PublicInputHash}), "schemaVersion": "1", "protocol": DirectorProtocol, "executionKind": "local_deterministic", "contentVersion": contentVersion, "configuration": c, "publicInput": input, "proposal": p, "proposalHash": jsonHash(p), "skillDefinition": skill}
}
