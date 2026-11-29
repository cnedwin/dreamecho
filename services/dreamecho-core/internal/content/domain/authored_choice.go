package domain

import (
	"strings"
	"unicode/utf8"
)

// Authored choices are immutable public source slots, not runtime availability,
// intents or permission. The saved package locale applies to every label.
type AuthoredChoiceOption struct {
	OptionID string `json:"optionId"`
	Label    string `json:"label"`
}

type AuthoredChoiceTemplate struct {
	SchemaVersion   string                 `json:"schemaVersion"`
	DecisionPointID string                 `json:"decisionPointId"`
	Options         []AuthoredChoiceOption `json:"options"`
}

func (c AuthoredChoiceTemplate) Validate() error {
	if c.SchemaVersion != "1" || !TypedID(c.DecisionPointID, "decisionpoint") || len(c.Options) < 2 || len(c.Options) > 4 {
		return ErrInvalid
	}
	ids := make(map[string]bool, len(c.Options))
	for _, option := range c.Options {
		if !TypedID(option.OptionID, "option") || ids[option.OptionID] || !utf8.ValidString(option.Label) || utf8.RuneCountInString(option.Label) > 512 || strings.TrimSpace(option.Label) == "" {
			return ErrInvalid
		}
		ids[option.OptionID] = true
	}
	return nil
}

// ValidateAuthoredChoiceTemplates enforces package-wide slot uniqueness without
// changing labels, option order, omission or empty fields. Save topology and the
// smaller private compiler topology are checked by their respective callers.
func ValidateAuthoredChoiceTemplates(templates []AuthoredChoiceTemplate) error {
	decisions, options := make(map[string]bool, len(templates)), make(map[string]bool)
	for _, template := range templates {
		if template.Validate() != nil || decisions[template.DecisionPointID] {
			return ErrInvalid
		}
		decisions[template.DecisionPointID] = true
		for _, option := range template.Options {
			if options[option.OptionID] {
				return ErrInvalid
			}
			options[option.OptionID] = true
		}
	}
	return nil
}
