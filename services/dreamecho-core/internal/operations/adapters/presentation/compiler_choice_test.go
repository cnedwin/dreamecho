package presentation_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	memory "dreamecho.local/core/internal/memory/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

func choiceCompilerFixture(t *testing.T) (*adapter.Compiler, core.PresentationCommand) {
	t.Helper()
	c, _, cmd, aggregate := stageFixture(t, []int{1, 1}, false)
	cmd.EntryKind = "private_playtest"
	cmd.ContentVersion = "sha256:" + strings.Repeat("b", 64)
	// This is a deterministic display-input fixture, not a persisted Content or
	// Memory receipt. Actual governed ingress is exercised by integration tests.
	cmd.Manifest.Sources = []memory.SourceRef{{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1,
		ContentHash: "sha256:" + strings.Repeat("c", 64), GovernanceRevision: cmd.Manifest.GovernanceRevision}}
	cmd.Manifest.ManifestHash = stageHash(map[string]any{"sources": cmd.Manifest.Sources, "governanceRevision": cmd.Manifest.GovernanceRevision})
	var replaceManifest func(any)
	replaceManifest = func(value any) {
		switch value := value.(type) {
		case map[string]any:
			for key, child := range value {
				if key == "sourceManifest" {
					value[key] = stageClone(cmd.Manifest)
				} else if key == "sourceManifestHash" {
					value[key] = cmd.Manifest.ManifestHash
				} else {
					replaceManifest(child)
				}
			}
		case []any:
			for _, child := range value {
				replaceManifest(child)
			}
		}
	}
	replaceManifest(aggregate)
	stageSeal(aggregate, &cmd)
	point := "de_decisionpoint_00000000000000000000000001"
	one, two := "de_option_00000000000000000000000001", "de_option_00000000000000000000000002"
	cmd.ApprovedWorld.Decisions = []world.DecisionPoint{{ID: point, Options: []world.ChoiceOption{{ID: one, Available: true}, {ID: two, Available: true}}}}
	cmd.PublicChoices = []core.ApprovedPublicChoice{{DecisionPointID: point, SceneID: cmd.ApprovedWorld.SceneID,
		Options:    []core.ApprovedPublicChoiceOption{{OptionID: two, Label: "留下，听完这个故事。"}, {OptionID: one, Label: "Ask about <the letter> & wait."}},
		ValidUntil: time.Date(2100, 1, 1, 0, 0, 0, 123400000, time.UTC), Source: cmd.Manifest.Sources[0]}}
	return c, cmd
}

type choiceCompilerPlan struct {
	WorldRevision  uint64
	DecisionPoints []struct {
		DecisionPointID, State, ValidUntil, SubmissionRule string
		ExpectedWorldRevision                              uint64
		Options                                            []struct {
			OptionID, Label string
			Intent          struct{ Type, DecisionPointID, OptionID string }
		}
	}
	OrderedCues []struct {
		Type, InteractionID                 string
		Sequence, StartOffsetMs, DurationMs uint64
		AllowedIntentTypes                  []string
		SubmitToCore                        bool
	}
	CompatibilityRequirements struct{ RequiredCueKinds []string }
}

func TestAuthoredChoicePresentationBindsCoreStateAndPreservesPublicAuthorOrder(t *testing.T) {
	c, cmd := choiceCompilerFixture(t)
	artifact, err := c.CompilePresentation(cmd)
	if err != nil {
		t.Fatal(err)
	}
	var plan choiceCompilerPlan
	if json.Unmarshal(artifact.JSON, &plan) != nil || len(plan.DecisionPoints) != 1 {
		t.Fatal("missing actual Core-approved runtime point")
	}
	p := plan.DecisionPoints[0]
	choice := cmd.PublicChoices[0]
	if p.DecisionPointID != choice.DecisionPointID || p.ExpectedWorldRevision != cmd.ApprovedWorld.Revision || p.State != "available" || p.SubmissionRule != "core_validated_idempotent" || p.ValidUntil != choice.ValidUntil.Format(time.RFC3339Nano) {
		t.Fatal("runtime point invented lifecycle or identity", p)
	}
	if len(p.Options) != len(choice.Options) {
		t.Fatal("option count changed")
	}
	for n, option := range p.Options {
		if option.OptionID != choice.Options[n].OptionID || option.Label != choice.Options[n].Label || option.Intent.Type != "choose" || option.Intent.DecisionPointID != choice.DecisionPointID || option.Intent.OptionID != option.OptionID {
			t.Fatal("choice order/label/intent was not exact", option)
		}
	}
	last := plan.OrderedCues[len(plan.OrderedCues)-1]
	if last.Type != "interaction" || last.InteractionID != choice.DecisionPointID || !last.SubmitToCore || !reflect.DeepEqual(last.AllowedIntentTypes, []string{"choose"}) || last.DurationMs != 0 || last.Sequence != uint64(len(plan.OrderedCues)-1) {
		t.Fatal("missing bounded blocking interaction", last)
	}
	if !reflect.DeepEqual(plan.CompatibilityRequirements.RequiredCueKinds, []string{"scene", "dialogue", "expression", "gesture", "interaction"}) {
		t.Fatal("V2 compatibility was not explicit")
	}
	again, err := c.CompilePresentation(cmd)
	if err != nil || !bytes.Equal(again.JSON, artifact.JSON) || again.BodyHash != artifact.BodyHash {
		t.Fatal("same Core display inputs did not compile deterministically", err)
	}
}

func TestAuthoredChoicePresentationConsumedPointStaysAbsentWithV2Compatibility(t *testing.T) {
	c, cmd := choiceCompilerFixture(t)
	cmd.ApprovedWorld.Decisions[0].Resolved = true
	artifact, err := c.CompilePresentation(cmd)
	if err != nil {
		t.Fatal(err)
	}
	var plan choiceCompilerPlan
	if json.Unmarshal(artifact.JSON, &plan) != nil || len(plan.DecisionPoints) != 0 {
		t.Fatal("consumed point revived")
	}
	for _, cue := range plan.OrderedCues {
		if cue.Type == "interaction" {
			t.Fatal("consumed point emitted a new interaction")
		}
	}
	if !reflect.DeepEqual(plan.CompatibilityRequirements.RequiredCueKinds, []string{"scene", "dialogue", "expression", "gesture", "interaction"}) {
		t.Fatal("consumption silently downgraded V2 compatibility")
	}
}

func TestAuthoredChoicePresentationRejectsUnprovenOrIncoherentDisplayInputs(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*core.PresentationCommand)
	}{
		{"foreign_source", func(c *core.PresentationCommand) {
			c.PublicChoices[0].Source.ContentHash = "sha256:" + strings.Repeat("f", 64)
		}},
		{"foreign_scene", func(c *core.PresentationCommand) { c.PublicChoices[0].SceneID = "de_scene_00000000000000000000000002" }},
		{"foreign_decision", func(c *core.PresentationCommand) {
			c.PublicChoices[0].DecisionPointID = "de_decisionpoint_00000000000000000000000002"
		}},
		{"wrong_option_set", func(c *core.PresentationCommand) {
			c.PublicChoices[0].Options[0].OptionID = "de_option_00000000000000000000000003"
		}},
		{"duplicate_option", func(c *core.PresentationCommand) {
			c.PublicChoices[0].Options[1].OptionID = c.PublicChoices[0].Options[0].OptionID
		}},
		{"blank_label", func(c *core.PresentationCommand) { c.PublicChoices[0].Options[0].Label = " \t\n" }},
		{"oversized_label", func(c *core.PresentationCommand) { c.PublicChoices[0].Options[0].Label = strings.Repeat("界", 513) }},
		{"invalid_unicode", func(c *core.PresentationCommand) { c.PublicChoices[0].Options[0].Label = string([]byte{0xff}) }},
		{"unavailable_option", func(c *core.PresentationCommand) { c.ApprovedWorld.Decisions[0].Options[0].Available = false }},
		{"item_condition", func(c *core.PresentationCommand) {
			c.ApprovedWorld.Decisions[0].Options[0].RequiredItemID = "de_item_00000000000000000000000001"
		}},
		{"duplicate_runtime_decision", func(c *core.PresentationCommand) {
			c.ApprovedWorld.Decisions = append(c.ApprovedWorld.Decisions, c.ApprovedWorld.Decisions[0])
		}},
		{"duplicate_template", func(c *core.PresentationCommand) { c.PublicChoices = append(c.PublicChoices, c.PublicChoices[0]) }},
		{"missing_template_proof", func(c *core.PresentationCommand) { c.PublicChoices = nil }},
		{"zero_deadline", func(c *core.PresentationCommand) { c.PublicChoices[0].ValidUntil = time.Time{} }},
		{"one_option", func(c *core.PresentationCommand) {
			c.PublicChoices[0].Options = c.PublicChoices[0].Options[:1]
			c.ApprovedWorld.Decisions[0].Options = c.ApprovedWorld.Decisions[0].Options[:1]
		}},
		{"development_entry", func(c *core.PresentationCommand) { c.EntryKind = "development_fixture" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, cmd := choiceCompilerFixture(t)
			test.change(&cmd)
			if _, err := c.CompilePresentation(cmd); err == nil {
				t.Fatal("unproven public choice was compiled")
			}
		})
	}
}
