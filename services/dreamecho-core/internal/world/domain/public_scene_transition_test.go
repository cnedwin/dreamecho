package domain_test

import (
	"dreamecho.local/core/internal/world/domain"
	"errors"
	"reflect"
	"testing"
)

func publicScenesFixture() (domain.WorldState, []domain.RelationshipRule, domain.PublicSceneTransitions) {
	before, c := publicChoiceFixture()
	w, r, _ := domain.PreparePublicChoiceRules(before, c)
	s := domain.PublicSceneTransitions{DecisionPointID: c.DecisionPointID, EntrySceneID: w.SceneID, NextSceneID: publicID("scene", 1), Options: []domain.PublicSceneOptionTarget{{OptionID: c.Options[0].OptionID, TargetSceneID: publicID("scene", 1)}, {OptionID: c.Options[1].OptionID, TargetSceneID: publicID("scene", 1)}}}
	return w, r, s
}
func TestPublicSceneTransitionCommitsOneDeterministicChangeAndNextSayUsesNewScene(t *testing.T) {
	before, r, c := publicScenesFixture()
	copyBefore, _, _ := publicScenesFixture()
	w, e := domain.PreparePublicSceneTransitions(before, c)
	if e != nil || !reflect.DeepEqual(before, copyBefore) {
		t.Fatal("invalid setup or mutation", e)
	}
	intent := domain.ChooseIntent{DecisionPointID: c.DecisionPointID, OptionID: c.Options[0].OptionID}
	got, e := domain.Evaluate(w, intent, domain.Proposal{}, r)
	if e != nil || got.State.SceneID != c.NextSceneID || got.State.PresentationSceneID != c.EntrySceneID || got.SceneTransition == nil || got.SceneTransition.FromSceneID != c.EntrySceneID || got.SceneTransition.ToSceneID != c.NextSceneID || got.State.Relationships[0].Value != 55 {
		t.Fatal("choice did not produce one exact atomic public transition", got, e)
	}
	if w.SceneID != c.EntrySceneID || w.Decisions[0].Resolved {
		t.Fatal("input snapshot mutated")
	}
	if _, e = domain.Evaluate(got.State, intent, domain.Proposal{}, r); !errors.Is(e, domain.ErrUnavailable) {
		t.Fatal("choice replay changed scene twice", e)
	}
	say, e := domain.Evaluate(got.State, domain.SayIntent{Text: "Continue here"}, domain.Proposal{}, r)
	if e != nil || say.State.SceneID != c.NextSceneID || say.State.PresentationSceneID != c.NextSceneID || say.SceneTransition != nil || say.State.Relationships[0].Value != 55 {
		t.Fatal("following interaction did not use actual current scene", say, e)
	}
}
func TestPublicSceneTransitionRejectsUnboundCandidatesWhole(t *testing.T) {
	for name, mutate := range map[string]func(*domain.WorldState, *domain.PublicSceneTransitions){
		"self": func(w *domain.WorldState, c *domain.PublicSceneTransitions) { c.NextSceneID = c.EntrySceneID },
		"foreign": func(w *domain.WorldState, c *domain.PublicSceneTransitions) {
			c.Options[0].TargetSceneID = publicID("scene", 2)
		},
		"reordered": func(w *domain.WorldState, c *domain.PublicSceneTransitions) {
			c.Options[0], c.Options[1] = c.Options[1], c.Options[0]
		},
		"incomplete":  func(w *domain.WorldState, c *domain.PublicSceneTransitions) { c.Options = c.Options[:1] },
		"wrong_entry": func(w *domain.WorldState, c *domain.PublicSceneTransitions) { c.EntrySceneID = publicID("scene", 2) },
		"third_actor": func(w *domain.WorldState, c *domain.PublicSceneTransitions) {
			w.PresentCharacterIDs = append(w.PresentCharacterIDs, publicID("character", 2))
		},
		"nonfresh": func(w *domain.WorldState, c *domain.PublicSceneTransitions) { w.Revision = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			w, _, c := publicScenesFixture()
			mutate(&w, &c)
			got, e := domain.PreparePublicSceneTransitions(w, c)
			if e == nil || !reflect.DeepEqual(got, domain.WorldState{}) {
				t.Fatal("invalid scene candidate partially installed", got, e)
			}
		})
	}
}
