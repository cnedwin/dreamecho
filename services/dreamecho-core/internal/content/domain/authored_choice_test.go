package domain_test

import (
	"strings"
	"testing"

	"dreamecho.local/core/internal/content/domain"
)

func choiceTemplate() domain.AuthoredChoiceTemplate {
	return domain.AuthoredChoiceTemplate{SchemaVersion: "1", DecisionPointID: "de_decisionpoint_" + strings.Repeat("0", 26), Options: []domain.AuthoredChoiceOption{
		{OptionID: "de_option_" + strings.Repeat("0", 26), Label: "  e\u0301\n🌌  "},
		{OptionID: "de_option_" + strings.Repeat("1", 26), Label: "é"},
	}}
}

func TestAuthoredChoiceTemplateValidatesClosedSemanticBounds(t *testing.T) {
	c := choiceTemplate()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*domain.AuthoredChoiceTemplate){
		"version":      func(c *domain.AuthoredChoiceTemplate) { c.SchemaVersion = "2" },
		"decision_id":  func(c *domain.AuthoredChoiceTemplate) { c.DecisionPointID = c.Options[0].OptionID },
		"option_id":    func(c *domain.AuthoredChoiceTemplate) { c.Options[0].OptionID = c.DecisionPointID },
		"duplicate":    func(c *domain.AuthoredChoiceTemplate) { c.Options[1].OptionID = c.Options[0].OptionID },
		"blank":        func(c *domain.AuthoredChoiceTemplate) { c.Options[0].Label = "\t\n \u0085\u2003\u2028" },
		"invalid_utf8": func(c *domain.AuthoredChoiceTemplate) { c.Options[0].Label = string([]byte{0xff}) },
		"513_scalars":  func(c *domain.AuthoredChoiceTemplate) { c.Options[0].Label = strings.Repeat("🌌", 513) },
		"one":          func(c *domain.AuthoredChoiceTemplate) { c.Options = c.Options[:1] },
		"five": func(c *domain.AuthoredChoiceTemplate) {
			c.Options = append(c.Options, c.Options[0], c.Options[0], c.Options[0])
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := choiceTemplate()
			mutate(&c)
			if c.Validate() == nil {
				t.Fatal("invalid template admitted")
			}
		})
	}
	c = choiceTemplate()
	c.Options[0].Label = strings.Repeat("🌌", 512)
	if c.Validate() != nil {
		t.Fatal("512 Unicode scalars rejected")
	}
	if c.Options[1].Label != "é" {
		t.Fatal("validation rewrote author value")
	}
}

func TestAuthoredChoiceTemplatesRejectPackageWideSlotReuse(t *testing.T) {
	first := choiceTemplate()
	second := choiceTemplate()
	second.DecisionPointID = "de_decisionpoint_" + strings.Repeat("1", 26)
	if domain.ValidateAuthoredChoiceTemplates([]domain.AuthoredChoiceTemplate{first, second}) == nil {
		t.Fatal("cross-template option IDs reused")
	}
	second.Options[0].OptionID = "de_option_" + strings.Repeat("2", 26)
	second.Options[1].OptionID = "de_option_" + strings.Repeat("3", 26)
	if domain.ValidateAuthoredChoiceTemplates([]domain.AuthoredChoiceTemplate{first, second}) != nil {
		t.Fatal("independent authored slots rejected")
	}
	second.DecisionPointID = first.DecisionPointID
	if domain.ValidateAuthoredChoiceTemplates([]domain.AuthoredChoiceTemplate{first, second}) == nil {
		t.Fatal("cross-template decision IDs reused")
	}
	if domain.ValidateAuthoredChoiceTemplates(nil) != nil {
		t.Fatal("old no-choice package rejected")
	}
}
