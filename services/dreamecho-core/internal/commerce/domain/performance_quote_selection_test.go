package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPerformanceQuoteSelectionPlayerVisualModes(t *testing.T) {
	purpose := json.RawMessage(`{"kind":"world_derivative","branchId":"de_branch_11111111111111111111111111","sourceRunId":"de_run_11111111111111111111111111","source":{"kind":"delivery"},"approvedCueId":"de_cue_11111111111111111111111111","locale":"en"}`)
	for _, capability := range []string{"story_image", "story_video"} {
		for _, mode := range PerformanceModeKeys() {
			t.Run(capability+"/"+mode, func(t *testing.T) {
				kind := "image"
				if capability == "story_video" {
					kind = "video"
				}
				task := PerformanceQuoteTask{Purpose: purpose, Selection: PerformanceOfferSelection{Capability: capability, ModeKey: &mode, OfferKey: "standard_offer"}, Quantity: 1, InputHash: "sha256:" + strings.Repeat("a", 64), InputCanonicalBytes: 12, Parameters: json.RawMessage(`{"kind":"` + kind + `"}`)}
				if err := ValidatePerformanceQuoteTask(task, "PLAYER"); err != nil {
					t.Fatalf("valid player visual selection rejected: %v", err)
				}
				invalid := "invalid_mode"
				task.Selection.ModeKey = &invalid
				if ValidatePerformanceQuoteTask(task, "PLAYER") == nil {
					t.Fatal("invalid mode accepted")
				}
				task.Selection.ModeKey = nil
				if err := ValidatePerformanceQuoteTask(task, "PLAYER"); err != nil {
					t.Fatalf("legacy mode-free quote rejected: %v", err)
				}
				task.Selection.Capability = "moderation"
				if ValidatePerformanceQuoteTask(task, "PLAYER") == nil {
					t.Fatal("private capability accepted")
				}
			})
		}
	}
}

func TestPerformanceQuoteSelectionAuthorModeAndPreferenceBoundary(t *testing.T) {
	mode := "quick_chat"
	task := PerformanceQuoteTask{Purpose: json.RawMessage(`{"kind":"account_generation","editor":{"kind":"scratch","draftKey":"scratch_one","revision":0},"locale":"en"}`), Selection: PerformanceOfferSelection{Capability: "ugc_image", ModeKey: &mode, OfferKey: "standard_offer"}, Quantity: 1, InputHash: "sha256:" + strings.Repeat("a", 64), InputCanonicalBytes: 12, Parameters: json.RawMessage(`{"kind":"image"}`)}
	if ValidatePerformanceQuoteTask(task, "AUTHOR") == nil {
		t.Fatal("author mode accepted")
	}
	for _, capability := range []string{"story_image", "story_video"} {
		preference := PerformancePreferenceDefinition{SchemaVersion: "1", OfferSelections: []PerformanceOfferSelection{{Capability: capability, OfferKey: "standard_offer"}}}
		if err := ValidatePerformancePreferenceShape(preference); err != nil {
			t.Fatalf("mode-free preference rejected: %v", err)
		}
		preference.OfferSelections[0].ModeKey = &mode
		if ValidatePerformancePreferenceShape(preference) == nil {
			t.Fatal("visual preference with mode accepted")
		}
	}
}

func TestCompilePerformanceQuotaPlanPlayerVisualModes(t *testing.T) {
	for _, capability := range []string{"story_image", "story_video"} {
		for _, mode := range PerformanceModeKeys() {
			t.Run(capability+"/"+mode, func(t *testing.T) {
				selection := PerformanceOfferSelection{Capability: capability, ModeKey: &mode, OfferKey: "standard_offer"}
				limit := uint64(3)
				rule := PerformanceQuotaSnapshot{Key: "visual_limit", Capability: capability, Scope: "account_capability", DailyHardLimit: &limit}
				plan, err := CompilePerformanceQuotaPlan(selection, []string{"visual_limit"}, []PerformanceQuotaSnapshot{rule}, []PerformanceEntitlementPeriod{}, quoteAt(), PerformanceOriginPolicy{})
				if err != nil {
					t.Fatalf("valid visual quota selection rejected: %v", err)
				}
				if len(plan.Rules) != 1 || plan.Rules[0].DailyHardLimit == nil || *plan.Rules[0].DailyHardLimit != limit || len(plan.Windows) == 0 {
					t.Fatal("quota limit or window lost")
				}
				invalid := "invalid_mode"
				selection.ModeKey = &invalid
				if _, err = CompilePerformanceQuotaPlan(selection, []string{"visual_limit"}, []PerformanceQuotaSnapshot{rule}, []PerformanceEntitlementPeriod{}, quoteAt(), PerformanceOriginPolicy{}); err == nil {
					t.Fatal("invalid visual mode accepted")
				}
			})
		}
	}
}
