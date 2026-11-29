package domain

import (
	"encoding/json"
	"errors"
)

var ErrCustomerPerformanceInvalid = errors.New("invalid customer performance input")
var ErrCustomerPerformanceSelectionUnavailable = errors.New("customer performance selection unavailable")

type CustomerPerformanceStageAvailability struct {
	Execution        string `json:"execution"`
	Payments         string `json:"payments"`
	QuotaEnforcement string `json:"quotaEnforcement"`
}
type CustomerPerformanceOffer struct {
	Key               string                   `json:"key"`
	Capability        PerformanceCapabilityKey `json:"capability"`
	Label             PerformanceLabelV1       `json:"label"`
	FixedDiamondUnits string                   `json:"fixedDiamondUnits"`
	RequiredModeKeys  []ExperienceModeKey      `json:"requiredModeKeys"`
}
type CustomerPerformanceMode struct {
	Key                 ExperienceModeKey  `json:"key"`
	Label               PerformanceLabelV1 `json:"label"`
	Enabled             bool               `json:"enabled"`
	DefaultTextOfferKey *string            `json:"defaultTextOfferKey"`
	DefaultTtsOfferKey  *string            `json:"defaultTtsOfferKey"`
	TextOfferKeys       []string           `json:"textOfferKeys"`
	TtsOfferKeys        []string           `json:"ttsOfferKeys"`
}
type CustomerPerformanceSubscription struct {
	Key             string                   `json:"key"`
	Label           PerformanceLabelV1       `json:"label"`
	GrantedModeKeys []ExperienceModeKey      `json:"grantedModeKeys"`
	Price           SubscriptionOfferPriceV1 `json:"price"`
}

// The discriminator determines the exact closed wire shape. Domain emits no
// canonical bytes/hash/tag; key ordering and proof admission belong to facade.
type CustomerPerformanceCatalogDefinition struct {
	Kind          string
	SchemaVersion string
	Modes         []CustomerPerformanceMode
	Offers        []CustomerPerformanceOffer
	Subscriptions []CustomerPerformanceSubscription
	Availability  CustomerPerformanceStageAvailability
}

func (d CustomerPerformanceCatalogDefinition) MarshalJSON() ([]byte, error) {
	if d.Kind == "not_configured" {
		return json.Marshal(struct {
			Kind          string                               `json:"kind"`
			SchemaVersion string                               `json:"schemaVersion"`
			Availability  CustomerPerformanceStageAvailability `json:"availability"`
		}{d.Kind, d.SchemaVersion, d.Availability})
	}
	if d.Kind != "configured" {
		return nil, ErrCustomerPerformanceInvalid
	}
	return json.Marshal(struct {
		Kind          string                               `json:"kind"`
		SchemaVersion string                               `json:"schemaVersion"`
		Modes         []CustomerPerformanceMode            `json:"modes"`
		Offers        []CustomerPerformanceOffer           `json:"offers"`
		Subscriptions []CustomerPerformanceSubscription    `json:"subscriptions"`
		Availability  CustomerPerformanceStageAvailability `json:"availability"`
	}{d.Kind, d.SchemaVersion, d.Modes, d.Offers, d.Subscriptions, d.Availability})
}

type CustomerPreferredOffer struct {
	Capability PerformanceCapabilityKey `json:"capability"`
	ModeKey    *ExperienceModeKey       `json:"modeKey"`
	OfferKey   string                   `json:"offerKey"`
}
type CustomerPreferenceDefinition struct {
	SchemaVersion   string                   `json:"schemaVersion"`
	SelectedModeKey *ExperienceModeKey       `json:"selectedModeKey"`
	OfferSelections []CustomerPreferredOffer `json:"offerSelections"`
}
type CustomerModeEligibility struct {
	Key      ExperienceModeKey `json:"key"`
	Eligible bool              `json:"eligible"`
	Reason   *string           `json:"reason"`
}
type CustomerOfferResolution struct {
	Capability        PerformanceCapabilityKey `json:"capability"`
	ModeKey           *ExperienceModeKey       `json:"modeKey"`
	PreferredOfferKey *string                  `json:"preferredOfferKey"`
	EffectiveOfferKey *string                  `json:"effectiveOfferKey"`
	Source            string                   `json:"source"`
	SelectionState    string                   `json:"selectionState"`
	Reason            *string                  `json:"reason"`
}
type CustomerResolutionInput struct {
	Catalog                   CustomerPerformanceCatalogDefinition
	Preferences               CustomerPreferenceDefinition
	GrantedModeKeys           []ExperienceModeKey
	OriginUnavailableModeKeys []ExperienceModeKey
}
type CustomerResolution struct {
	Modes            []CustomerModeEligibility `json:"modes"`
	OfferResolutions []CustomerOfferResolution `json:"offerResolutions"`
	ActiveModeKeys   []ExperienceModeKey       `json:"activeModeKeys"`
}

func ProjectCustomerPerformanceCatalog(policy *PerformancePolicy) (CustomerPerformanceCatalogDefinition, error) {
	out := CustomerPerformanceCatalogDefinition{Kind: "not_configured", SchemaVersion: "1", Availability: CustomerPerformanceStageAvailability{"not_configured", "not_configured", "not_configured"}}
	if policy == nil {
		return out, nil
	}
	d := policy.Definition()
	if err := ValidatePerformancePolicyDefinitionV1(d); err != nil {
		return out, err
	}
	out.Kind = "configured"
	out.Modes = []CustomerPerformanceMode{}
	out.Offers = []CustomerPerformanceOffer{}
	out.Subscriptions = []CustomerPerformanceSubscription{}
	offers := map[string]CustomerPerformanceOffer{}
	for _, o := range d.Offers {
		if !o.Enabled || !o.UserSelectable || !customerPerformanceCapability(o.Capability) {
			continue
		}
		v := CustomerPerformanceOffer{Key: o.Key, Capability: o.Capability, Label: o.Label, FixedDiamondUnits: o.FixedDiamondUnits, RequiredModeKeys: append([]ExperienceModeKey{}, o.RequiredModeKeys...)}
		out.Offers = append(out.Offers, v)
		offers[o.Key] = v
	}
	for _, key := range []ExperienceModeKey{ExperienceQuickChat, ExperienceDeepStory, ExperienceSoulMate} {
		for _, m := range d.Modes {
			if m.Key != key {
				continue
			}
			v := CustomerPerformanceMode{Key: m.Key, Label: m.Label, Enabled: m.Enabled, TextOfferKeys: []string{}, TtsOfferKeys: []string{}}
			for _, k := range m.TextOfferKeys {
				if o, ok := offers[k]; ok && o.Capability == PerformanceChatText {
					v.TextOfferKeys = append(v.TextOfferKeys, k)
				}
			}
			for _, k := range m.TtsOfferKeys {
				if o, ok := offers[k]; ok && o.Capability == PerformanceChatTTS {
					v.TtsOfferKeys = append(v.TtsOfferKeys, k)
				}
			}
			if m.Enabled {
				if publicDefault(m.DefaultTextOfferKey, v.TextOfferKeys, offers, m.Key) {
					v.DefaultTextOfferKey = clonePerformancePointer(m.DefaultTextOfferKey)
				}
				if publicDefault(m.DefaultTtsOfferKey, v.TtsOfferKeys, offers, m.Key) {
					v.DefaultTtsOfferKey = clonePerformancePointer(m.DefaultTtsOfferKey)
				}
			}
			out.Modes = append(out.Modes, v)
		}
	}
	for _, s := range d.Subscriptions {
		if s.Enabled {
			out.Subscriptions = append(out.Subscriptions, CustomerPerformanceSubscription{Key: s.Key, Label: s.Label, GrantedModeKeys: append([]ExperienceModeKey{}, s.GrantedModeKeys...), Price: s.Price})
		}
	}
	return out, nil
}
func UnconfiguredCustomerPerformanceCatalog() CustomerPerformanceCatalogDefinition {
	return CustomerPerformanceCatalogDefinition{Kind: "not_configured", SchemaVersion: "1", Availability: CustomerPerformanceStageAvailability{"not_configured", "not_configured", "not_configured"}}
}
func customerPerformanceCapability(c PerformanceCapabilityKey) bool {
	switch c {
	case PerformanceChatText, PerformanceChatTTS, PerformanceStoryImage, PerformanceStoryVideo, PerformanceUGCText, PerformanceUGCTags, PerformanceUGCImage, PerformanceUGCVideo, PerformanceVoiceClone:
		return true
	}
	return false
}
func publicDefault(p *string, list []string, offers map[string]CustomerPerformanceOffer, mode ExperienceModeKey) bool {
	if p == nil {
		return false
	}
	found := false
	for _, k := range list {
		if k == *p {
			found = true
		}
	}
	if !found {
		return false
	}
	o := offers[*p]
	if len(o.RequiredModeKeys) == 0 {
		return true
	}
	for _, m := range o.RequiredModeKeys {
		if m == mode {
			return true
		}
	}
	return false
}
