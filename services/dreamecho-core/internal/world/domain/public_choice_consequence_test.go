package domain_test

import (
	"dreamecho.local/core/internal/world/domain"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func publicID(kind string, n int) string {
	return "de_" + kind + "_" + strings.Repeat(string(rune('0'+n)), 26)
}
func publicChoiceFixture() (domain.WorldState, domain.PublicChoiceConsequence) {
	w := domain.WorldState{SceneID: publicID("scene", 0), PresentCharacterIDs: []string{publicID("character", 0), publicID("character", 1)}, Decisions: []domain.DecisionPoint{{ID: publicID("decisionpoint", 0), Options: []domain.ChoiceOption{{ID: publicID("option", 0), Available: true}, {ID: publicID("option", 1), Available: true}}}}}
	c := domain.PublicChoiceConsequence{DecisionPointID: w.Decisions[0].ID, CharacterID: w.PresentCharacterIDs[0], InitialValue: 50, Minimum: 0, Maximum: 100, Options: []domain.PublicChoiceOptionEffect{{OptionID: publicID("option", 0), RuleID: publicID("rule", 0), Delta: 5}, {OptionID: publicID("option", 1), RuleID: publicID("rule", 1), Delta: -10}}}
	return w, c
}
func TestPublicChoiceRulesUseExistingKernelOnceWithoutMutation(t *testing.T) {
	before, c := publicChoiceFixture()
	copyBefore, _ := publicChoiceFixture()
	initial, rules, err := domain.PreparePublicChoiceRules(before, c)
	if err != nil || len(rules) != 2 || len(initial.Relationships) != 1 || initial.Relationships[0].Value != 50 || !reflect.DeepEqual(before, copyBefore) {
		t.Fatal("invalid initialization or input mutation", err)
	}
	intent := domain.ChooseIntent{DecisionPointID: c.DecisionPointID, OptionID: c.Options[0].OptionID}
	got, err := domain.Evaluate(initial, intent, domain.Proposal{}, rules)
	if err != nil || got.State.Relationships[0].Value != 55 || got.State.Relationships[0].Revision != 1 || len(got.RelationshipChanges) != 1 || got.RelationshipChanges[0].Before != 50 || got.RelationshipChanges[0].Delta != 5 || got.RelationshipChanges[0].After != 55 || !got.State.Decisions[0].Resolved {
		t.Fatal("source rule did not produce one exact public effect", got, err)
	}
	if _, err = domain.Evaluate(got.State, intent, domain.Proposal{}, rules); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatal("consumed choice applied twice", err)
	}
	if _, _, err = domain.PreparePublicChoiceRules(got.State, c); err == nil {
		t.Fatal("committed public meter reset")
	}
	if initial.Relationships[0].Value != 50 || initial.Decisions[0].Resolved {
		t.Fatal("kernel mutated initial state")
	}
}
func TestPublicChoiceRulesRejectUnboundOrUnsafeDeclarationsWhole(t *testing.T) {
	for name, mutate := range map[string]func(*domain.WorldState, *domain.PublicChoiceConsequence){
		"foreign_actor": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) {
			c.CharacterID = publicID("character", 2)
		},
		"foreign_choice": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) {
			c.DecisionPointID = publicID("decisionpoint", 2)
		},
		"missing_effect": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) { c.Options = c.Options[:1] },
		"order": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) {
			c.Options[0], c.Options[1] = c.Options[1], c.Options[0]
		},
		"duplicate_rule": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) {
			c.Options[1].RuleID = c.Options[0].RuleID
		},
		"wrong_rule_kind": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) {
			c.Options[0].RuleID = publicID("writer", 0)
		},
		"delta":   func(w *domain.WorldState, c *domain.PublicChoiceConsequence) { c.Options[0].Delta = 11 },
		"initial": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) { c.InitialValue = 0 },
		"bounds":  func(w *domain.WorldState, c *domain.PublicChoiceConsequence) { c.Minimum = -1 },
		"existing_meter": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) {
			w.Relationships = []domain.RelationshipState{{CharacterID: c.CharacterID, Metric: domain.Trust, Value: 99}}
		},
		"resolved": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) { w.Decisions[0].Resolved = true },
		"revision": func(w *domain.WorldState, c *domain.PublicChoiceConsequence) { w.Revision = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			w, c := publicChoiceFixture()
			mutate(&w, &c)
			state, rules, err := domain.PreparePublicChoiceRules(w, c)
			if err == nil || len(rules) != 0 || !reflect.DeepEqual(state, domain.WorldState{}) {
				t.Fatal("invalid declaration produced partial state/rules", err)
			}
		})
	}
}
func TestPublicChoiceRulesKeepNeutralExplicitAndRejectModelDeltaAuthority(t *testing.T) {
	w, c := publicChoiceFixture()
	c.Options[0].Delta = 0
	initial, rules, err := domain.PreparePublicChoiceRules(w, c)
	if err != nil {
		t.Fatal(err)
	}
	intent := domain.ChooseIntent{DecisionPointID: c.DecisionPointID, OptionID: c.Options[0].OptionID}
	got, err := domain.Evaluate(initial, intent, domain.Proposal{}, rules)
	if err != nil || got.State.Relationships[0].Value != 50 || len(got.RelationshipChanges) != 0 || !got.State.Decisions[0].Resolved {
		t.Fatal("neutral did not consume without a fake effect", err)
	}
	_, err = domain.Evaluate(initial, intent, domain.Proposal{RelationshipChanges: []domain.RelationshipProposal{{RuleID: c.Options[0].RuleID, CharacterID: c.CharacterID, Metric: domain.Trust, Delta: 1}}}, rules)
	if !errors.Is(err, domain.ErrUnjustifiedProposal) {
		t.Fatal("model supplied numeric authority", err)
	}
}
