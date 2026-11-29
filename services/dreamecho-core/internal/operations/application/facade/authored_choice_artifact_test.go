package facade

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

// These are binding-guard inputs. Complete wire validation and real compiler
// output are independently exercised by compiler and PostgreSQL tests.
func choiceArtifactGuardFixture() (PresentationCommand, map[string]any) {
	suffix := strings.Repeat("0", 26)
	source := memory.SourceRef{SourceID: "de_source_" + suffix, SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
	point, one, two := "de_decisionpoint_"+suffix, "de_option_"+suffix, "de_option_00000000000000000000000001"
	choice := ApprovedPublicChoice{DecisionPointID: point, SceneID: "de_scene_" + suffix, ValidUntil: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC), Source: source,
		Options: []ApprovedPublicChoiceOption{{OptionID: one, Label: "Stay"}, {OptionID: two, Label: "Leave"}}}
	cmd := PresentationCommand{EntryKind: "private_playtest", ContentVersion: "sha256:" + strings.Repeat("b", 64), ReceiptID: "de_receipt_" + suffix, Locale: "en-US",
		Identity: Identity{RunID: "de_run_" + suffix, TurnID: "de_turn_" + suffix}, Manifest: memory.SourceManifest{ManifestHash: "sha256:" + strings.Repeat("c", 64), Sources: []memory.SourceRef{source}},
		ApprovedWorld: world.WorldState{SceneID: choice.SceneID, Revision: 1, Decisions: []world.DecisionPoint{{ID: point, Options: []world.ChoiceOption{{ID: one, Available: true}, {ID: two, Available: true}}}}}, PublicChoices: []ApprovedPublicChoice{choice}}
	opts := []any{}
	for _, option := range choice.Options {
		opts = append(opts, map[string]any{"optionId": option.OptionID, "label": option.Label, "intent": map[string]any{"type": "choose", "decisionPointId": point, "optionId": option.OptionID}})
	}
	plan := map[string]any{"planId": "de_plan_" + suffix, "runId": cmd.Identity.RunID, "turnId": cmd.Identity.TurnID, "locale": cmd.Locale, "worldRevision": cmd.ApprovedWorld.Revision, "contentVersion": cmd.ContentVersion,
		"sourceManifest": cmd.Manifest, "governanceRevision": cmd.Manifest.GovernanceRevision,
		"decisionPoints":            []any{map[string]any{"decisionPointId": point, "expectedWorldRevision": uint64(1), "state": "available", "validUntil": choice.ValidUntil.Format(time.RFC3339Nano), "submissionRule": "core_validated_idempotent", "options": opts}},
		"orderedCues":               []any{map[string]any{"type": "scene", "sceneId": choice.SceneID, "sequence": 0}, map[string]any{"type": "interaction", "interactionId": point, "sequence": 1, "startOffsetMs": 0, "durationMs": 0, "allowedIntentTypes": []string{"choose"}, "submitToCore": true}},
		"compatibilityRequirements": map[string]any{"requiredCueKinds": []string{"scene", "dialogue", "expression", "gesture", "interaction"}}}
	return cmd, plan
}

func TestAuthoredChoiceArtifactGuardRejectsForgedOrRevivedRuntimeChoices(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*PresentationCommand, map[string]any)
		valid  bool
	}{
		{"valid", func(*PresentationCommand, map[string]any) {}, true},
		{"changed_label", func(_ *PresentationCommand, p map[string]any) {
			p["decisionPoints"].([]any)[0].(map[string]any)["options"].([]any)[0].(map[string]any)["label"] = "Forged"
		}, false},
		{"changed_intent", func(_ *PresentationCommand, p map[string]any) {
			p["decisionPoints"].([]any)[0].(map[string]any)["options"].([]any)[0].(map[string]any)["intent"] = map[string]any{"type": "say", "text": "invented action"}
		}, false},
		{"changed_deadline", func(_ *PresentationCommand, p map[string]any) {
			p["decisionPoints"].([]any)[0].(map[string]any)["validUntil"] = "2100-01-02T00:00:00Z"
		}, false},
		{"changed_revision", func(_ *PresentationCommand, p map[string]any) {
			p["decisionPoints"].([]any)[0].(map[string]any)["expectedWorldRevision"] = 2
		}, false},
		{"missing_point", func(_ *PresentationCommand, p map[string]any) { p["decisionPoints"] = []any{} }, false},
		{"missing_cue", func(_ *PresentationCommand, p map[string]any) { p["orderedCues"] = p["orderedCues"].([]any)[:1] }, false},
		{"extra_cue", func(_ *PresentationCommand, p map[string]any) {
			c := p["orderedCues"].([]any)
			p["orderedCues"] = append(c, c[1])
		}, false},
		{"interaction_must_be_last", func(_ *PresentationCommand, p map[string]any) {
			p["orderedCues"] = append(p["orderedCues"].([]any), map[string]any{"cueId": "de_cue_00000000000000000000000002", "type": "expression", "characterId": "de_character_00000000000000000000000001", "expression": "neutral", "intensity": 0, "sequence": 2, "startOffsetMs": 0, "durationMs": 0})
		}, false},
		{"foreign_source", func(c *PresentationCommand, _ map[string]any) {
			c.PublicChoices[0].Source.ContentHash = "sha256:" + strings.Repeat("f", 64)
		}, false},
		{"consumed_revived", func(c *PresentationCommand, _ map[string]any) { c.ApprovedWorld.Decisions[0].Resolved = true }, false},
		{"consumed_empty_v2", func(c *PresentationCommand, p map[string]any) {
			c.ApprovedWorld.Decisions[0].Resolved = true
			p["decisionPoints"] = []any{}
			p["orderedCues"] = p["orderedCues"].([]any)[:1]
		}, true},
		{"consumed_downgrade", func(c *PresentationCommand, p map[string]any) {
			c.ApprovedWorld.Decisions[0].Resolved = true
			p["decisionPoints"] = []any{}
			p["orderedCues"] = p["orderedCues"].([]any)[:1]
			p["compatibilityRequirements"] = map[string]any{"requiredCueKinds": []string{"scene", "dialogue", "expression", "gesture"}}
		}, false},
		{"v1_forged_point", func(c *PresentationCommand, _ map[string]any) { c.PublicChoices = nil; c.ApprovedWorld.Decisions = nil }, false},
		{"wrong_content_version", func(_ *PresentationCommand, p map[string]any) {
			p["contentVersion"] = "sha256:" + strings.Repeat("d", 64)
		}, false},
		{"unknown_entry_kind", func(c *PresentationCommand, _ map[string]any) { c.EntryKind = "unknown" }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd, plan := choiceArtifactGuardFixture()
			test.change(&cmd, plan)
			raw, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			artifact := PresentationArtifact{SourceID: "de_source_" + strings.TrimPrefix(cmd.ReceiptID, "de_receipt_"), JSON: raw, BodyHash: hash(raw)}
			if got := verifyPresentationArtifact(cmd, artifact); got != test.valid {
				t.Fatalf("choice binding validity=%v, want %v", got, test.valid)
			}
		})
	}
}
