package domain

import (
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var performanceAccountKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var performanceAccountID = regexp.MustCompile(`^de_(tenant|principal)_[0-9a-hjkmnp-tv-z]{26}$`)
var performanceAccountHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var performanceAccountTime = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)

func PerformanceModeKeys() []string { return []string{"quick_chat", "deep_story", "soul_mate"} }
func PerformancePreferenceSlots() []PerformanceOfferSelection {
	out := make([]PerformanceOfferSelection, 0, 13)
	for _, m := range PerformanceModeKeys() {
		for _, c := range []string{"chat_text", "chat_tts"} {
			mode := m
			out = append(out, PerformanceOfferSelection{Capability: c, ModeKey: &mode})
		}
	}
	for _, c := range []string{"story_image", "story_video", "ugc_text", "ugc_tags", "ugc_image", "ugc_video", "voice_clone"} {
		out = append(out, PerformanceOfferSelection{Capability: c})
	}
	return out
}
func validPerformanceMode(s string) bool {
	for _, m := range PerformanceModeKeys() {
		if s == m {
			return true
		}
	}
	return false
}
func ValidatePerformancePreferenceShape(d PerformancePreferenceDefinition) error {
	if d.SchemaVersion != "1" || d.OfferSelections == nil || len(d.OfferSelections) > 13 || (d.SelectedModeKey != nil && !validPerformanceMode(*d.SelectedModeKey)) {
		return ErrPerformanceAccountInvalid
	}
	prior := -1
	for _, v := range d.OfferSelections {
		if !performanceAccountKey.MatchString(v.OfferKey) {
			return ErrPerformanceAccountInvalid
		}
		found := -1
		for i, s := range PerformancePreferenceSlots() {
			if v.Capability == s.Capability && ((v.ModeKey == nil && s.ModeKey == nil) || (v.ModeKey != nil && s.ModeKey != nil && *v.ModeKey == *s.ModeKey)) {
				found = i
				break
			}
		}
		if found <= prior {
			return ErrPerformanceAccountInvalid
		}
		prior = found
	}
	return nil
}
func ParsePerformanceTimestamp(s string) (time.Time, error) {
	if !performanceAccountTime.MatchString(s) {
		return time.Time{}, ErrPerformanceAccountInvalid
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, ErrPerformanceAccountInvalid
	}
	return t, nil
}
func ValidatePerformanceGrantWindow(from, until, now time.Time) error {
	if from.IsZero() || until.IsZero() || now.IsZero() || from.Before(now.Add(-300*time.Second)) || from.After(now.Add(366*24*time.Hour)) || !until.After(from) || until.After(from.Add(366*24*time.Hour)) {
		return ErrPerformanceAccountInvalid
	}
	return nil
}
func ValidatePerformanceActor(a PerformanceActor) error {
	if !performanceAccountValidID(a.TenantID, "tenant") || !performanceAccountValidID(a.PrincipalID, "principal") || !performanceAccountText(a.Region, 64, false) || (a.RequiredRole != "PLAYER" && a.RequiredRole != "OPERATOR") || a.AuthorizationVersion == 0 || a.SessionEpoch > MaxPerformanceAccountCounter || a.AuthorizationVersion > MaxPerformanceAccountCounter {
		return ErrPerformanceAccountInvalid
	}
	return nil
}
func ClonePerformancePreferences(d PerformancePreferenceDefinition) PerformancePreferenceDefinition {
	d.SelectedModeKey = cloneAccountPointer(d.SelectedModeKey)
	d.OfferSelections = append([]PerformanceOfferSelection{}, d.OfferSelections...)
	for i := range d.OfferSelections {
		d.OfferSelections[i].ModeKey = cloneAccountPointer(d.OfferSelections[i].ModeKey)
	}
	return d
}
func cloneAccountPointer[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
func performanceAccountText(v string, max int, nonblank bool) bool {
	if !utf8.ValidString(v) || utf8.RuneCountInString(v) < 1 || utf8.RuneCountInString(v) > max {
		return false
	}
	blank := true
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return false
		}
		if !unicode.IsSpace(r) {
			blank = false
		}
	}
	return !nonblank || !blank
}
func performanceAccountUnique(v []string, max int, valid func(string) bool) bool {
	if v == nil || len(v) > max {
		return false
	}
	seen := map[string]bool{}
	for _, s := range v {
		if seen[s] || !valid(s) {
			return false
		}
		seen[s] = true
	}
	return true
}
func performanceAccountValidID(v, kind string) bool {
	prefix := "de_" + kind + "_"
	return len(v) == len(prefix)+26 && strings.HasPrefix(v, prefix) && regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`).MatchString(v[len(prefix):])
}
func ValidatePerformanceBenefitSnapshot(b PerformanceBenefitSnapshot) error {
	s := b.Subscription
	price := s.Price
	if b.SchemaVersion != "1" || !performanceAccountValidID(b.SourcePolicy.PolicyID, "policy") || b.SourcePolicy.Revision < 1 || b.SourcePolicy.Revision > MaxPerformanceAccountCounter || !performanceAccountHash.MatchString(b.SourcePolicy.ContentHash) || !s.Enabled || !performanceAccountKey.MatchString(s.Key) || !performanceAccountText(s.Label.EN, 120, true) || !performanceAccountText(s.Label.ZH, 120, true) || !performanceAccountUnique(s.GrantedModeKeys, 3, validPerformanceMode) || len(s.GrantedModeKeys) == 0 || !performanceAccountUnique(s.QuotaPolicyKeys, 32, performanceAccountKey.MatchString) || b.QuotaPolicies == nil || len(b.QuotaPolicies) != len(s.QuotaPolicyKeys) || !regexp.MustCompile(`^[A-Z]{3}$`).MatchString(price.Currency) || !regexp.MustCompile(`^(0|[1-9][0-9]{0,17})$`).MatchString(price.MinorUnits) || price.BillingInterval != "month" {
		return ErrPerformanceAccountInvalid
	}
	for i, q := range b.QuotaPolicies {
		if q.Key != s.QuotaPolicyKeys[i] || !performanceAccountCapability(q.Capability) {
			return ErrPerformanceAccountInvalid
		}
		for _, n := range []*uint64{q.DailyHardLimit, q.MonthlyHardLimit, q.DailyFreeLimit, q.MonthlyFreeLimit} {
			if n != nil && *n > 1000000000 {
				return ErrPerformanceAccountInvalid
			}
		}
		switch q.Scope {
		case "account_capability":
			if q.ModeKey != nil || q.OfferKey != nil {
				return ErrPerformanceAccountInvalid
			}
		case "account_mode":
			if q.ModeKey == nil || !validPerformanceMode(*q.ModeKey) || q.OfferKey != nil {
				return ErrPerformanceAccountInvalid
			}
		case "account_offer":
			if q.ModeKey != nil || q.OfferKey == nil || !performanceAccountKey.MatchString(*q.OfferKey) {
				return ErrPerformanceAccountInvalid
			}
		default:
			return ErrPerformanceAccountInvalid
		}
	}
	return nil
}
func performanceAccountCapability(c string) bool {
	for _, s := range []string{"chat_text", "chat_tts", "story_image", "story_video", "ugc_text", "ugc_tags", "ugc_image", "ugc_video", "voice_clone", "director_text", "memory_extract", "memory_consolidate", "embedding", "moderation"} {
		if c == s {
			return true
		}
	}
	return false
}
func ClonePerformanceBenefits(b PerformanceBenefitSnapshot) PerformanceBenefitSnapshot {
	b.Subscription.GrantedModeKeys = append([]string{}, b.Subscription.GrantedModeKeys...)
	b.Subscription.QuotaPolicyKeys = append([]string{}, b.Subscription.QuotaPolicyKeys...)
	b.QuotaPolicies = append([]PerformanceQuotaSnapshot{}, b.QuotaPolicies...)
	for i := range b.QuotaPolicies {
		q := &b.QuotaPolicies[i]
		q.ModeKey = cloneAccountPointer(q.ModeKey)
		q.OfferKey = cloneAccountPointer(q.OfferKey)
		q.DailyHardLimit = cloneAccountPointer(q.DailyHardLimit)
		q.MonthlyHardLimit = cloneAccountPointer(q.MonthlyHardLimit)
		q.DailyFreeLimit = cloneAccountPointer(q.DailyFreeLimit)
		q.MonthlyFreeLimit = cloneAccountPointer(q.MonthlyFreeLimit)
	}
	return b
}

// ReducePerformanceAccount only interprets detached immutable journal rows. It
// neither consults a clock nor increments a revision on passive expiry.
func ReducePerformanceAccount(rows PerformanceAccountRows, now time.Time, origin PerformanceOriginPolicy) (PerformanceAccountInputs, error) {
	out := PerformanceAccountInputs{TargetPrincipalID: rows.TargetPrincipalID, OwnerScopeHash: rows.OwnerScopeHash, EntitlementRevision: rows.Control.EntitlementRevision, EvaluatedAt: now.UTC(), Periods: []CurrentPerformanceEntitlementPeriod{}, GrantedModeKeys: []string{}, OriginUnavailableModeKeys: []string{}}
	if now.IsZero() || len(rows.Periods) > 128 || rows.Control.EntitlementRevision > MaxPerformanceAccountCounter || rows.Control.PreferenceRevision > MaxPerformanceAccountCounter {
		return out, ErrPerformanceAccountInvalid
	}
	if rows.Preferences != nil {
		out.Preferences = *rows.Preferences
		out.Preferences.Definition = ClonePerformancePreferences(rows.Preferences.Definition)
		out.Preferences.Metadata.UpdatedAt = cloneAccountPointer(rows.Preferences.Metadata.UpdatedAt)
	}
	allowed := map[string]bool{}
	blocked := map[string]bool{}
	seen := map[string]bool{}
	transition := func(t time.Time) {
		if t.After(now) && (out.NextTransitionAt == nil || t.Before(*out.NextTransitionAt)) {
			v := t
			out.NextTransitionAt = &v
		}
	}
	for _, p := range rows.Periods {
		g := p.Grant
		if seen[g.PeriodID] || g.Kind != "grant" || g.Benefits == nil || g.TargetPrincipalID != rows.TargetPrincipalID || g.OwnerScopeHash != rows.OwnerScopeHash {
			return out, ErrPerformanceAccountInvalid
		}
		seen[g.PeriodID] = true
		from, e := ParsePerformanceTimestamp(g.ValidFrom)
		if e != nil {
			return out, e
		}
		until, e := ParsePerformanceTimestamp(g.ValidUntil)
		if e != nil || !until.After(from) {
			return out, ErrPerformanceAccountInvalid
		}
		if !RetailEntitlementOriginValid(g) {
			return out, ErrPerformanceAccountInvalid
		}
		if p.Revocation != nil || !until.After(now) {
			continue
		}
		active := !from.After(now)
		originAllowed := g.Origin == "operations_grant" || RetailPaidOriginValid(g) || (g.Origin == "development_fixture" && origin.AllowDevelopmentFixtureBenefits)
		state := "scheduled"
		if active {
			state = "active"
		}
		modes := append([]string{}, g.Benefits.Subscription.GrantedModeKeys...)
		for _, m := range modes {
			if !validPerformanceMode(m) {
				return out, ErrPerformanceAccountInvalid
			}
			if active {
				if originAllowed {
					allowed[m] = true
				} else {
					blocked[m] = true
				}
			}
		}
		out.Periods = append(out.Periods, CurrentPerformanceEntitlementPeriod{PeriodID: g.PeriodID, SubscriptionOfferKey: g.Benefits.Subscription.Key, Label: g.Benefits.Subscription.Label, Origin: g.Origin, ValidFrom: g.ValidFrom, ValidUntil: g.ValidUntil, State: state, GrantedModeKeys: modes, BenefitsAvailable: active && originAllowed})
		transition(from)
		transition(until)
	}
	sort.Slice(out.Periods, func(i, j int) bool {
		a, _ := ParsePerformanceTimestamp(out.Periods[i].ValidFrom)
		b, _ := ParsePerformanceTimestamp(out.Periods[j].ValidFrom)
		if a.Equal(b) {
			return out.Periods[i].PeriodID < out.Periods[j].PeriodID
		}
		return a.Before(b)
	})
	for _, m := range PerformanceModeKeys() {
		if allowed[m] {
			out.GrantedModeKeys = append(out.GrantedModeKeys, m)
		} else if blocked[m] {
			out.OriginUnavailableModeKeys = append(out.OriginUnavailableModeKeys, m)
		}
	}
	return out, nil
}
