package facade

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	memory "dreamecho.local/core/internal/memory/application/facade"
)

type presentationArtifactBinding struct {
	PlanID, RunID, TurnID, Locale string
	ContentVersion                string
	WorldRevision                 uint64
	SourceManifest                memory.SourceManifest
	GovernanceRevision            memory.GovernanceRevision
	DecisionPoints                json.RawMessage
	CompatibilityRequirements     struct{ RequiredCueKinds []string }
	OrderedCues                   []struct {
		Type, SceneID, InteractionID        string
		SpeakerCharacterID, CharacterID     string
		Sequence, StartOffsetMs, DurationMs uint64
		AllowedIntentTypes                  []string
		SubmitToCore                        bool
	}
}

func verifyPresentationArtifact(c PresentationCommand, a PresentationArtifact) bool {
	var plan presentationArtifactBinding
	if json.Unmarshal(a.JSON, &plan) != nil {
		return false
	}
	suffix := strings.TrimPrefix(c.ReceiptID, "de_receipt_")
	if !strings.HasPrefix(c.ReceiptID, "de_receipt_") || a.SourceID != "de_source_"+suffix || plan.PlanID != "de_plan_"+suffix || plan.RunID != c.Identity.RunID || plan.TurnID != c.Identity.TurnID || plan.Locale != c.Locale || plan.WorldRevision != c.ApprovedWorld.Revision || jsonHash(plan.SourceManifest) != jsonHash(c.Manifest) || plan.GovernanceRevision != c.Manifest.GovernanceRevision {
		return false
	}
	return verifyAuthoredChoiceArtifact(c, plan)
}

// This checks the compiler result against the independently admitted Core
// inputs. A valid wire shape alone cannot authorize a label, intent or revival.
func verifyAuthoredChoiceArtifact(c PresentationCommand, plan presentationArtifactBinding) bool {
	if c.EntryKind != "private_playtest" {
		return len(c.PublicChoices) == 0 && (c.EntryKind != "approved_experiment" || c.ContentVersion != "" && plan.ContentVersion == c.ContentVersion)
	}
	if c.ContentVersion == "" || plan.ContentVersion != c.ContentVersion {
		return false
	}
	points := []any{}
	expectedInteractions := 0
	expectedID := ""
	if len(c.PublicChoices) == 0 {
		if (len(c.ApprovedWorld.SceneCatalog) == 0 && len(c.ApprovedWorld.Decisions) != 0) || HasAvailablePresentationChoice(c.ApprovedWorld) {
			return false
		}
	} else {
		if len(c.PublicChoices) != 1 || (len(c.ApprovedWorld.SceneCatalog) == 0 && len(c.ApprovedWorld.Decisions) != 1) {
			return false
		}
		choice := c.PublicChoices[0]
		state, ok := PresentationChoiceState(c.ApprovedWorld, choice.DecisionPointID)
		if !ok {
			return false
		}
		if choice.SceneID != PresentationSceneID(c.ApprovedWorld) || choice.DecisionPointID != state.ID || choice.ValidUntil.IsZero() || len(choice.Options) < 2 || len(choice.Options) > 4 || len(choice.Options) != len(state.Options) {
			return false
		}
		found := false
		for _, source := range c.Manifest.Sources {
			if source == choice.Source {
				found = true
			}
		}
		if !found || choice.Source.SourceRevision == 0 {
			return false
		}
		available := map[string]bool{}
		for _, option := range state.Options {
			if available[option.ID] || !option.Available || option.RequiredItemID != "" {
				return false
			}
			available[option.ID] = true
		}
		options := []any{}
		seen := map[string]bool{}
		for _, option := range choice.Options {
			if seen[option.OptionID] || !available[option.OptionID] || !utf8.ValidString(option.Label) || strings.TrimSpace(option.Label) == "" || utf8.RuneCountInString(option.Label) > 512 {
				return false
			}
			seen[option.OptionID] = true
			options = append(options, map[string]any{"optionId": option.OptionID, "label": option.Label, "intent": map[string]any{"type": "choose", "decisionPointId": choice.DecisionPointID, "optionId": option.OptionID}})
		}
		if !reflect.DeepEqual(plan.CompatibilityRequirements.RequiredCueKinds, []string{"scene", "dialogue", "expression", "gesture", "interaction"}) {
			return false
		}
		if !state.Resolved {
			expectedInteractions, expectedID = 1, choice.DecisionPointID
			points = append(points, map[string]any{"decisionPointId": choice.DecisionPointID, "expectedWorldRevision": c.ApprovedWorld.Revision, "state": "available", "validUntil": choice.ValidUntil.UTC().Format(time.RFC3339Nano), "submissionRule": "core_validated_idempotent", "options": options})
		}
	}
	if len(c.ApprovedWorld.SceneCatalog) > 0 && len(c.ApprovedWorld.Decisions) > 0 && !reflect.DeepEqual(plan.CompatibilityRequirements.RequiredCueKinds, []string{"scene", "dialogue", "expression", "gesture", "interaction"}) {
		return false
	}
	if jsonHash(plan.DecisionPoints) != jsonHash(points) {
		return false
	}
	interactions, scenes := 0, 0
	var dialogueEnd uint64
	for _, cue := range plan.OrderedCues {
		if cue.Type == "dialogue" && cue.StartOffsetMs+cue.DurationMs > dialogueEnd {
			dialogueEnd = cue.StartOffsetMs + cue.DurationMs
		}
	}
	roster := map[string]bool{}
	for _, id := range PresentationCharacterIDs(c.ApprovedWorld) {
		roster[id] = true
	}
	for index, cue := range plan.OrderedCues {
		if (cue.SpeakerCharacterID != "" && !roster[cue.SpeakerCharacterID]) || (cue.CharacterID != "" && !roster[cue.CharacterID]) {
			return false
		}
		if cue.Type == "scene" {
			scenes++
			if cue.SceneID != PresentationSceneID(c.ApprovedWorld) {
				return false
			}
		}
		if cue.Type == "interaction" {
			interactions++
			if index != len(plan.OrderedCues)-1 || cue.InteractionID != expectedID || !cue.SubmitToCore || !reflect.DeepEqual(cue.AllowedIntentTypes, []string{"choose"}) || cue.DurationMs != 0 || cue.StartOffsetMs != dialogueEnd || cue.Sequence != uint64(index) {
				return false
			}
		}
	}
	return scenes == 1 && interactions == expectedInteractions
}
