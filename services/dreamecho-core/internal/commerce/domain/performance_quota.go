package domain

import (
	"reflect"
	"sort"
	"time"
)

func quoteRuleValid(q PerformanceQuotaSnapshot) bool {
	if !performanceAccountKey.MatchString(q.Key) || !performanceAccountCapability(q.Capability) {
		return false
	}
	for _, v := range []*uint64{q.DailyHardLimit, q.MonthlyHardLimit, q.DailyFreeLimit, q.MonthlyFreeLimit} {
		if v != nil && *v > 1000000000 {
			return false
		}
	}
	switch q.Scope {
	case "account_capability":
		return q.ModeKey == nil && q.OfferKey == nil
	case "account_mode":
		return q.ModeKey != nil && validPerformanceMode(*q.ModeKey) && q.OfferKey == nil
	case "account_offer":
		return q.ModeKey == nil && q.OfferKey != nil && performanceAccountKey.MatchString(*q.OfferKey)
	}
	return false
}
func quoteRuleApplies(q PerformanceQuotaSnapshot, s PerformanceOfferSelection) bool {
	if q.Capability != s.Capability {
		return false
	}
	switch q.Scope {
	case "account_capability":
		return true
	case "account_mode":
		return s.ModeKey != nil && q.ModeKey != nil && *q.ModeKey == *s.ModeKey
	case "account_offer":
		return q.OfferKey != nil && *q.OfferKey == s.OfferKey
	}
	return false
}
func quoteDeclaredFree(q PerformanceQuotaSnapshot) bool {
	return q.DailyFreeLimit != nil || q.MonthlyFreeLimit != nil
}

// Compile preserves all source constraints while deduplicating only counter
// identities. Explicit time comes from the caller's authoritative DB clock.
func CompilePerformanceQuotaPlan(selection PerformanceOfferSelection, offerKeys []string, current []PerformanceQuotaSnapshot, periods []PerformanceEntitlementPeriod, at time.Time, origins PerformanceOriginPolicy) (PerformanceCompiledQuotaPlan, error) {
	p := PerformanceCompiledQuotaPlan{Rules: []PerformanceQuotaSnapshot{}, Sources: []PerformanceQuotaRuleSource{}, Windows: []PerformanceQuotaWindowKey{}}
	if at.IsZero() || !validPerformanceQuoteSelection(selection) || !performanceAccountUnique(offerKeys, 16, performanceAccountKey.MatchString) || current == nil || len(current) > 32 || periods == nil || len(periods) > 128 {
		return p, ErrPerformanceQuoteInvalid
	}
	definitions := map[string]PerformanceQuotaSnapshot{}
	for _, q := range current {
		if !quoteRuleValid(q) || definitions[q.Key].Key != "" {
			return p, ErrPerformanceQuoteInvalid
		}
		definitions[q.Key] = q
	}
	keys := map[string]bool{}
	var offerFree *PerformanceQuoteFreeBasis
	add := func(q PerformanceQuotaSnapshot, source PerformanceQuotaRuleSource) {
		source.RuleIndex = len(p.Rules)
		p.Sources = append(p.Sources, source)
		p.Rules = append(p.Rules, cloneQuoteRule(q))
		keys[q.Key] = true
	}
	for _, key := range offerKeys {
		q, ok := definitions[key]
		if !ok {
			return p, ErrPerformanceQuoteInvalid
		}
		p.VariantCount++
		if quoteRuleApplies(q, selection) {
			add(q, PerformanceQuotaRuleSource{Kind: "current_offer"})
			if offerFree == nil && quoteDeclaredFree(q) {
				offerFree = &PerformanceQuoteFreeBasis{Rule: cloneQuoteRule(q)}
			}
		}
	}
	seen := map[string]bool{}
	var chosenFrom time.Time
	for _, period := range periods {
		g := period.Grant
		if !performanceAccountValidID(period.GrantOperationID, "operation") || !performanceAccountValidID(g.PeriodID, "entitlement_period") || seen[g.PeriodID] || g.Kind != "grant" || g.Benefits == nil || ValidatePerformanceBenefitSnapshot(*g.Benefits) != nil {
			return p, ErrPerformanceQuoteInvalid
		}
		seen[g.PeriodID] = true
		from, e := ParsePerformanceTimestamp(g.ValidFrom)
		if e != nil {
			return p, ErrPerformanceQuoteInvalid
		}
		until, e := ParsePerformanceTimestamp(g.ValidUntil)
		if e != nil || !until.After(from) {
			return p, ErrPerformanceQuoteInvalid
		}
		p.VariantCount += len(g.Benefits.Subscription.QuotaPolicyKeys)
		if p.VariantCount > MaxPerformanceQuoteVariants {
			return p, ErrPerformanceQuotaUnsupported
		}
		if !RetailEntitlementOriginValid(g) {
			return p, ErrPerformanceQuoteInvalid
		}
		if period.Revocation != nil {
			r := period.Revocation
			if r.Kind != "revoke" || r.PeriodID != g.PeriodID {
				return p, ErrPerformanceQuoteInvalid
			}
			when, e := ParsePerformanceTimestamp(r.EffectiveAt)
			if e != nil {
				return p, ErrPerformanceQuoteInvalid
			}
			if !at.Before(when) {
				continue
			}
		}
		if at.Before(from) || !at.Before(until) || (g.Origin == "development_fixture" && !origins.AllowDevelopmentFixtureBenefits) {
			continue
		}
		var free *PerformanceQuoteFreeBasis
		for _, q := range g.Benefits.QuotaPolicies {
			if !quoteRuleApplies(q, selection) {
				continue
			}
			ref := g.Benefits.SourcePolicy
			add(q, PerformanceQuotaRuleSource{Kind: "period", PeriodID: g.PeriodID, GrantOperationID: period.GrantOperationID, SourcePolicy: &ref})
			if p.ValidUntil == nil || until.Before(*p.ValidUntil) {
				v := until
				p.ValidUntil = &v
			}
			if free == nil && quoteDeclaredFree(q) {
				free = &PerformanceQuoteFreeBasis{PeriodID: g.PeriodID, GrantOperationID: period.GrantOperationID, Rule: cloneQuoteRule(q)}
			}
		}
		if free != nil && (p.FreeBasis == nil || from.After(chosenFrom) || (from.Equal(chosenFrom) && g.PeriodID < p.FreeBasis.PeriodID)) {
			p.FreeBasis = free
			chosenFrom = from
		}
	}
	if len(keys) > MaxPerformanceQuoteKeys {
		return p, ErrPerformanceQuotaUnsupported
	}
	if p.FreeBasis == nil {
		p.FreeBasis = offerFree
	}
	ordered := make([]string, 0, len(keys))
	for key := range keys {
		ordered = append(ordered, key)
	}
	sort.Strings(ordered)
	at = at.UTC()
	day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, key := range ordered {
		p.Windows = append(p.Windows, PerformanceQuotaWindowKey{key, "day", day, day.AddDate(0, 0, 1)}, PerformanceQuotaWindowKey{key, "month", month, month.AddDate(0, 1, 0)})
	}
	return p, nil
}

func EvaluatePerformanceQuoteQuota(p PerformanceCompiledQuotaPlan, usage []PerformanceQuotaUsage, base CreditUnits) (PerformanceQuotaDecision, error) {
	d := PerformanceQuotaDecision{ChargeKind: "diamonds", ChargeUnits: base}
	if base.Validate() != nil || p.Rules == nil || p.Sources == nil || len(p.Sources) != len(p.Rules) || p.VariantCount < len(p.Rules) || p.VariantCount > MaxPerformanceQuoteVariants || p.Windows == nil || len(p.Windows) > 512 || len(p.Windows)%2 != 0 || len(usage) != len(p.Windows) || usage == nil {
		return d, ErrPerformanceQuoteInvalid
	}
	for i, source := range p.Sources {
		if source.RuleIndex != i {
			return d, ErrPerformanceQuoteInvalid
		}
		switch source.Kind {
		case "current_offer":
			if source.PeriodID != "" || source.GrantOperationID != "" || source.SourcePolicy != nil {
				return d, ErrPerformanceQuoteInvalid
			}
		case "period":
			if !performanceAccountValidID(source.PeriodID, "entitlement_period") || !performanceAccountValidID(source.GrantOperationID, "operation") || source.SourcePolicy == nil || !performanceAccountValidID(source.SourcePolicy.PolicyID, "policy") || source.SourcePolicy.Revision == 0 || source.SourcePolicy.Revision > MaxPerformanceAccountCounter || !performanceAccountHash.MatchString(source.SourcePolicy.ContentHash) {
				return d, ErrPerformanceQuoteInvalid
			}
		default:
			return d, ErrPerformanceQuoteInvalid
		}
	}
	counts := map[PerformanceQuotaWindowKey]PerformanceQuotaUsage{}
	for _, u := range usage {
		if _, ok := counts[u.Window]; ok {
			return d, ErrPerformanceQuoteInvalid
		}
		if u.HardUsed > MaxPerformanceAccountCounter || u.HardReserved > MaxPerformanceAccountCounter-u.HardUsed || u.FreeUsed > MaxPerformanceAccountCounter || u.FreeReserved > MaxPerformanceAccountCounter-u.FreeUsed || u.FreeUsed > u.HardUsed || u.FreeReserved > u.HardReserved {
			return d, ErrPerformanceQuoteInvalid
		}
		counts[u.Window] = u
	}
	windows := map[string][2]PerformanceQuotaUsage{}
	for i, w := range p.Windows {
		if !performanceAccountKey.MatchString(w.LogicalKey) || w.StartsAt.IsZero() || w.StartsAt.Location() != time.UTC || (i%2 == 0 && w.Kind != "day") || (i%2 == 1 && w.Kind != "month") {
			return d, ErrPerformanceQuoteInvalid
		}
		start := time.Date(w.StartsAt.Year(), w.StartsAt.Month(), w.StartsAt.Day(), 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 0, 1)
		if w.Kind == "month" {
			start = time.Date(w.StartsAt.Year(), w.StartsAt.Month(), 1, 0, 0, 0, 0, time.UTC)
			end = start.AddDate(0, 1, 0)
		}
		if !w.StartsAt.Equal(start) || !w.EndsAt.Equal(end) || (i%2 == 1 && p.Windows[i-1].LogicalKey != w.LogicalKey) || (i%2 == 0 && i > 0 && p.Windows[i-2].LogicalKey >= w.LogicalKey) {
			return d, ErrPerformanceQuoteInvalid
		}
		u, ok := counts[w]
		if !ok {
			return d, ErrPerformanceQuoteInvalid
		}
		v := windows[w.LogicalKey]
		v[i%2] = u
		windows[w.LogicalKey] = v
	}
	remaining := func(limit *uint64, used, held uint64) *uint64 {
		if limit == nil {
			return nil
		}
		n := uint64(0)
		if *limit > used+held {
			n = *limit - used - held
		}
		return &n
	}
	ruleKeys := map[string]bool{}
	for _, q := range p.Rules {
		if !quoteRuleValid(q) {
			return d, ErrPerformanceQuoteInvalid
		}
		ruleKeys[q.Key] = true
		v, ok := windows[q.Key]
		if !ok {
			return d, ErrPerformanceQuoteInvalid
		}
		for i, limit := range []*uint64{q.DailyHardLimit, q.MonthlyHardLimit} {
			r := remaining(limit, v[i].HardUsed, v[i].HardReserved)
			if r != nil && (d.HardRemaining[i] == nil || *r < *d.HardRemaining[i]) {
				d.HardRemaining[i] = r
			}
			if r != nil && *r == 0 {
				return d, ErrPerformanceQuotaExhausted
			}
		}
	}
	if len(ruleKeys) != len(windows) {
		return d, ErrPerformanceQuoteInvalid
	}
	if base == 0 {
		d.ChargeKind = "retail_zero"
		return d, nil
	}
	if p.FreeBasis != nil {
		q := p.FreeBasis.Rule
		v, ok := windows[q.Key]
		if !ok || !quoteRuleValid(q) || !quoteDeclaredFree(q) {
			return d, ErrPerformanceQuoteInvalid
		}
		found := false
		for i, rule := range p.Rules {
			source := p.Sources[i]
			if reflect.DeepEqual(rule, q) && source.PeriodID == p.FreeBasis.PeriodID && source.GrantOperationID == p.FreeBasis.GrantOperationID {
				found = true
				break
			}
		}
		if !found {
			return d, ErrPerformanceQuoteInvalid
		}
		free := true
		for i, limit := range []*uint64{q.DailyFreeLimit, q.MonthlyFreeLimit} {
			r := remaining(limit, v[i].FreeUsed, v[i].FreeReserved)
			d.FreeRemaining[i] = r
			if r != nil && *r == 0 {
				free = false
			}
		}
		if free {
			d.ChargeKind = "free_allowance"
			d.ChargeUnits = 0
		}
	}
	return d, nil
}
