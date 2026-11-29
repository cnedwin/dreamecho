package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

// The independent locked JCS implementation is test-only. Production domain
// code needs the exact byte length, not sorted/canonical request bytes or hashes.
func performancePolicyOracleBytes(t *testing.T, d PerformancePolicyDefinitionV1) []byte {
	t.Helper()
	raw, e := json.Marshal(d)
	if e != nil {
		t.Fatal(e)
	}
	canonical, e := jsoncanonicalizer.Transform(raw)
	if e != nil {
		t.Fatal(e)
	}
	return canonical
}

func TestPerformancePolicyCanonicalByteLengthMatchesJCSOracle(t *testing.T) {
	cases := []struct{ name, text string }{
		{"ascii", "ordinary model"},
		{"html", "<model>&image>"},
		{"real_separators", "x\u2028y\u2029z"},
		{"literal_backslash_u", `\u2028\u2029`},
		{"multiple_backslashes", `\\u2028\\\\u2029`},
		{"backslash_then_real_separator", "\\\u2028\\\\\u2029"},
		{"quotes_and_backslashes", "\"\\\u2028\\\"\\u2029"},
		{"mixed_literal_unicode", "<>&é e\u0301雪🙂\u2028\\u2028\u2029\\\\u2029"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := performanceFixture()
			d.Models[0].ProviderModelKey = tc.text
			d.Models[0].Label.EN = "Label " + tc.text
			before := clonePerformancePolicy(d)
			got, e := performancePolicyCanonicalByteLength(d)
			if e != nil {
				t.Fatal(e)
			}
			want := len(performancePolicyOracleBytes(t, d))
			if got != want {
				t.Fatalf("canonical UTF8 byte length differs: got%d want%d for %q", got, want, tc.text)
			}
			if !reflect.DeepEqual(d, before) {
				t.Fatal("byte counting changed the policy")
			}
			if e := ValidatePerformancePolicyDefinitionV1(d); e != nil {
				t.Fatalf("valid literal policy was rejected: %v", e)
			}
		})
	}
}

func performancePolicyAtCanonicalSize(t *testing.T, target int, special string) PerformancePolicyDefinitionV1 {
	t.Helper()
	d := performanceFixture()
	d.Models[0].ProviderModelKey = special
	for len(d.Models) < 128 {
		m := d.Models[0]
		m.Key = fmt.Sprintf("boundary_model_%03d", len(d.Models))
		m.ProviderModelKey = strings.Repeat("雪", 256)
		m.Label = PerformanceLabelV1{EN: strings.Repeat("a", 120), ZH: strings.Repeat("雪", 120)}
		d.Models = append(d.Models, m)
	}
	for len(d.Offers) < 128 {
		o := d.Offers[0]
		o.Key = fmt.Sprintf("boundary_offer_%03d", len(d.Offers))
		o.Label = PerformanceLabelV1{EN: strings.Repeat("a", 120), ZH: strings.Repeat("雪", 120)}
		d.Offers = append(d.Offers, o)
	}
	remaining := len(performancePolicyOracleBytes(t, d)) - target
	if remaining < 0 {
		t.Fatal("sizing fixture lacks bounded padding capacity")
	}
	for i := 6; i < len(d.Models) && remaining > 0; i++ {
		size := len(d.Models[i].ProviderModelKey)
		reduce := min(remaining, size-1)
		size -= reduce
		// Any desired UTF8 size1..768 can be represented in at most256
		// admitted scalar values, retaining a nonempty model identifier.
		tail := ""
		if size%3 == 1 {
			tail = "a"
		} else if size%3 == 2 {
			tail = "é"
		}
		d.Models[i].ProviderModelKey = strings.Repeat("雪", size/3) + tail
		remaining -= reduce
	}
	if remaining != 0 || len(performancePolicyOracleBytes(t, d)) != target {
		t.Fatal("failed to construct exact independently measured canonical boundary")
	}
	return d
}

func TestPerformancePolicyCanonicalBodyBudgetExactBoundaries(t *testing.T) {
	cases := []struct{ name, text string }{
		{"ascii", "model"},
		{"html", "<model>&image>"},
		{"real_separators", "a\u2028b\u2029c"},
		{"literal_backslash_u", `\u2028\\u2029`},
		{"mixed_literal_unicode", "<>&é e\u0301雪🙂\u2028\\u2028\u2029\\\\u2029"},
	}
	for _, tc := range cases {
		for _, extra := range []int{0, 1} {
			t.Run(fmt.Sprintf("%s_%d_bytes", tc.name, MaxPerformancePolicyBytes+extra), func(t *testing.T) {
				d := performancePolicyAtCanonicalSize(t, MaxPerformancePolicyBytes+extra, tc.text)
				p, e := NewPerformancePolicy(d)
				if extra == 0 {
					if e != nil || !reflect.DeepEqual(p.Definition(), d) {
						t.Fatalf("exact262144-byte policy was not preserved/admitted: %v", e)
					}
				} else if p != nil || !errors.Is(e, ErrPerformancePolicyBudget) {
					t.Fatalf("whole262145-byte policy must be rejected: %v", e)
				}
			})
		}
	}
}

func TestPerformancePolicyCanonicalAcceptedExamplesMatchSemanticDomain(t *testing.T) {
	for _, name := range []string{"PerformancePolicyDefinitionV1", "PerformancePolicyDefinitionV1Minimal"} {
		t.Run(name, func(t *testing.T) {
			raw, e := os.ReadFile("../../../../../contracts/examples/accepted/" + name + ".json")
			if e != nil {
				t.Fatal(e)
			}
			var definition PerformancePolicyDefinitionV1
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.DisallowUnknownFields()
			if e = decoder.Decode(&definition); e != nil {
				t.Fatal(e)
			}
			if _, e = NewPerformancePolicy(definition); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func performanceNumber(v uint64) *uint64                     { return &v }
func performanceString(v string) *string                     { return &v }
func performanceMode(v ExperienceModeKey) *ExperienceModeKey { return &v }
func performanceLabel(v string) PerformanceLabelV1           { return PerformanceLabelV1{EN: v, ZH: "策略"} }
func performanceFixture() PerformancePolicyDefinitionV1 {
	d := PerformancePolicyDefinitionV1{SchemaVersion: "1", Models: []PerformanceModelV1{}, Routes: []PerformanceRouteV1{}, Offers: []PerformanceOfferV1{}, Modes: []ExperienceModeV1{}, Subscriptions: []SubscriptionOfferV1{}, QuotaPolicies: []PerformanceQuotaPolicyV1{}, QuotaCalendar: PerformanceQuotaCalendarV1{Timezone: "UTC", MonthKind: "calendar", CounterSettlement: "committed_success"}}
	for _, mode := range []ExperienceModeKey{ExperienceQuickChat, ExperienceDeepStory, ExperienceSoulMate} {
		for _, cap := range []PerformanceCapabilityKey{PerformanceChatText, PerformanceChatTTS} {
			stem := string(mode) + "_" + string(cap)
			d.Models = append(d.Models, PerformanceModelV1{Key: stem + "_model", Capability: cap, Label: performanceLabel(stem), ProviderProfileKey: "provider_a", ProviderModelKey: stem, Enabled: true, ProviderCostUpperBound: "20", ProviderCostCurrency: "USD", MaxInputTokens: 0, MaxOutputTokens: 0, RequestTimeoutMs: 1000})
			d.Routes = append(d.Routes, PerformanceRouteV1{Key: stem + "_route", Capability: cap, PrimaryModelKey: stem + "_model", BackupModelKeys: []string{}, KnownFailureMaxAttempts: 2, FailureThreshold: 2, FailureWindowSeconds: 60, CooldownSeconds: 30, HalfOpenLeaseSeconds: 10, RetryBackoffMs: 25, OperationDeadlineMs: 3000})
			d.Offers = append(d.Offers, PerformanceOfferV1{Key: stem + "_offer", Capability: cap, Label: performanceLabel(stem), RouteKey: stem + "_route", Enabled: true, UserSelectable: true, FixedDiamondUnits: "123", RequiredModeKeys: []ExperienceModeKey{mode}, QuotaPolicyKeys: []string{}})
		}
		text, tts := string(mode)+"_chat_text_offer", string(mode)+"_chat_tts_offer"
		d.Modes = append(d.Modes, ExperienceModeV1{Key: mode, Label: performanceLabel(string(mode)), Enabled: true, DefaultTextOfferKey: &text, DefaultTtsOfferKey: &tts, TextOfferKeys: []string{text}, TtsOfferKeys: []string{tts}})
	}
	d.Subscriptions = append(d.Subscriptions, SubscriptionOfferV1{Key: "all_modes", Label: performanceLabel("All modes"), Enabled: true, GrantedModeKeys: []ExperienceModeKey{ExperienceQuickChat, ExperienceDeepStory, ExperienceSoulMate}, QuotaPolicyKeys: []string{}, Price: SubscriptionOfferPriceV1{Currency: "USD", MinorUnits: "1000", BillingInterval: "month"}})
	return d
}
func performanceValid(t *testing.T, d PerformancePolicyDefinitionV1) *PerformancePolicy {
	t.Helper()
	p, e := NewPerformancePolicy(d)
	if e != nil {
		t.Fatal(e)
	}
	return p
}

func TestPerformancePolicyRejectsNoncanonicalDefinitions(t *testing.T) {
	cases := []struct {
		name   string
		change func(*PerformancePolicyDefinitionV1)
	}{
		{"missing modes", func(d *PerformancePolicyDefinitionV1) { d.Modes = d.Modes[:2] }},
		{"duplicate mode", func(d *PerformancePolicyDefinitionV1) { d.Modes[2] = d.Modes[0] }},
		{"old soulmate key", func(d *PerformancePolicyDefinitionV1) { d.Modes[2].Key = "soulmate" }},
		{"duplicate model", func(d *PerformancePolicyDefinitionV1) { d.Models = append(d.Models, d.Models[0]) }},
		{"missing model", func(d *PerformancePolicyDefinitionV1) { d.Routes[0].PrimaryModelKey = "missing" }},
		{"cross capability model", func(d *PerformancePolicyDefinitionV1) { d.Routes[0].PrimaryModelKey = d.Models[1].Key }},
		{"different supplier currency", func(d *PerformancePolicyDefinitionV1) {
			b := d.Models[0]
			b.Key = "backup"
			b.ProviderCostCurrency = "EUR"
			d.Models = append(d.Models, b)
			d.Routes[0].BackupModelKeys = []string{"backup"}
		}},
		{"primary duplicate backup", func(d *PerformancePolicyDefinitionV1) {
			d.Routes[0].BackupModelKeys = []string{d.Routes[0].PrimaryModelKey}
		}},
		{"cross capability offer", func(d *PerformancePolicyDefinitionV1) { d.Offers[0].RouteKey = d.Routes[1].Key }},
		{"wrong mode default", func(d *PerformancePolicyDefinitionV1) { d.Modes[0].DefaultTextOfferKey = d.Modes[0].DefaultTtsOfferKey }},
		{"default requires other mode", func(d *PerformancePolicyDefinitionV1) {
			d.Offers[0].RequiredModeKeys = []ExperienceModeKey{ExperienceDeepStory}
		}},
		{"disabled granted mode", func(d *PerformancePolicyDefinitionV1) { d.Modes[0].Enabled = false }},
		{"missing quota reference", func(d *PerformancePolicyDefinitionV1) { d.Offers[0].QuotaPolicyKeys = []string{"missing"} }},
		{"bad quota scope", func(d *PerformancePolicyDefinitionV1) {
			d.QuotaPolicies = []PerformanceQuotaPolicyV1{{Key: "quota", Capability: PerformanceChatText, Scope: "account_mode"}}
		}},
		{"unknown capability", func(d *PerformancePolicyDefinitionV1) { d.Models[0].Capability = "generic_text" }},
		{"leading-zero diamonds", func(d *PerformancePolicyDefinitionV1) { d.Offers[0].FixedDiamondUnits = "01" }},
		{"over18digit cost", func(d *PerformancePolicyDefinitionV1) { d.Models[0].ProviderCostUpperBound = "1000000000000000000" }},
		{"bad currency", func(d *PerformancePolicyDefinitionV1) { d.Models[0].ProviderCostCurrency = "usd" }},
		{"blank label", func(d *PerformancePolicyDefinitionV1) { d.Models[0].Label.EN = "　 " }},
		{"control label", func(d *PerformancePolicyDefinitionV1) { d.Models[0].Label.ZH = "a\nb" }},
		{"invalid unicode", func(d *PerformancePolicyDefinitionV1) { d.Models[0].Label.EN = string([]byte{0xff}) }},
		{"literal text not trimmed", func(d *PerformancePolicyDefinitionV1) { d.Models[0].Key = " key" }},
		{"nil array", func(d *PerformancePolicyDefinitionV1) { d.Routes[0].BackupModelKeys = nil }},
		{"nonUTC quota", func(d *PerformancePolicyDefinitionV1) { d.QuotaCalendar.Timezone = "Asia/Kuala_Lumpur" }},
		{"too many attempts", func(d *PerformancePolicyDefinitionV1) { d.Routes[0].KnownFailureMaxAttempts = 3 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := performanceFixture()
			tc.change(&d)
			if _, e := NewPerformancePolicy(d); !errors.Is(e, ErrPerformancePolicyInvalid) {
				t.Fatalf("expected finite validation failure, got %v", e)
			}
		})
	}
}

func TestPerformancePolicyCopiesEveryCallerOwnedValue(t *testing.T) {
	d := performanceFixture()
	d.QuotaPolicies = []PerformanceQuotaPolicyV1{{Key: "daily", Capability: PerformanceChatText, Scope: "account_capability", DailyHardLimit: performanceNumber(1)}}
	d.Offers[0].QuotaPolicyKeys = []string{"daily"}
	before := performanceValid(t, d).Definition()
	p := performanceValid(t, d)
	d.Models[0].Label.EN = "mutated"
	d.Routes[0].BackupModelKeys = append(d.Routes[0].BackupModelKeys, "bad")
	d.Offers[0].RequiredModeKeys[0] = ExperienceSoulMate
	*d.Modes[0].DefaultTextOfferKey = "bad"
	*d.QuotaPolicies[0].DailyHardLimit = 99
	d.Subscriptions[0].GrantedModeKeys[0] = ExperienceSoulMate
	if !reflect.DeepEqual(p.Definition(), before) {
		t.Fatal("caller mutation changed frozen policy")
	}
	out := p.Definition()
	*out.Modes[0].DefaultTextOfferKey = "changed"
	*out.QuotaPolicies[0].DailyHardLimit = 10
	out.Offers[0].QuotaPolicyKeys[0] = "bad"
	if !reflect.DeepEqual(p.Definition(), before) {
		t.Fatal("accessor exposes policy storage")
	}
}

func TestPerformancePolicyPreservesLiteralUnicodeZeroAndClosedShape(t *testing.T) {
	d := performanceFixture()
	d.Models[0].ProviderModelKey = " é / 原文 "
	d.Models[0].ProviderCostUpperBound = "0"
	d.Offers[0].FixedDiamondUnits = "0"
	p := performanceValid(t, d)
	if !reflect.DeepEqual(p.Definition(), d) {
		t.Fatal("validation changed caller values")
	}
	raw, e := json.Marshal(p.Definition())
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"\"schemaVersion\"", "\"knownFailureMaxAttempts\"", "\"fixedDiamondUnits\"", "\"providerProfileKey\"", "\"soul_mate\""} {
		if !strings.Contains(string(raw), key) {
			t.Fatal(key)
		}
	}
}

func TestPerformancePolicyInactiveAndZeroCatalogIsExplicitNotAnImplicitQuickChat(t *testing.T) {
	d := PerformancePolicyDefinitionV1{SchemaVersion: "1", Models: []PerformanceModelV1{}, Routes: []PerformanceRouteV1{}, Offers: []PerformanceOfferV1{}, Modes: []ExperienceModeV1{}, Subscriptions: []SubscriptionOfferV1{}, QuotaPolicies: []PerformanceQuotaPolicyV1{}, QuotaCalendar: PerformanceQuotaCalendarV1{Timezone: "UTC", MonthKind: "calendar", CounterSettlement: "committed_success"}}
	for _, key := range []ExperienceModeKey{ExperienceQuickChat, ExperienceDeepStory, ExperienceSoulMate} {
		d.Modes = append(d.Modes, ExperienceModeV1{Key: key, Label: performanceLabel(string(key)), TextOfferKeys: []string{}, TtsOfferKeys: []string{}})
	}
	p := performanceValid(t, d)
	if _, e := p.SelectOfferRoute(performanceRequest(ExperienceQuickChat)); !errors.Is(e, ErrPerformanceModeUnavailable) {
		t.Fatal(e)
	}
}

func TestPerformancePolicyRejectsEveryCollectionAndNullableReferenceMismatch(t *testing.T) {
	changes := []struct {
		name   string
		change func(*PerformancePolicyDefinitionV1)
	}{
		{"duplicate route", func(d *PerformancePolicyDefinitionV1) { d.Routes = append(d.Routes, d.Routes[0]) }},
		{"duplicate offer", func(d *PerformancePolicyDefinitionV1) { d.Offers = append(d.Offers, d.Offers[0]) }},
		{"duplicate subscription", func(d *PerformancePolicyDefinitionV1) { d.Subscriptions = append(d.Subscriptions, d.Subscriptions[0]) }},
		{"duplicate quota", func(d *PerformancePolicyDefinitionV1) {
			q := PerformanceQuotaPolicyV1{Key: "q", Capability: PerformanceChatText, Scope: "account_capability"}
			d.QuotaPolicies = []PerformanceQuotaPolicyV1{q, q}
		}},
		{"cross capability quota", func(d *PerformancePolicyDefinitionV1) {
			d.QuotaPolicies = []PerformanceQuotaPolicyV1{{Key: "q", Capability: PerformanceChatTTS, Scope: "account_capability"}}
			d.Offers[0].QuotaPolicyKeys = []string{"q"}
		}},
		{"account quota has mode", func(d *PerformancePolicyDefinitionV1) {
			d.QuotaPolicies = []PerformanceQuotaPolicyV1{{Key: "q", Capability: PerformanceChatText, Scope: "account_capability", ModeKey: performanceMode(ExperienceQuickChat)}}
		}},
		{"offer quota missing offer", func(d *PerformancePolicyDefinitionV1) {
			d.QuotaPolicies = []PerformanceQuotaPolicyV1{{Key: "q", Capability: PerformanceChatText, Scope: "account_offer", OfferKey: performanceString("missing")}}
		}},
		{"offer quota different cap", func(d *PerformancePolicyDefinitionV1) {
			d.QuotaPolicies = []PerformanceQuotaPolicyV1{{Key: "q", Capability: PerformanceChatText, Scope: "account_offer", OfferKey: performanceString(d.Offers[1].Key)}}
		}},
		{"quota over maximum", func(d *PerformancePolicyDefinitionV1) {
			d.QuotaPolicies = []PerformanceQuotaPolicyV1{{Key: "q", Capability: PerformanceChatText, Scope: "account_capability", DailyHardLimit: performanceNumber(1000000001)}}
		}},
		{"missing subscription quota", func(d *PerformancePolicyDefinitionV1) { d.Subscriptions[0].QuotaPolicyKeys = []string{"missing"} }},
		{"no granted modes", func(d *PerformancePolicyDefinitionV1) { d.Subscriptions[0].GrantedModeKeys = []ExperienceModeKey{} }},
		{"wrong payment currency", func(d *PerformancePolicyDefinitionV1) { d.Subscriptions[0].Price.Currency = "USDT" }},
		{"wrong billing period", func(d *PerformancePolicyDefinitionV1) { d.Subscriptions[0].Price.BillingInterval = "year" }},
		{"default nil when enabled", func(d *PerformancePolicyDefinitionV1) { d.Modes[0].DefaultTextOfferKey = nil }},
		{"nil mode offer list", func(d *PerformancePolicyDefinitionV1) { d.Modes[0].TtsOfferKeys = nil }},
		{"duplicate mode offer list", func(d *PerformancePolicyDefinitionV1) {
			d.Modes[0].TextOfferKeys = append(d.Modes[0].TextOfferKeys, d.Modes[0].TextOfferKeys[0])
		}},
		{"negative decimal string", func(d *PerformancePolicyDefinitionV1) { d.Offers[0].FixedDiamondUnits = "-1" }},
		{"exponent decimal string", func(d *PerformancePolicyDefinitionV1) { d.Models[0].ProviderCostUpperBound = "1e2" }},
		{"missing provider profile", func(d *PerformancePolicyDefinitionV1) { d.Models[0].ProviderProfileKey = "" }},
		{"model timeout minimum", func(d *PerformancePolicyDefinitionV1) { d.Models[0].RequestTimeoutMs = 999 }},
	}
	for _, tc := range changes {
		t.Run(tc.name, func(t *testing.T) {
			d := performanceFixture()
			tc.change(&d)
			if _, e := NewPerformancePolicy(d); !errors.Is(e, ErrPerformancePolicyInvalid) {
				t.Fatal(e)
			}
		})
	}
}

func TestPerformancePolicyRejectsCanonicalBodyBudgetRatherThanPartialCatalog(t *testing.T) {
	d := performanceFixture()
	for len(d.Models) < 128 {
		m := d.Models[0]
		m.Key = "model_" + strings.Repeat("x", 40) + string(rune('a'+len(d.Models)%26)) + strings.Repeat("y", len(d.Models)/26)
		m.ProviderModelKey = strings.Repeat("雪", 256)
		m.Label = PerformanceLabelV1{EN: strings.Repeat("a", 120), ZH: strings.Repeat("雪", 120)}
		d.Models = append(d.Models, m)
	}
	// The initial 128 models alone fit. Fill independent catalogs without dangling refs.
	for len(d.Offers) < 128 {
		o := d.Offers[0]
		o.Key = "offer_" + strings.Repeat("a", len(d.Offers)/26) + string(rune('a'+len(d.Offers)%26))
		o.Label = PerformanceLabelV1{EN: strings.Repeat("a", 120), ZH: strings.Repeat("雪", 120)}
		d.Offers = append(d.Offers, o)
	}
	if _, e := NewPerformancePolicy(d); !errors.Is(e, ErrPerformancePolicyBudget) {
		t.Fatalf("expected whole body budget failure, got %v", e)
	}
}

func performanceRequest(mode ExperienceModeKey) PerformanceSelectionRequest {
	now := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	return PerformanceSelectionRequest{Purpose: "customer", Capability: PerformanceChatText, ModeKey: performanceMode(mode), ActiveModeKeys: []ExperienceModeKey{mode}, Health: map[string]PerformanceModelHealth{}, StartedAt: now, Now: now, Deadline: now.Add(3 * time.Second), Budget: DispatchBudget{}, BudgetKind: "normal"}
}
