package domain

func customerSlots() []CustomerPreferredOffer {
	out := make([]CustomerPreferredOffer, 0, 13)
	for _, m := range []ExperienceModeKey{ExperienceQuickChat, ExperienceDeepStory, ExperienceSoulMate} {
		for _, c := range []PerformanceCapabilityKey{PerformanceChatText, PerformanceChatTTS} {
			v := m
			out = append(out, CustomerPreferredOffer{Capability: c, ModeKey: &v})
		}
	}
	for _, c := range []PerformanceCapabilityKey{PerformanceStoryImage, PerformanceStoryVideo, PerformanceUGCText, PerformanceUGCTags, PerformanceUGCImage, PerformanceUGCVideo, PerformanceVoiceClone} {
		out = append(out, CustomerPreferredOffer{Capability: c})
	}
	return out
}
func customerSlotEqual(a, b CustomerPreferredOffer) bool {
	return a.Capability == b.Capability && ((a.ModeKey == nil && b.ModeKey == nil) || (a.ModeKey != nil && b.ModeKey != nil && *a.ModeKey == *b.ModeKey))
}
func customerReason(s string) *string { return &s }
func customerHasMode(list []ExperienceModeKey, m ExperienceModeKey) bool {
	for _, v := range list {
		if v == m {
			return true
		}
	}
	return false
}
func customerHasKey(list []string, k string) bool {
	for _, v := range list {
		if v == k {
			return true
		}
	}
	return false
}
func validateCustomerPreferences(p CustomerPreferenceDefinition) error {
	if p.SchemaVersion != "1" || p.OfferSelections == nil || len(p.OfferSelections) > 13 {
		return ErrCustomerPerformanceInvalid
	}
	if p.SelectedModeKey != nil && !customerHasMode([]ExperienceModeKey{ExperienceQuickChat, ExperienceDeepStory, ExperienceSoulMate}, *p.SelectedModeKey) {
		return ErrCustomerPerformanceInvalid
	}
	prior := -1
	for _, v := range p.OfferSelections {
		if !performanceKeyPattern.MatchString(v.OfferKey) {
			return ErrCustomerPerformanceInvalid
		}
		index := -1
		for i, s := range customerSlots() {
			if customerSlotEqual(v, s) {
				index = i
				break
			}
		}
		if index <= prior {
			return ErrCustomerPerformanceInvalid
		}
		prior = index
	}
	return nil
}

func ResolveCustomerPerformance(in CustomerResolutionInput) (CustomerResolution, error) {
	out := CustomerResolution{Modes: []CustomerModeEligibility{}, OfferResolutions: []CustomerOfferResolution{}, ActiveModeKeys: []ExperienceModeKey{}}
	if err := validateCustomerPreferences(in.Preferences); err != nil {
		return out, err
	}
	if in.Catalog.Kind != "configured" && in.Catalog.Kind != "not_configured" {
		return out, ErrCustomerPerformanceInvalid
	}
	modes := map[ExperienceModeKey]CustomerPerformanceMode{}
	offers := map[string]CustomerPerformanceOffer{}
	for _, m := range in.Catalog.Modes {
		if _, ok := modes[m.Key]; ok {
			return out, ErrCustomerPerformanceInvalid
		}
		modes[m.Key] = m
	}
	for _, o := range in.Catalog.Offers {
		if _, ok := offers[o.Key]; ok {
			return out, ErrCustomerPerformanceInvalid
		}
		offers[o.Key] = o
	}
	reasons := map[ExperienceModeKey]*string{}
	for _, m := range []ExperienceModeKey{ExperienceQuickChat, ExperienceDeepStory, ExperienceSoulMate} {
		var reason *string
		switch {
		case in.Catalog.Kind == "not_configured":
			reason = customerReason("catalog_not_configured")
		case !modes[m].Enabled:
			reason = customerReason("mode_disabled")
		case customerHasMode(in.GrantedModeKeys, m):
			out.ActiveModeKeys = append(out.ActiveModeKeys, m)
		case customerHasMode(in.OriginUnavailableModeKeys, m):
			reason = customerReason("origin_unavailable")
		default:
			reason = customerReason("not_entitled")
		}
		reasons[m] = reason
		out.Modes = append(out.Modes, CustomerModeEligibility{Key: m, Eligible: reason == nil, Reason: clonePerformancePointer(reason)})
	}
	eligibility := func(slot CustomerPreferredOffer, key string) *string {
		if in.Catalog.Kind == "not_configured" {
			return customerReason("catalog_not_configured")
		}
		if slot.ModeKey != nil && reasons[*slot.ModeKey] != nil {
			return clonePerformancePointer(reasons[*slot.ModeKey])
		}
		o, ok := offers[key]
		if !ok {
			return customerReason("offer_unavailable")
		}
		if o.Capability != slot.Capability {
			return customerReason("offer_unavailable")
		}
		if slot.ModeKey != nil {
			m := modes[*slot.ModeKey]
			list := m.TextOfferKeys
			if slot.Capability == PerformanceChatTTS {
				list = m.TtsOfferKeys
			}
			if !customerHasKey(list, key) {
				return customerReason("offer_not_in_mode")
			}
		}
		if len(o.RequiredModeKeys) > 0 {
			for _, m := range o.RequiredModeKeys {
				if customerHasMode(out.ActiveModeKeys, m) {
					return nil
				}
			}
			for _, m := range o.RequiredModeKeys {
				if customerHasMode(in.OriginUnavailableModeKeys, m) {
					return customerReason("origin_unavailable")
				}
			}
			return customerReason("not_entitled")
		}
		return nil
	}
	for _, slot := range customerSlots() {
		r := CustomerOfferResolution{Capability: slot.Capability, ModeKey: clonePerformancePointer(slot.ModeKey), Source: "none", SelectionState: "not_selected", Reason: customerReason("not_selected")}
		var explicit *string
		for _, p := range in.Preferences.OfferSelections {
			if customerSlotEqual(p, slot) {
				k := p.OfferKey
				explicit = &k
				break
			}
		}
		if explicit != nil {
			r.PreferredOfferKey = explicit
			r.Source = "explicit"
			r.Reason = eligibility(slot, *explicit)
			r.SelectionState = "unavailable"
			if r.Reason == nil {
				r.EffectiveOfferKey = clonePerformancePointer(explicit)
				r.SelectionState = "eligible"
			}
		} else if slot.ModeKey != nil {
			m := modes[*slot.ModeKey]
			def := m.DefaultTextOfferKey
			if slot.Capability == PerformanceChatTTS {
				def = m.DefaultTtsOfferKey
			}
			if def != nil {
				r.Source = "policy_default"
				r.Reason = eligibility(slot, *def)
				r.SelectionState = "unavailable"
				if r.Reason == nil {
					r.EffectiveOfferKey = clonePerformancePointer(def)
					r.SelectionState = "eligible"
				}
			} else {
				if reasons[*slot.ModeKey] != nil {
					r.Reason = clonePerformancePointer(reasons[*slot.ModeKey])
				} else {
					r.Reason = customerReason("no_configured_default")
				}
			}
		}
		out.OfferResolutions = append(out.OfferResolutions, r)
	}
	return out, nil
}
func ValidateNewPerformancePreference(in CustomerResolutionInput) error {
	r, err := ResolveCustomerPerformance(in)
	if err != nil {
		return err
	}
	if in.Preferences.SelectedModeKey != nil && !customerHasMode(r.ActiveModeKeys, *in.Preferences.SelectedModeKey) {
		return ErrCustomerPerformanceSelectionUnavailable
	}
	for _, s := range r.OfferResolutions {
		if s.Source == "explicit" && s.SelectionState != "eligible" {
			return ErrCustomerPerformanceSelectionUnavailable
		}
	}
	return nil
}
