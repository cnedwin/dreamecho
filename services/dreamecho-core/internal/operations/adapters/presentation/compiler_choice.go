package presentation

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	core "dreamecho.local/core/internal/operations/application/facade"
)

// Core supplies source-bound public templates even after resolution. World
// supplies the only consumption fact; neither actor prose nor a template can
// make an unavailable choice operative.
func (c *Compiler) compileAuthoredChoices(cmd core.PresentationCommand, sequence, offset int) ([]any, []any, bool, error) {
	points, cues := []any{}, []any{}
	if len(cmd.PublicChoices) == 0 {
		if cmd.EntryKind == "private_playtest" && ((len(cmd.ApprovedWorld.SceneCatalog) == 0 && len(cmd.ApprovedWorld.Decisions) != 0) || core.HasAvailablePresentationChoice(cmd.ApprovedWorld)) {
			return nil, nil, false, core.ErrInvalid
		}
		return points, cues, len(cmd.ApprovedWorld.SceneCatalog) > 0 && len(cmd.ApprovedWorld.Decisions) > 0, nil
	}
	if cmd.EntryKind != "private_playtest" || len(cmd.PublicChoices) != 1 || (len(cmd.ApprovedWorld.SceneCatalog) == 0 && (len(cmd.ApprovedWorld.Decisions) != 1 || len(cmd.ApprovedWorld.PresentCharacterIDs) != 2)) {
		return nil, nil, false, core.ErrInvalid
	}
	choice := cmd.PublicChoices[0]
	state, ok := core.PresentationChoiceState(cmd.ApprovedWorld, choice.DecisionPointID)
	if !ok {
		return nil, nil, false, core.ErrInvalid
	}
	if choice.SceneID != core.PresentationSceneID(cmd.ApprovedWorld) || choice.DecisionPointID != state.ID || choice.ValidUntil.IsZero() || len(choice.Options) < 2 || len(choice.Options) > 4 || len(state.Options) != len(choice.Options) {
		return nil, nil, false, core.ErrInvalid
	}
	sourceMatches := false
	for _, source := range cmd.Manifest.Sources {
		if source == choice.Source {
			sourceMatches = true
		}
	}
	if !sourceMatches || choice.Source.SourceRevision == 0 {
		return nil, nil, false, core.ErrInvalid
	}
	pointJSON, _ := json.Marshal(choice.DecisionPointID)
	if c.validator.Validate("#/$defs/DecisionPointId", pointJSON) != nil {
		return nil, nil, false, core.ErrInvalid
	}
	available := make(map[string]bool, len(state.Options))
	for _, option := range state.Options {
		if available[option.ID] || !option.Available || option.RequiredItemID != "" {
			return nil, nil, false, core.ErrInvalid
		}
		available[option.ID] = true
	}
	options := make([]any, 0, len(choice.Options))
	seen := make(map[string]bool, len(choice.Options))
	for _, option := range choice.Options {
		idJSON, _ := json.Marshal(option.OptionID)
		if seen[option.OptionID] || !available[option.OptionID] || !utf8.ValidString(option.Label) || strings.TrimSpace(option.Label) == "" || utf8.RuneCountInString(option.Label) > 512 || c.validator.Validate("#/$defs/OptionId", idJSON) != nil {
			return nil, nil, false, core.ErrInvalid
		}
		seen[option.OptionID] = true
		options = append(options, map[string]any{"optionId": option.OptionID, "label": option.Label,
			"intent": map[string]any{"type": "choose", "decisionPointId": choice.DecisionPointID, "optionId": option.OptionID}})
	}
	if state.Resolved {
		return points, cues, true, nil
	}
	points = append(points, map[string]any{"decisionPointId": choice.DecisionPointID, "expectedWorldRevision": cmd.ApprovedWorld.Revision,
		"state": "available", "validUntil": choice.ValidUntil.UTC().Format(time.RFC3339Nano), "options": options, "submissionRule": "core_validated_idempotent"})
	cues = append(cues, map[string]any{"cueId": "de_cue_" + stageSuffix(cmd.ReceiptID, "", "interaction", 0),
		"sequence": sequence, "startOffsetMs": offset, "durationMs": 0, "type": "interaction", "interactionId": choice.DecisionPointID,
		"allowedIntentTypes": []string{"choose"}, "submitToCore": true})
	return points, cues, true, nil
}
