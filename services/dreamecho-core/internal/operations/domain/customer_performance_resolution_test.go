package domain

import "testing"

func customerCatalogFixture(t *testing.T) CustomerPerformanceCatalogDefinition {
	t.Helper()
	p, err := NewPerformancePolicy(performanceFixture())
	if err != nil {
		t.Fatal(err)
	}
	c, err := ProjectCustomerPerformanceCatalog(p)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCustomerPerformanceResolutionProducesThirteenSlotsWithoutImplicitQuickChat(t *testing.T) {
	input := CustomerResolutionInput{Catalog: UnconfiguredCustomerPerformanceCatalog(), Preferences: CustomerPreferenceDefinition{SchemaVersion: "1", OfferSelections: []CustomerPreferredOffer{}}, GrantedModeKeys: []ExperienceModeKey{}, OriginUnavailableModeKeys: []ExperienceModeKey{}}
	result, err := ResolveCustomerPerformance(input)
	if err != nil || len(result.Modes) != 3 || len(result.OfferResolutions) != 13 || len(result.ActiveModeKeys) != 0 {
		t.Fatalf("resolution: %+v %v", result, err)
	}
	for _, slot := range result.OfferResolutions[6:] {
		if slot.Source != "none" || slot.SelectionState != "not_selected" || slot.Reason == nil || *slot.Reason != "not_selected" {
			t.Fatalf("absent nonchat slot %+v", slot)
		}
	}
}

func TestCustomerPerformanceExplicitStaleOfferNeverFallsThroughToDefault(t *testing.T) {
	c := customerCatalogFixture(t)
	m := ExperienceDeepStory
	in := CustomerResolutionInput{Catalog: c, Preferences: CustomerPreferenceDefinition{SchemaVersion: "1", SelectedModeKey: &m, OfferSelections: []CustomerPreferredOffer{{Capability: PerformanceChatText, ModeKey: &m, OfferKey: "removed_offer"}}}, GrantedModeKeys: []ExperienceModeKey{m}}
	r, e := ResolveCustomerPerformance(in)
	if e != nil {
		t.Fatal(e)
	}
	slot := r.OfferResolutions[2]
	if slot.Source != "explicit" || slot.EffectiveOfferKey != nil || slot.PreferredOfferKey == nil || *slot.PreferredOfferKey != "removed_offer" || slot.SelectionState != "unavailable" {
		t.Fatalf("stale fallback %+v", slot)
	}
	if ValidateNewPerformancePreference(in) != ErrCustomerPerformanceSelectionUnavailable {
		t.Fatal("stale full replacement accepted")
	}
	in.Preferences = CustomerPreferenceDefinition{SchemaVersion: "1", OfferSelections: []CustomerPreferredOffer{}}
	if ValidateNewPerformancePreference(in) != nil {
		t.Fatal("explicit clear rejected")
	}
}

func TestCustomerPerformanceThreeModeDefaultsAndOriginGatesRemainIndependent(t *testing.T) {
	c := customerCatalogFixture(t)
	in := CustomerResolutionInput{Catalog: c, Preferences: CustomerPreferenceDefinition{SchemaVersion: "1", OfferSelections: []CustomerPreferredOffer{}}, GrantedModeKeys: []ExperienceModeKey{ExperienceQuickChat, ExperienceDeepStory, ExperienceSoulMate}}
	r, e := ResolveCustomerPerformance(in)
	if e != nil {
		t.Fatal(e)
	}
	keys := map[string]bool{}
	for i := 0; i < 6; i++ {
		slot := r.OfferResolutions[i]
		if slot.Source != "policy_default" || slot.SelectionState != "eligible" || slot.EffectiveOfferKey == nil {
			t.Fatalf("slot %d %+v", i, slot)
		}
		keys[*slot.EffectiveOfferKey] = true
	}
	if len(keys) != 6 {
		t.Fatal("mode defaults collapsed")
	}
	in.GrantedModeKeys = []ExperienceModeKey{ExperienceQuickChat}
	in.OriginUnavailableModeKeys = []ExperienceModeKey{ExperienceSoulMate}
	r, e = ResolveCustomerPerformance(in)
	if e != nil || r.Modes[2].Reason == nil || *r.Modes[2].Reason != "origin_unavailable" || r.OfferResolutions[4].EffectiveOfferKey != nil {
		t.Fatal("origin gate bypass")
	}
	for i := 6; i < 13; i++ {
		if r.OfferResolutions[i].Source != "none" || r.OfferResolutions[i].SelectionState != "not_selected" || r.OfferResolutions[i].EffectiveOfferKey != nil {
			t.Fatal("implicit nonchat default")
		}
	}
}

func TestCustomerPerformancePreferenceShapeRejectsReorderAndDuplicateSlots(t *testing.T) {
	c := customerCatalogFixture(t)
	m := ExperienceQuickChat
	in := CustomerResolutionInput{Catalog: c, Preferences: CustomerPreferenceDefinition{SchemaVersion: "1", OfferSelections: []CustomerPreferredOffer{{Capability: PerformanceChatText, ModeKey: &m, OfferKey: "stale"}, {Capability: PerformanceChatText, ModeKey: &m, OfferKey: "stale2"}}}}
	if _, e := ResolveCustomerPerformance(in); e == nil {
		t.Fatal("duplicate slots accepted")
	}
	in.Preferences.OfferSelections = []CustomerPreferredOffer{{Capability: PerformanceUGCText, OfferKey: "stale"}, {Capability: PerformanceStoryImage, OfferKey: "stale"}}
	if _, e := ResolveCustomerPerformance(in); e == nil {
		t.Fatal("reordered slots accepted")
	}
}
