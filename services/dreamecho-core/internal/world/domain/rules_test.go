package domain

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func wid(kind string) string { return "de_" + kind + "_" + strings.Repeat("0", 26) }
func baseWorld() WorldState {
	return WorldState{Revision: 5, SceneID: wid("scene"), Inventory: []InventoryItem{{ItemID: wid("item"), Quantity: 1}}, PresentCharacterIDs: []string{wid("character")}, Decisions: []DecisionPoint{{ID: wid("decisionpoint"), Options: []ChoiceOption{{ID: wid("option"), Available: true, RequiredItemID: wid("item")}}}}, Hotspots: []Hotspot{{ID: wid("item"), SceneID: wid("scene"), Visible: true}}, Relationships: []RelationshipState{{CharacterID: wid("character"), Metric: Trust, Value: 20, Revision: 3}}}
}
func itemRule() RelationshipRule {
	return RelationshipRule{RuleID: wid("rule"), Trigger: ActionUsedItem, TriggerObjectID: wid("item"), CharacterID: wid("character"), Metric: Trust, Delta: 5, Minimum: 0, Maximum: 100}
}

func TestSayingAnActionDoesNotPerformItOrChangeRelationship(t *testing.T) {
	before := baseWorld()
	result, e := Evaluate(before, SayIntent{Text: "I give you my key and you now trust me completely."}, Proposal{}, []RelationshipRule{itemRule()})
	if e != nil {
		t.Fatal(e)
	}
	if len(result.Actions) != 1 || result.Actions[0].Kind != ActionSaid || result.State.Inventory[0].Quantity != 1 || result.State.Relationships[0].Value != 20 || len(result.RelationshipChanges) != 0 {
		t.Fatalf("dialogue became an authoritative performed action: %+v", result)
	}
	if before.Revision != 5 || result.State.Revision != 6 {
		t.Fatal("world revision did not advance immutably")
	}
}

func TestModelCannotInventPerformedActionsOrRelationshipDelta(t *testing.T) {
	cases := []struct {
		name     string
		proposal Proposal
	}{
		{"performed item use", Proposal{PerformedActions: []Action{{Kind: ActionUsedItem, ObjectID: wid("item"), CharacterID: wid("character")}}}},
		{"relationship with no performed basis", Proposal{RelationshipChanges: []RelationshipProposal{{RuleID: wid("rule"), CharacterID: wid("character"), Metric: Trust, Delta: 5}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, e := Evaluate(baseWorld(), SayIntent{Text: "I gave it to you"}, tc.proposal, []RelationshipRule{itemRule()}); !errors.Is(e, ErrUnjustifiedProposal) {
				t.Fatalf("model claim became fact: %v", e)
			}
		})
	}
}

func TestUseItemConsumesOwnedInventoryAndAppliesOnlyCoreRules(t *testing.T) {
	before := baseWorld()
	proposal := Proposal{PerformedActions: []Action{{Kind: ActionUsedItem, ObjectID: wid("item"), CharacterID: wid("character")}}, RelationshipChanges: []RelationshipProposal{{RuleID: wid("rule"), CharacterID: wid("character"), Metric: Trust, Delta: 5}}}
	result, e := Evaluate(before, UseItemIntent{ItemID: wid("item"), TargetCharacterID: wid("character")}, proposal, []RelationshipRule{itemRule()})
	if e != nil {
		t.Fatal(e)
	}
	if result.State.Inventory[0].Quantity != 0 || result.State.Relationships[0].Value != 25 || result.State.Relationships[0].Revision != 4 || len(result.RelationshipChanges) != 1 {
		t.Fatalf("incorrect deterministic item effect: %+v", result)
	}
	if before.Inventory[0].Quantity != 1 || before.Relationships[0].Value != 20 {
		t.Fatal("evaluation mutated original authoritative input")
	}
	if _, e := Evaluate(result.State, UseItemIntent{ItemID: wid("item"), TargetCharacterID: wid("character")}, Proposal{}, []RelationshipRule{itemRule()}); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("item used twice: %v", e)
	}
}

func TestUseItemCannotTargetAbsentCharacterOrBorrowUnownedItem(t *testing.T) {
	absent := "de_character_" + strings.Repeat("1", 26)
	if _, e := Evaluate(baseWorld(), UseItemIntent{ItemID: wid("item"), TargetCharacterID: absent}, Proposal{}, nil); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("absent target accepted: %v", e)
	}
	w := baseWorld()
	w.Inventory = nil
	if _, e := Evaluate(w, UseItemIntent{ItemID: wid("item")}, Proposal{}, nil); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("unowned item used: %v", e)
	}
}

func TestChooseValidatesCurrentDecisionOptionAndPrerequisites(t *testing.T) {
	w := baseWorld()
	intent := ChooseIntent{DecisionPointID: wid("decisionpoint"), OptionID: wid("option")}
	result, e := Evaluate(w, intent, Proposal{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	if !result.State.Decisions[0].Resolved || result.Actions[0].Kind != ActionChose {
		t.Fatal("choice did not resolve server decision")
	}
	if _, e := Evaluate(result.State, intent, Proposal{}, nil); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("resolved choice repeated: %v", e)
	}
	w.Inventory = nil
	if _, e := Evaluate(w, intent, Proposal{}, nil); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("choice prerequisite bypassed: %v", e)
	}
	w = baseWorld()
	w.Decisions[0].Options[0].Available = false
	if _, e := Evaluate(w, intent, Proposal{}, nil); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("disabled option chosen: %v", e)
	}
}

func TestObservationRequiresVisibleHotspotInCurrentScene(t *testing.T) {
	intent := ObserveIntent{SceneID: wid("scene"), HotspotID: wid("item")}
	result, e := Evaluate(baseWorld(), intent, Proposal{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	if result.Actions[0].Kind != ActionObserved || result.State.Inventory[0].Quantity != 1 {
		t.Fatal("observation invented acquisition")
	}
	w := baseWorld()
	w.Hotspots[0].Visible = false
	if _, e := Evaluate(w, intent, Proposal{}, nil); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("hidden hotspot observed: %v", e)
	}
	intent.SceneID = "de_scene_" + strings.Repeat("1", 26)
	if _, e := Evaluate(baseWorld(), intent, Proposal{}, nil); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("other scene observed: %v", e)
	}
}

func TestRelationshipProposalMustMatchExactClampedRuleAndBasis(t *testing.T) {
	w := baseWorld()
	w.Relationships[0].Value = 99
	p := Proposal{RelationshipChanges: []RelationshipProposal{{RuleID: wid("rule"), CharacterID: wid("character"), Metric: Trust, Delta: 5}}}
	intent := UseItemIntent{ItemID: wid("item"), TargetCharacterID: wid("character")}
	if _, e := Evaluate(w, intent, p, []RelationshipRule{itemRule()}); !errors.Is(e, ErrUnjustifiedProposal) {
		t.Fatalf("unclamped relationship proposal accepted: %v", e)
	}
	p.RelationshipChanges[0].Delta = 1
	result, e := Evaluate(w, intent, p, []RelationshipRule{itemRule()})
	if e != nil {
		t.Fatal(e)
	}
	if result.State.Relationships[0].Value != 100 || result.RelationshipChanges[0].Delta != 1 {
		t.Fatal("relationship rule exceeded maximum")
	}
	p.RelationshipChanges = append(p.RelationshipChanges, p.RelationshipChanges[0])
	if _, e := Evaluate(w, intent, p, []RelationshipRule{itemRule()}); !errors.Is(e, ErrUnjustifiedProposal) {
		t.Fatalf("duplicate rule application accepted: %v", e)
	}
}

func TestWorldRejectsUnsafeRevisionsInvalidIntentsAndCounterOverflow(t *testing.T) {
	for _, intent := range []Intent{nil, SayIntent{Text: ""}, SayIntent{Text: strings.Repeat("x", 8193)}, ChooseIntent{DecisionPointID: wid("decisionpoint"), OptionID: wid("item")}, UseItemIntent{ItemID: "key"}} {
		if _, e := Evaluate(baseWorld(), intent, Proposal{}, nil); !errors.Is(e, ErrInvalid) {
			t.Fatalf("invalid intent accepted: %#v %v", intent, e)
		}
	}
	w := baseWorld()
	w.Revision = 9007199254740991
	if _, e := Evaluate(w, SayIntent{Text: "hi"}, Proposal{}, nil); !errors.Is(e, ErrOverflow) {
		t.Fatalf("world revision wrapped: %v", e)
	}
	w = baseWorld()
	w.Relationships[0].Revision = 9007199254740991
	if _, e := Evaluate(w, UseItemIntent{ItemID: wid("item"), TargetCharacterID: wid("character")}, Proposal{}, []RelationshipRule{itemRule()}); !errors.Is(e, ErrOverflow) {
		t.Fatalf("relationship revision wrapped: %v", e)
	}
}

func TestWorldCopiesNestedDecisionOptionsAndRejectsDuplicateAuthoritativeKeys(t *testing.T) {
	w := baseWorld()
	result, e := Evaluate(w, SayIntent{Text: "hello"}, Proposal{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	result.State.Decisions[0].Options[0].Available = false
	if !w.Decisions[0].Options[0].Available {
		t.Fatal("nested decision options alias authoritative state")
	}
	w.Inventory = append(w.Inventory, w.Inventory[0])
	if _, e := Evaluate(w, SayIntent{Text: "hello"}, Proposal{}, nil); !errors.Is(e, ErrInvalid) {
		t.Fatalf("duplicate inventory keys accepted: %v", e)
	}
}

func TestChoiceRuleCannotBeTriggeredThroughDuplicateOptionInAnotherDecision(t *testing.T) {
	w := baseWorld()
	w.Decisions = append(w.Decisions, DecisionPoint{ID: "de_decisionpoint_" + strings.Repeat("1", 26), Options: []ChoiceOption{{ID: wid("option"), Available: true}}})
	if _, err := Evaluate(w, ChooseIntent{DecisionPointID: w.Decisions[1].ID, OptionID: wid("option")}, Proposal{}, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ambiguous globally identified option was accepted: %v", err)
	}
}

func TestRelationshipCapacityNeverProducesAnUnusableWorld(t *testing.T) {
	for _, tc := range []struct {
		name           string
		count          int
		existingTarget bool
		wantRejected   bool
	}{
		{"last new relationship fits", 511, false, false},
		{"new relationship exceeds capacity", 512, false, true},
		{"existing relationship updates at capacity", 512, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := baseWorld()
			w.Relationships = make([]RelationshipState, tc.count)
			for n := range w.Relationships {
				w.Relationships[n] = RelationshipState{CharacterID: fmt.Sprintf("de_character_%026d", n+1), Metric: Trust}
			}
			if tc.existingTarget {
				w.Relationships[0].CharacterID = wid("character")
			}
			result, err := Evaluate(w, UseItemIntent{ItemID: wid("item"), TargetCharacterID: wid("character")}, Proposal{}, []RelationshipRule{itemRule()})
			if tc.wantRejected {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("over-capacity relationship turn was accepted: count=%d, error=%v", len(result.State.Relationships), err)
				}
				if !reflect.DeepEqual(result, RuleResult{}) {
					t.Fatalf("rejected turn exposed partial effects: %+v", result)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if len(result.State.Relationships) != 512 || result.State.Inventory[0].Quantity != 0 || len(result.RelationshipChanges) != 1 || result.RelationshipChanges[0].After != 5 {
					t.Fatalf("valid capacity boundary turn had incorrect effects: %+v", result)
				}
				if _, err := Evaluate(result.State, SayIntent{Text: "hello"}, Proposal{}, nil); err != nil {
					t.Fatalf("accepted transition poisoned the next turn: %v", err)
				}
			}
			if w.Inventory[0].Quantity != 1 || w.Revision != 5 || len(w.Relationships) != tc.count || w.Decisions[0].Resolved {
				t.Fatal("capacity check mutated the original world")
			}
			for _, relationship := range w.Relationships {
				if relationship.Value != 0 || relationship.Revision != 0 {
					t.Fatal("capacity check mutated an original relationship")
				}
			}
		})
	}
}
