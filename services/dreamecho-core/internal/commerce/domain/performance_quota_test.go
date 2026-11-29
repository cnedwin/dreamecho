package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func quoteN(v uint64) *uint64 { return &v }
func quoteS(v string) *string { return &v }
func quoteAt() time.Time      { return time.Date(2028, 2, 29, 23, 59, 59, 123456789, time.UTC) }
func quoteRule(key string) PerformanceQuotaSnapshot {
	return PerformanceQuotaSnapshot{Key: key, Capability: "ugc_text", Scope: "account_capability"}
}
func quoteSelection() PerformanceOfferSelection {
	return PerformanceOfferSelection{Capability: "ugc_text", OfferKey: "text_one"}
}
func quotePeriod(id string, from time.Time, rules ...PerformanceQuotaSnapshot) PerformanceEntitlementPeriod {
	keys := []string{}
	for _, q := range rules {
		keys = append(keys, q.Key)
	}
	b := PerformanceBenefitSnapshot{SchemaVersion: "1", SourcePolicy: PerformancePolicyReference{PolicyID: "de_policy_" + strings.Repeat("1", 26), Revision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}, Subscription: PerformanceSubscriptionSnapshot{Key: "sub", Label: PerformanceLabel{EN: "Subscription", ZH: "订阅"}, Enabled: true, GrantedModeKeys: []string{"quick_chat"}, QuotaPolicyKeys: keys, Price: PerformanceSubscriptionPrice{Currency: "USD", MinorUnits: "0", BillingInterval: "month"}}, QuotaPolicies: rules}
	return PerformanceEntitlementPeriod{GrantOperationID: "de_operation_" + strings.Repeat(id, 26), Grant: AccountEntitlementEvent{Kind: "grant", PeriodID: "de_entitlement_period_" + strings.Repeat(id, 26), Origin: "operations_grant", ValidFrom: from.Format(time.RFC3339Nano), ValidUntil: from.Add(24 * time.Hour).Format(time.RFC3339Nano), Benefits: &b}}
}
func quoteUsage(p PerformanceCompiledQuotaPlan) []PerformanceQuotaUsage {
	out := []PerformanceQuotaUsage{}
	for _, w := range p.Windows {
		out = append(out, PerformanceQuotaUsage{Window: w})
	}
	return out
}

func TestPerformanceQuoteActorIntentBoundaries(t *testing.T) {
	a := PerformanceChargeActor{TenantID: "de_tenant_" + strings.Repeat("1", 26), PrincipalID: "de_principal_" + strings.Repeat("2", 26), Region: "local", RequiredRole: "AUTHOR", AuthorizationVersion: 1, Intent: "account_view"}
	if e := ValidatePerformanceChargeActor(a); e != nil {
		t.Fatal(e)
	}
	a.Intent = "quote_original"
	if e := ValidatePerformanceChargeActor(a); e != nil {
		t.Fatal(e)
	}
	a.Intent = "quote_create"
	if ValidatePerformanceChargeActor(a) == nil {
		t.Fatal("create without generation purpose accepted")
	}
	a.PurposeKind = "account_generation"
	if e := ValidatePerformanceChargeActor(a); e != nil {
		t.Fatal(e)
	}
	a.InstanceID = "de_instance_" + strings.Repeat("3", 26)
	if ValidatePerformanceChargeActor(a) == nil {
		t.Fatal("AUTHOR with world placeholder")
	}
	a.RequiredRole = "PLAYER"
	a.Intent = "quote_original"
	a.BranchID = "de_branch_" + strings.Repeat("4", 26)
	a.PurposeKind = ""
	if e := ValidatePerformanceChargeActor(a); e != nil {
		t.Fatal(e)
	}
	a.RequiredRole = "OPERATOR"
	if ValidatePerformanceChargeActor(a) == nil {
		t.Fatal("operator cast accepted")
	}
}

func TestPerformanceQuoteTaskPurposeCapabilityMatrix(t *testing.T) {
	task := PerformanceQuoteTask{Purpose: json.RawMessage(`{"kind":"account_generation","editor":{"kind":"scratch","draftKey":"scratch_one","revision":0},"locale":"en"}`), Selection: quoteSelection(), Quantity: 1, InputHash: "sha256:" + strings.Repeat("a", 64), InputCanonicalBytes: 12, Parameters: json.RawMessage(`{"kind":"text","maxOutputTokens":128}`)}
	if e := ValidatePerformanceQuoteTask(task, "AUTHOR"); e != nil {
		t.Fatal(e)
	}
	if ValidatePerformanceQuoteTask(task, "PLAYER") == nil {
		t.Fatal("PLAYER gained authoring purpose")
	}
	task.Quantity = 2
	if ValidatePerformanceQuoteTask(task, "AUTHOR") == nil {
		t.Fatal("batch accepted")
	}
	task.Quantity = 1
	task.Selection.Capability = "director_text"
	if ValidatePerformanceQuoteTask(task, "AUTHOR") == nil {
		t.Fatal("private capability became public quote")
	}
}

func TestPerformanceQuotaWholeCandidateBeforeCapacity(t *testing.T) {
	now := quoteAt()
	older := quoteRule("older")
	older.DailyFreeLimit = quoteN(100)
	first := quoteRule("z_first")
	first.DailyFreeLimit = quoteN(0)
	second := quoteRule("a_second")
	second.DailyFreeLimit = quoteN(100)
	periods := []PerformanceEntitlementPeriod{quotePeriod("1", now.Add(-time.Hour), older), quotePeriod("2", now.Add(-time.Minute), first, second)}
	p, e := CompilePerformanceQuotaPlan(quoteSelection(), []string{}, []PerformanceQuotaSnapshot{}, periods, now, PerformanceOriginPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	if p.FreeBasis == nil || p.FreeBasis.Rule.Key != "z_first" {
		t.Fatalf("wrong whole candidate: %+v", p.FreeBasis)
	}
	d, e := EvaluatePerformanceQuoteQuota(p, quoteUsage(p), 5)
	if e != nil || d.ChargeKind != "diamonds" || d.ChargeUnits != 5 {
		t.Fatalf("exhaustion fell through: %+v %v", d, e)
	}
	periods[1].Grant.ValidFrom = periods[0].Grant.ValidFrom
	p, e = CompilePerformanceQuotaPlan(quoteSelection(), []string{}, []PerformanceQuotaSnapshot{}, periods, now, PerformanceOriginPolicy{})
	if e != nil || p.FreeBasis.PeriodID != periods[0].Grant.PeriodID {
		t.Fatalf("ASC period tie: %v %+v", e, p.FreeBasis)
	}
}

func TestPerformanceQuotaHardAndStableSharedCounter(t *testing.T) {
	now := quoteAt()
	a := quoteRule("shared")
	a.DailyHardLimit = quoteN(5)
	b := a
	b.DailyHardLimit = quoteN(2)
	p, e := CompilePerformanceQuotaPlan(quoteSelection(), []string{"shared"}, []PerformanceQuotaSnapshot{a}, []PerformanceEntitlementPeriod{quotePeriod("1", now.Add(-time.Hour), b)}, now, PerformanceOriginPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Windows) != 2 || len(p.Rules) != 2 {
		t.Fatalf("dedup lost source constraint: %+v", p)
	}
	u := quoteUsage(p)
	u[0].HardUsed = 1
	u[0].HardReserved = 1
	if _, e = EvaluatePerformanceQuoteQuota(p, u, 1); !errors.Is(e, ErrPerformanceQuotaExhausted) {
		t.Fatalf("hardAND bypassed: %v", e)
	}
}

func TestPerformanceQuotaRetailZeroAndNullWindows(t *testing.T) {
	q := quoteRule("free")
	q.DailyFreeLimit = quoteN(2)
	p, e := CompilePerformanceQuotaPlan(quoteSelection(), []string{"free"}, []PerformanceQuotaSnapshot{q}, []PerformanceEntitlementPeriod{}, quoteAt(), PerformanceOriginPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	u := quoteUsage(p)
	u[1].FreeUsed = 50
	u[1].HardUsed = 50
	d, e := EvaluatePerformanceQuoteQuota(p, u, 7)
	if e != nil || d.ChargeKind != "free_allowance" || d.FreeRemaining[1] != nil {
		t.Fatalf("null is not unlimited: %+v %v", d, e)
	}
	d, e = EvaluatePerformanceQuoteQuota(p, u, 0)
	if e != nil || d.ChargeKind != "retail_zero" || d.FreeRemaining[0] != nil {
		t.Fatalf("retail zero spent free: %+v %v", d, e)
	}
	q.DailyHardLimit = quoteN(0)
	p, _ = CompilePerformanceQuotaPlan(quoteSelection(), []string{"free"}, []PerformanceQuotaSnapshot{q}, []PerformanceEntitlementPeriod{}, quoteAt(), PerformanceOriginPolicy{})
	if _, e = EvaluatePerformanceQuoteQuota(p, quoteUsage(p), 0); !errors.Is(e, ErrPerformanceQuotaExhausted) {
		t.Fatalf("hard0 bypass: %v", e)
	}
}

func TestPerformanceQuotaRequiresCompleteUsageProof(t *testing.T) {
	q := quoteRule("x")
	p, e := CompilePerformanceQuotaPlan(quoteSelection(), []string{"x"}, []PerformanceQuotaSnapshot{q}, []PerformanceEntitlementPeriod{}, quoteAt(), PerformanceOriginPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = EvaluatePerformanceQuoteQuota(p, nil, 1); e == nil {
		t.Fatal("missing backend treated as zero")
	}
	u := quoteUsage(p)
	u[1] = u[0]
	if _, e = EvaluatePerformanceQuoteQuota(p, u, 1); e == nil {
		t.Fatal("duplicate/missing window accepted")
	}
	u = quoteUsage(p)
	u[0].HardUsed = MaxPerformanceAccountCounter
	u[0].HardReserved = 1
	if _, e = EvaluatePerformanceQuoteQuota(p, u, 1); e == nil {
		t.Fatal("counter overflow accepted")
	}
}

func TestPerformanceQuotaUTCAndNanosecondEligibility(t *testing.T) {
	now := quoteAt()
	q := quoteRule("x")
	q.DailyFreeLimit = quoteN(1)
	period := quotePeriod("1", now.Add(-time.Hour), q)
	period.Grant.ValidUntil = now.Add(time.Nanosecond).Format(time.RFC3339Nano)
	p, e := CompilePerformanceQuotaPlan(quoteSelection(), []string{}, []PerformanceQuotaSnapshot{}, []PerformanceEntitlementPeriod{period}, now, PerformanceOriginPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	if p.FreeBasis == nil || p.ValidUntil == nil || !p.ValidUntil.Equal(now.Add(time.Nanosecond)) {
		t.Fatal("nanosecond rounded")
	}
	if p.Windows[1].EndsAt != time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC) {
		t.Fatal("calendar month became duration")
	}
	p, e = CompilePerformanceQuotaPlan(quoteSelection(), []string{}, []PerformanceQuotaSnapshot{}, []PerformanceEntitlementPeriod{period}, now.Add(time.Nanosecond), PerformanceOriginPolicy{})
	if e != nil || p.FreeBasis != nil {
		t.Fatal("exclusive expiry failed", e)
	}
}

func TestPerformanceQuotaReferencedRulesAndDetachedPlan(t *testing.T) {
	q := quoteRule("used")
	q.DailyHardLimit = quoteN(3)
	orphan := quoteRule("orphan")
	orphan.DailyHardLimit = quoteN(0)
	p, e := CompilePerformanceQuotaPlan(quoteSelection(), []string{"used"}, []PerformanceQuotaSnapshot{q, orphan}, []PerformanceEntitlementPeriod{}, quoteAt(), PerformanceOriginPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	*q.DailyHardLimit = 0
	if _, e = EvaluatePerformanceQuoteQuota(p, quoteUsage(p), 1); e != nil {
		t.Fatal("caller data mutated plan", e)
	}
	if len(p.Rules) != 1 || len(p.Windows) != 2 {
		t.Fatal("orphan dictionary rule applied")
	}
}

func TestPerformanceQuotaBoundedKeysAndAllSourceVariants(t *testing.T) {
	periods := []PerformanceEntitlementPeriod{}
	for i := 0; i < 8; i++ {
		rules := []PerformanceQuotaSnapshot{}
		for j := 0; j < 32; j++ {
			rules = append(rules, quoteRule(fmt.Sprintf("k_%d_%d", i, j)))
		}
		v := quotePeriod("1", quoteAt().Add(-time.Hour), rules...)
		v.GrantOperationID = fmt.Sprintf("de_operation_%026d", i+1)
		v.Grant.PeriodID = fmt.Sprintf("de_entitlement_period_%026d", i+1)
		periods = append(periods, v)
	}
	p, e := CompilePerformanceQuotaPlan(quoteSelection(), []string{}, []PerformanceQuotaSnapshot{}, periods, quoteAt(), PerformanceOriginPolicy{})
	if e != nil || len(p.Windows) != 512 {
		t.Fatalf("inclusive256keys %d %v", len(p.Windows), e)
	}
	extra := quotePeriod("9", quoteAt().Add(-time.Hour), quoteRule("key257"))
	periods = append(periods, extra)
	if _, e = CompilePerformanceQuotaPlan(quoteSelection(), []string{}, []PerformanceQuotaSnapshot{}, periods, quoteAt(), PerformanceOriginPolicy{}); !errors.Is(e, ErrPerformanceQuotaUnsupported) {
		t.Fatalf("257 keys not rejected whole: %v", e)
	}
	periods = []PerformanceEntitlementPeriod{}
	rules := []PerformanceQuotaSnapshot{}
	for j := 0; j < 32; j++ {
		rules = append(rules, quoteRule(fmt.Sprintf("r_%d", j)))
	}
	for i := 0; i < 128; i++ {
		v := quotePeriod("1", quoteAt().Add(-time.Hour), rules...)
		v.GrantOperationID = fmt.Sprintf("de_operation_%026d", i+1)
		v.Grant.PeriodID = fmt.Sprintf("de_entitlement_period_%026d", i+1)
		periods = append(periods, v)
	}
	keys := []string{}
	for _, q := range rules[:16] {
		keys = append(keys, q.Key)
	}
	p, e = CompilePerformanceQuotaPlan(quoteSelection(), keys, rules, periods, quoteAt(), PerformanceOriginPolicy{})
	if e != nil || p.VariantCount != 4112 || len(p.Windows) != 64 {
		t.Fatalf("4112 variants lost or wrong keys: %d %d %v", p.VariantCount, len(p.Windows), e)
	}
}

func TestPerformanceQuotaRejectsMalformedCalendarAndUsageConservation(t *testing.T) {
	q := quoteRule("x")
	p, e := CompilePerformanceQuotaPlan(quoteSelection(), []string{"x"}, []PerformanceQuotaSnapshot{q}, []PerformanceEntitlementPeriod{}, quoteAt(), PerformanceOriginPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	p.Windows[0].StartsAt = p.Windows[0].StartsAt.Add(time.Hour)
	if _, e = EvaluatePerformanceQuoteQuota(p, quoteUsage(p), 1); e == nil {
		t.Fatal("non-UTC-calendar window accepted")
	}
	p, _ = CompilePerformanceQuotaPlan(quoteSelection(), []string{"x"}, []PerformanceQuotaSnapshot{q}, []PerformanceEntitlementPeriod{}, quoteAt(), PerformanceOriginPolicy{})
	u := quoteUsage(p)
	u[0].FreeUsed = 1
	if _, e = EvaluatePerformanceQuoteQuota(p, u, 1); e == nil {
		t.Fatal("free use without underlying hard use accepted")
	}
}
func TestPerformanceQuotaCompiledSourceClosure(t *testing.T) {
	q := quoteRule("x")
	p, e := CompilePerformanceQuotaPlan(quoteSelection(), []string{"x"}, []PerformanceQuotaSnapshot{q}, []PerformanceEntitlementPeriod{}, quoteAt(), PerformanceOriginPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	p.Sources[0].Kind = "period"
	if _, e = EvaluatePerformanceQuoteQuota(p, quoteUsage(p), 1); e == nil {
		t.Fatal("missing historical grant/source identity accepted")
	}
}
