package domain

import (
	"errors"
	"testing"
	"time"
)

func TestPerformanceAccountHistoricalPreferenceShapeKeepsLiteralStaleSelections(t *testing.T) {
	mode := "soul_mate"
	d := PerformancePreferenceDefinition{SchemaVersion: "1", SelectedModeKey: &mode, OfferSelections: []PerformanceOfferSelection{{Capability: "chat_text", ModeKey: &mode, OfferKey: "removed_offer"}, {Capability: "story_image", OfferKey: "hidden_image"}}}
	if err := ValidatePerformancePreferenceShape(d); err != nil {
		t.Fatal(err)
	}
	d.OfferSelections[0], d.OfferSelections[1] = d.OfferSelections[1], d.OfferSelections[0]
	if !errors.Is(ValidatePerformancePreferenceShape(d), ErrPerformanceAccountInvalid) {
		t.Fatal("out-of-order definition admitted")
	}
}

func TestPerformanceAccountGrantWindowsUseExplicitAuthoritativeClock(t *testing.T) {
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for _, seconds := range []int{-300, 0, 300} {
		from := now.Add(time.Duration(seconds) * time.Second)
		if err := ValidatePerformanceGrantWindow(from, from.Add(time.Hour), now); err != nil {
			t.Fatal(err)
		}
	}
	if !errors.Is(ValidatePerformanceGrantWindow(now.Add(-301*time.Second), now.Add(time.Hour), now), ErrPerformanceAccountInvalid) {
		t.Fatal("backdated grant admitted")
	}
}

func TestPerformanceAccountActorAllowsZeroEpochButRequiresCurrentAuthorization(t *testing.T) {
	a := PerformanceActor{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_11111111111111111111111111", Region: "local", RequiredRole: "PLAYER", AuthorizationVersion: 1}
	if err := ValidatePerformanceActor(a); err != nil {
		t.Fatal(err)
	}
	a.AuthorizationVersion = 0
	if ValidatePerformanceActor(a) == nil {
		t.Fatal("zero auth version admitted")
	}
}

func accountDomainPeriod(id, origin, mode string, from, until time.Time) PerformanceEntitlementPeriod {
	b := PerformanceBenefitSnapshot{SchemaVersion: "1", Subscription: PerformanceSubscriptionSnapshot{Key: "monthly", GrantedModeKeys: []string{mode}}}
	return PerformanceEntitlementPeriod{GrantOperationID: id, Grant: AccountEntitlementEvent{Kind: "grant", PeriodID: id, TargetPrincipalID: "owner", OwnerScopeHash: "scope", Origin: origin, ValidFrom: from.Format(time.RFC3339Nano), ValidUntil: until.Format(time.RFC3339Nano), Benefits: &b}}
}
func TestPerformanceAccountReductionUsesHalfOpenPeriodsAndCurrentOriginGate(t *testing.T) {
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	rows := PerformanceAccountRows{TargetPrincipalID: "owner", OwnerScopeHash: "scope", Periods: []PerformanceEntitlementPeriod{accountDomainPeriod("fixture", "development_fixture", "soul_mate", now.Add(-time.Hour), now.Add(time.Hour)), accountDomainPeriod("scheduled", "operations_grant", "deep_story", now.Add(time.Minute), now.Add(2*time.Hour)), accountDomainPeriod("expired", "operations_grant", "quick_chat", now.Add(-time.Hour), now)}}
	r, e := ReducePerformanceAccount(rows, now, PerformanceOriginPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Periods) != 2 || len(r.GrantedModeKeys) != 0 || len(r.OriginUnavailableModeKeys) != 1 || r.OriginUnavailableModeKeys[0] != "soul_mate" || r.Periods[0].State != "active" || r.Periods[0].BenefitsAvailable || r.NextTransitionAt == nil || !r.NextTransitionAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("reduction %+v", r)
	}
	rows.Periods = append(rows.Periods, accountDomainPeriod("allowed", "operations_grant", "soul_mate", now, now.Add(time.Hour)))
	r, e = ReducePerformanceAccount(rows, now, PerformanceOriginPolicy{})
	if e != nil || len(r.GrantedModeKeys) != 1 || len(r.OriginUnavailableModeKeys) != 0 {
		t.Fatal("overlap did not allow independent grant")
	}
	if rows.Control.EntitlementRevision != 0 {
		t.Fatal("read mutated revision")
	}
}
func TestPerformanceAccountCloneDetachesNullableZeroAndLiteralPreferences(t *testing.T) {
	zero := uint64(0)
	m := "deep_story"
	p := PerformancePreferenceDefinition{SchemaVersion: "1", SelectedModeKey: &m, OfferSelections: []PerformanceOfferSelection{{Capability: "chat_text", ModeKey: &m, OfferKey: "removed"}}}
	copy := ClonePerformancePreferences(p)
	*copy.SelectedModeKey = "quick_chat"
	copy.OfferSelections[0].OfferKey = "new"
	if *p.SelectedModeKey != "deep_story" || p.OfferSelections[0].OfferKey != "removed" {
		t.Fatal("preference alias")
	}
	b := PerformanceBenefitSnapshot{Subscription: PerformanceSubscriptionSnapshot{GrantedModeKeys: []string{"deep_story"}, QuotaPolicyKeys: []string{"limit"}}, QuotaPolicies: []PerformanceQuotaSnapshot{{Key: "limit", DailyFreeLimit: &zero}}}
	bc := ClonePerformanceBenefits(b)
	*bc.QuotaPolicies[0].DailyFreeLimit = 1
	bc.Subscription.GrantedModeKeys[0] = "quick_chat"
	if *b.QuotaPolicies[0].DailyFreeLimit != 0 || b.Subscription.GrantedModeKeys[0] != "deep_story" {
		t.Fatal("benefit alias")
	}
}

func TestPerformanceAccountBenefitsValidateDetachedQuotaOrderAndExplicitZero(t *testing.T) {
	zero := uint64(0)
	b := PerformanceBenefitSnapshot{SchemaVersion: "1", SourcePolicy: PerformancePolicyReference{PolicyID: "de_policy_00000000000000000000000000", Revision: 1, ContentHash: "sha256:0000000000000000000000000000000000000000000000000000000000000000"}, Subscription: PerformanceSubscriptionSnapshot{Key: "monthly", Label: PerformanceLabel{EN: "Monthly 🌌", ZH: "月度 🌌"}, Enabled: true, GrantedModeKeys: []string{"deep_story"}, QuotaPolicyKeys: []string{"limits"}, Price: PerformanceSubscriptionPrice{Currency: "USD", MinorUnits: "999999999999999999", BillingInterval: "month"}}, QuotaPolicies: []PerformanceQuotaSnapshot{{Key: "limits", Capability: "ugc_text", Scope: "account_capability", DailyFreeLimit: &zero}}}
	if e := ValidatePerformanceBenefitSnapshot(b); e != nil {
		t.Fatal(e)
	}
	b.QuotaPolicies[0].Key = "other"
	if ValidatePerformanceBenefitSnapshot(b) == nil {
		t.Fatal("quota order not bound")
	}
	b.QuotaPolicies[0].Key = "limits"
	b.Subscription.GrantedModeKeys = append(b.Subscription.GrantedModeKeys, "deep_story")
	if ValidatePerformanceBenefitSnapshot(b) == nil {
		t.Fatal("duplicate benefits mode admitted")
	}
}
