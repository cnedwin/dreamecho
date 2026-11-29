package domain

import (
	"errors"
	"testing"
	"time"
)

func TestPerformanceRouteKeepsThreeTextAndThreeTTSModelsIndependent(t *testing.T) {
	p := performanceValid(t, performanceFixture())
	selected := map[string]bool{}
	for _, m := range []ExperienceModeKey{ExperienceQuickChat, ExperienceDeepStory, ExperienceSoulMate} {
		for _, cap := range []PerformanceCapabilityKey{PerformanceChatText, PerformanceChatTTS} {
			q := performanceRequest(m)
			q.Capability = cap
			model := string(m) + "_" + string(cap) + "_model"
			q.Health[model] = PerformanceModelHealth{Known: true, State: "closed"}
			got, e := p.SelectOfferRoute(q)
			if e != nil {
				t.Fatal(e)
			}
			if got.Model.Key != model || got.Offer.FixedDiamondUnits != "123" || got.ModeKey == nil || *got.ModeKey != m {
				t.Fatalf("mode silently remapped: %+v", got)
			}
			selected[got.Model.Key] = true
			got.Model.Label.EN = "mutated"
		}
	}
	if len(selected) != 6 {
		t.Fatal("capability routes collapsed to Quick Chat")
	}
}

func TestPerformanceRouteFailsClosedForUnknownDisabledAndLockedModes(t *testing.T) {
	for _, name := range []string{"no mode", "inactive mode", "unknown health", "disabled model", "disabled offer", "not selectable", "expired deadline", "no budget", "invalid budget"} {
		t.Run(name, func(t *testing.T) {
			d := performanceFixture()
			q := performanceRequest(ExperienceQuickChat)
			q.Health[d.Models[0].Key] = PerformanceModelHealth{Known: true, State: "closed"}
			switch name {
			case "no mode":
				q.ModeKey = nil
			case "inactive mode":
				q.ActiveModeKeys = []ExperienceModeKey{ExperienceSoulMate}
			case "unknown health":
				q.Health = map[string]PerformanceModelHealth{}
			case "disabled model":
				d.Models[0].Enabled = false
			case "disabled offer":
				d.Offers[0].Enabled = false
			case "not selectable":
				d.Offers[0].UserSelectable = false
			case "expired deadline":
				q.Now = q.Deadline
			case "no budget":
				q.Budget.NormalUsed = 4
			case "invalid budget":
				q.Budget.NormalUsed = 5
			}
			p := performanceValid(t, d)
			if _, e := p.SelectOfferRoute(q); e == nil {
				t.Fatal("unavailable route admitted")
			}
		})
	}
}

func TestPerformanceRouteBackupPreservesLogicalPriceAndDeadlineBudget(t *testing.T) {
	d := performanceFixture()
	b := d.Models[0]
	b.Key = "backup"
	b.ProviderProfileKey = "provider_b"
	b.ProviderModelKey = "different_physical"
	b.ProviderCostUpperBound = "999"
	b.RequestTimeoutMs = 1000
	d.Models = append(d.Models, b)
	d.Routes[0].BackupModelKeys = []string{b.Key}
	p := performanceValid(t, d)
	q := performanceRequest(ExperienceQuickChat)
	q.Health[d.Models[0].Key] = PerformanceModelHealth{Known: true, State: "open", CooldownUntil: q.Now.Add(time.Minute)}
	q.Health[b.Key] = PerformanceModelHealth{Known: true, State: "closed"}
	got, e := p.SelectOfferRoute(q)
	if e != nil {
		t.Fatal(e)
	}
	if got.Model.Key != "backup" || got.Offer.FixedDiamondUnits != "123" || got.BudgetKind != "normal" {
		t.Fatalf("fallback changed user offer: %+v", got)
	}
	q.Budget = DispatchBudget{NormalUsed: 4}
	q.BudgetKind = "extra"
	got, e = p.SelectOfferRoute(q)
	if e != nil || got.BudgetKind != "extra" {
		t.Fatal(e)
	}
	q.Budget.ExtraUsed = 1
	if _, e = p.SelectOfferRoute(q); !errors.Is(e, ErrPerformanceBudgetExhausted) {
		t.Fatal(e)
	}
	q = performanceRequest(ExperienceQuickChat)
	q.Health[b.Key] = PerformanceModelHealth{Known: true, State: "closed"}
	q.Now = q.Deadline.Add(-500 * time.Millisecond)
	if _, e = p.SelectOfferRoute(q); !errors.Is(e, ErrPerformanceRouteUnavailable) {
		t.Fatal(e)
	}
}

func TestPerformanceFallbackNeverReplaysSentUnknownOrPartialOutput(t *testing.T) {
	d := performanceFixture()
	b := d.Models[0]
	b.Key = "backup"
	d.Models = append(d.Models, b)
	d.Routes[0].BackupModelKeys = []string{b.Key}
	p := performanceValid(t, d)
	for _, outcome := range []string{"not_sent", "rejected_not_executed", "sent", "unknown", "completed", "timeout", "rejected_no_execution"} {
		for _, partial := range []bool{false, true} {
			q := performanceRequest(ExperienceQuickChat)
			q.Health[b.Key] = PerformanceModelHealth{Known: true, State: "closed"}
			q.PriorAttempts = []PerformanceAttemptEvidence{{ModelKey: d.Models[0].Key, Execution: outcome, PartialOutput: partial}}
			got, e := p.SelectOfferRoute(q)
			allowed := (outcome == "not_sent" || outcome == "rejected_not_executed") && !partial
			if allowed {
				if e != nil || got.Model.Key != "backup" || got.AttemptNumber != 2 || got.BackoffMs != 25 {
					t.Fatalf("safe known failure refused: %+v %v", got, e)
				}
			} else if !errors.Is(e, ErrPerformanceFallbackUnsafe) {
				t.Fatalf("%s partial=%v: %v", outcome, partial, e)
			}
		}
	}
	q := performanceRequest(ExperienceQuickChat)
	q.PriorAttempts = []PerformanceAttemptEvidence{{ModelKey: d.Models[0].Key, Execution: "not_sent"}, {ModelKey: b.Key, Execution: "not_sent"}}
	if _, e := p.SelectOfferRoute(q); e == nil {
		t.Fatal("third attempt admitted")
	}
	d.Routes[0].KnownFailureMaxAttempts = 1
	p = performanceValid(t, d)
	q.PriorAttempts = q.PriorAttempts[:1]
	if _, e := p.SelectOfferRoute(q); e == nil {
		t.Fatal("route attempt limit bypassed")
	}
}

func TestPerformanceFallbackEvidenceMustBelongToOriginalRoute(t *testing.T) {
	route := performanceFixture().Routes[0]
	for _, key := range []string{"", "foreign_model"} {
		prior := []PerformanceAttemptEvidence{{ModelKey: key, Execution: "not_sent"}}
		if e := CanPerformanceFallback(route, prior, DispatchBudget{}, "normal"); !errors.Is(e, ErrPerformanceFallbackUnsafe) {
			t.Fatalf("foreign model evidence admitted: %q %v", key, e)
		}
	}
	prior := []PerformanceAttemptEvidence{{ModelKey: route.PrimaryModelKey, Execution: "not_sent"}}
	if e := CanPerformanceFallback(route, prior, DispatchBudget{}, "normal"); e != nil {
		t.Fatalf("original model known failure refused: %v", e)
	}
}

func TestPerformanceCircuitThresholdWindowAndHalfOpenArePureDecisions(t *testing.T) {
	r := performanceFixture().Routes[0]
	now := performanceRequest(ExperienceQuickChat).Now
	health := PerformanceModelHealth{Known: true, State: "closed", FailureCount: 2, WindowStartedAt: now.Add(-time.Second), LastFailureAt: now}
	d, e := EvaluatePerformanceCircuit(r, health, now)
	if e != nil || d.Allow || d.NextState != "open" {
		t.Fatalf("threshold: %+v %v", d, e)
	}
	d, e = EvaluatePerformanceCircuit(r, health, now.Add(31*time.Second))
	if e != nil || !d.Allow || !d.ProbeRequired || d.NextState != "half_open" {
		t.Fatalf("cooldown probe decision: %+v %v", d, e)
	}
	health.State = "half_open"
	health.ProbeLeaseUntil = now.Add(time.Second)
	d, e = EvaluatePerformanceCircuit(r, health, now)
	if e != nil || d.Allow {
		t.Fatalf("live probe lease bypassed: %+v %v", d, e)
	}
	d, e = EvaluatePerformanceCircuit(r, health, now.Add(time.Second))
	if e != nil || !d.ProbeRequired || !d.Allow {
		t.Fatal(e)
	}
	health = PerformanceModelHealth{Known: true, State: "closed", FailureCount: 2, WindowStartedAt: now.Add(-61 * time.Second), LastFailureAt: now.Add(-61 * time.Second)}
	d, e = EvaluatePerformanceCircuit(r, health, now)
	if e != nil || !d.Allow || d.ProbeRequired {
		t.Fatalf("old failures block new window: %+v %v", d, e)
	}
}

func TestPerformanceRouteDoesNotExposeInternalOffersAndChecksAllScopes(t *testing.T) {
	d := performanceFixture()
	m := d.Models[0]
	m.Key = "internal_tags_model"
	m.Capability = PerformanceUGCTags
	d.Models = append(d.Models, m)
	r := d.Routes[0]
	r.Key = "internal_tags_route"
	r.Capability = PerformanceUGCTags
	r.PrimaryModelKey = m.Key
	d.Routes = append(d.Routes, r)
	o := d.Offers[0]
	o.Key = "internal_tags_offer"
	o.Capability = PerformanceUGCTags
	o.RouteKey = r.Key
	o.UserSelectable = false
	o.RequiredModeKeys = []ExperienceModeKey{}
	d.Offers = append(d.Offers, o)
	p := performanceValid(t, d)
	q := performanceRequest(ExperienceQuickChat)
	q.Capability = PerformanceUGCTags
	q.ModeKey = nil
	q.ActiveModeKeys = []ExperienceModeKey{}
	q.OfferKey = o.Key
	q.Health[m.Key] = PerformanceModelHealth{Known: true, State: "closed"}
	if _, e := p.SelectOfferRoute(q); !errors.Is(e, ErrPerformanceOfferUnavailable) {
		t.Fatal(e)
	}
	q.Purpose = "internal"
	got, e := p.SelectOfferRoute(q)
	if e != nil || got.Model.Key != m.Key {
		t.Fatalf("explicit internal selection: %+v %v", got, e)
	}
	q.Purpose = ""
	if _, e := p.SelectOfferRoute(q); e == nil {
		t.Fatal("omitted selection purpose accepted")
	}
}

func TestPerformanceRouteRequiresEveryApplicableModeAndOfferQuotaWithoutAliasing(t *testing.T) {
	d := performanceFixture()
	offerKey := d.Offers[0].Key
	d.QuotaPolicies = []PerformanceQuotaPolicyV1{{Key: "account", Capability: PerformanceChatText, Scope: "account_capability", DailyHardLimit: performanceNumber(1)}, {Key: "mode", Capability: PerformanceChatText, Scope: "account_mode", ModeKey: performanceMode(ExperienceQuickChat), MonthlyHardLimit: performanceNumber(2)}, {Key: "offer", Capability: PerformanceChatText, Scope: "account_offer", OfferKey: &offerKey, DailyFreeLimit: performanceNumber(0)}}
	d.Offers[0].QuotaPolicyKeys = []string{"account", "mode", "offer"}
	p := performanceValid(t, d)
	q := performanceRequest(ExperienceQuickChat)
	q.Health[d.Models[0].Key] = PerformanceModelHealth{Known: true, State: "closed"}
	got, e := p.SelectOfferRoute(q)
	if e != nil || len(got.QuotaPolicies) != 3 {
		t.Fatalf("quota list: %+v %v", got, e)
	}
	*got.QuotaPolicies[0].DailyHardLimit = 99
	got.Offer.RequiredModeKeys[0] = ExperienceSoulMate
	got.Route.BackupModelKeys = append(got.Route.BackupModelKeys, "bad")
	*got.ModeKey = ExperienceSoulMate
	again, e := p.SelectOfferRoute(q)
	if e != nil || *again.QuotaPolicies[0].DailyHardLimit != 1 || *again.ModeKey != ExperienceQuickChat || again.Offer.RequiredModeKeys[0] != ExperienceQuickChat {
		t.Fatalf("decision aliases policy/request: %+v %v", again, e)
	}
}

func TestPerformanceRouteDeadlineCannotBeExtendedOnRetryOrSkipBackoff(t *testing.T) {
	d := performanceFixture()
	b := d.Models[0]
	b.Key = "short_backup"
	d.Models = append(d.Models, b)
	d.Routes[0].BackupModelKeys = []string{b.Key}
	p := performanceValid(t, d)
	q := performanceRequest(ExperienceQuickChat)
	q.PriorAttempts = []PerformanceAttemptEvidence{{ModelKey: d.Models[0].Key, Execution: "not_sent"}}
	q.Health[b.Key] = PerformanceModelHealth{Known: true, State: "closed"}
	q.Now = q.StartedAt.Add(2000 * time.Millisecond)
	q.Deadline = q.StartedAt.Add(time.Hour)
	if _, e := p.SelectOfferRoute(q); !errors.Is(e, ErrPerformanceRouteUnavailable) {
		t.Fatal("backoff/route deadline bypassed", e)
	}
	q.Now = q.StartedAt.Add(1975 * time.Millisecond)
	got, e := p.SelectOfferRoute(q)
	if e != nil || !got.EffectiveDeadline.Equal(q.StartedAt.Add(3*time.Second)) {
		t.Fatalf("exact deadline boundary: %+v %v", got, e)
	}
}
