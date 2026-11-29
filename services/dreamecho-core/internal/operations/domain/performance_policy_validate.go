package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"unicode"
	"unicode/utf8"
)

var performanceKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var performanceUnitsPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,17})$`)
var performanceCurrencyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,15}$`)
var performancePriceCurrencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func validPerformanceCapability(c PerformanceCapabilityKey) bool {
	switch c {
	case PerformanceChatText, PerformanceChatTTS, PerformanceStoryImage, PerformanceStoryVideo, PerformanceUGCText, PerformanceUGCTags, PerformanceUGCImage, PerformanceUGCVideo, PerformanceVoiceClone, PerformanceDirectorText, PerformanceMemoryExtract, PerformanceMemoryConsolidate, PerformanceEmbedding, PerformanceModeration:
		return true
	}
	return false
}
func validExperienceMode(m ExperienceModeKey) bool {
	return m == ExperienceQuickChat || m == ExperienceDeepStory || m == ExperienceSoulMate
}
func performanceText(s string, min, max int, nonblank bool) bool {
	if !utf8.ValidString(s) {
		return false
	}
	n := utf8.RuneCountInString(s)
	if n < min || n > max {
		return false
	}
	onlySpace := true
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
		if !unicode.IsSpace(r) {
			onlySpace = false
		}
	}
	return !nonblank || !onlySpace
}
func validPerformanceLabel(l PerformanceLabelV1) bool {
	return performanceText(l.EN, 1, 120, true) && performanceText(l.ZH, 1, 120, true)
}
func performanceInvalid(path string) error {
	return fmt.Errorf("%w: %s", ErrPerformancePolicyInvalid, path)
}
func performanceBetween(n, min, max uint64) bool { return n >= min && n <= max }
func performanceKeys[T ~string](values []T, max int, valid func(T) bool) bool {
	if values == nil || len(values) > max {
		return false
	}
	seen := map[T]bool{}
	for _, v := range values {
		if !valid(v) || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}
func performancePlainKey(s string) bool { return performanceKeyPattern.MatchString(s) }
func performanceContains[T comparable](items []T, v T) bool {
	for _, item := range items {
		if item == v {
			return true
		}
	}
	return false
}
func validPerformanceRoute(r PerformanceRouteV1) bool {
	return performancePlainKey(r.Key) && validPerformanceCapability(r.Capability) && performancePlainKey(r.PrimaryModelKey) && performanceKeys(r.BackupModelKeys, 2, performancePlainKey) && !performanceContains(r.BackupModelKeys, r.PrimaryModelKey) && performanceBetween(r.KnownFailureMaxAttempts, 1, 2) && performanceBetween(r.FailureThreshold, 1, 10) && performanceBetween(r.FailureWindowSeconds, 1, 3600) && performanceBetween(r.CooldownSeconds, 1, 3600) && performanceBetween(r.HalfOpenLeaseSeconds, 1, 120) && r.RetryBackoffMs <= 30000 && performanceBetween(r.OperationDeadlineMs, 1000, 300000)
}
func validPerformanceQuota(q PerformanceQuotaPolicyV1) bool {
	if !performancePlainKey(q.Key) || !validPerformanceCapability(q.Capability) {
		return false
	}
	for _, limit := range []*uint64{q.DailyHardLimit, q.MonthlyHardLimit, q.DailyFreeLimit, q.MonthlyFreeLimit} {
		if limit != nil && *limit > 1000000000 {
			return false
		}
	}
	switch q.Scope {
	case "account_capability":
		return q.ModeKey == nil && q.OfferKey == nil
	case "account_mode":
		return q.ModeKey != nil && validExperienceMode(*q.ModeKey) && q.OfferKey == nil
	case "account_offer":
		return q.ModeKey == nil && q.OfferKey != nil && performancePlainKey(*q.OfferKey)
	}
	return false
}

// Typed semantic admission. Wire decoding must independently enforce closed
// objects and required presence; this function never invents omitted defaults.
func ValidatePerformancePolicyDefinitionV1(d PerformancePolicyDefinitionV1) error {
	if d.SchemaVersion != "1" || d.Models == nil || d.Routes == nil || d.Offers == nil || d.Modes == nil || d.Subscriptions == nil || d.QuotaPolicies == nil || len(d.Models) > 128 || len(d.Routes) > 128 || len(d.Offers) > 128 || len(d.Modes) != 3 || len(d.Subscriptions) > 32 || len(d.QuotaPolicies) > 128 {
		return performanceInvalid("definition")
	}
	if d.QuotaCalendar.Timezone != "UTC" || d.QuotaCalendar.MonthKind != "calendar" || d.QuotaCalendar.CounterSettlement != "committed_success" {
		return performanceInvalid("quotaCalendar")
	}
	models := map[string]PerformanceModelV1{}
	routes := map[string]PerformanceRouteV1{}
	offers := map[string]PerformanceOfferV1{}
	modes := map[ExperienceModeKey]ExperienceModeV1{}
	quotas := map[string]PerformanceQuotaPolicyV1{}
	for i, m := range d.Models {
		if !performancePlainKey(m.Key) || !validPerformanceCapability(m.Capability) || !validPerformanceLabel(m.Label) || !performancePlainKey(m.ProviderProfileKey) || !performanceText(m.ProviderModelKey, 1, 256, false) || !performanceUnitsPattern.MatchString(m.ProviderCostUpperBound) || !performanceCurrencyPattern.MatchString(m.ProviderCostCurrency) || m.MaxInputTokens > 65536 || m.MaxOutputTokens > 32768 || !performanceBetween(m.RequestTimeoutMs, 1000, 120000) {
			return performanceInvalid(fmt.Sprintf("models/%d", i))
		}
		if _, ok := models[m.Key]; ok {
			return performanceInvalid("models/duplicate_key")
		}
		models[m.Key] = m
	}
	for i, r := range d.Routes {
		if !validPerformanceRoute(r) {
			return performanceInvalid(fmt.Sprintf("routes/%d", i))
		}
		if _, ok := routes[r.Key]; ok {
			return performanceInvalid("routes/duplicate_key")
		}
		primary, ok := models[r.PrimaryModelKey]
		if !ok || primary.Capability != r.Capability {
			return performanceInvalid("routes/primaryModelKey")
		}
		for _, key := range r.BackupModelKeys {
			m, ok := models[key]
			if !ok || m.Capability != r.Capability || m.ProviderCostCurrency != primary.ProviderCostCurrency {
				return performanceInvalid("routes/backupModelKeys")
			}
		}
		routes[r.Key] = r
	}
	for i, q := range d.QuotaPolicies {
		if !validPerformanceQuota(q) {
			return performanceInvalid(fmt.Sprintf("quotaPolicies/%d", i))
		}
		if _, ok := quotas[q.Key]; ok {
			return performanceInvalid("quotaPolicies/duplicate_key")
		}
		quotas[q.Key] = q
	}
	for i, o := range d.Offers {
		if !performancePlainKey(o.Key) || !validPerformanceCapability(o.Capability) || !validPerformanceLabel(o.Label) || !performancePlainKey(o.RouteKey) || !performanceUnitsPattern.MatchString(o.FixedDiamondUnits) || !performanceKeys(o.RequiredModeKeys, 3, validExperienceMode) || !performanceKeys(o.QuotaPolicyKeys, 16, performancePlainKey) {
			return performanceInvalid(fmt.Sprintf("offers/%d", i))
		}
		if _, ok := offers[o.Key]; ok {
			return performanceInvalid("offers/duplicate_key")
		}
		route, ok := routes[o.RouteKey]
		if !ok || route.Capability != o.Capability {
			return performanceInvalid("offers/routeKey")
		}
		for _, key := range o.QuotaPolicyKeys {
			q, ok := quotas[key]
			if !ok || q.Capability != o.Capability {
				return performanceInvalid("offers/quotaPolicyKeys")
			}
		}
		offers[o.Key] = o
	}
	for i, m := range d.Modes {
		if !validExperienceMode(m.Key) || !validPerformanceLabel(m.Label) || !performanceKeys(m.TextOfferKeys, 16, performancePlainKey) || !performanceKeys(m.TtsOfferKeys, 16, performancePlainKey) {
			return performanceInvalid(fmt.Sprintf("modes/%d", i))
		}
		if _, ok := modes[m.Key]; ok {
			return performanceInvalid("modes/duplicate_key")
		}
		for _, list := range []struct {
			keys []string
			cap  PerformanceCapabilityKey
		}{{m.TextOfferKeys, PerformanceChatText}, {m.TtsOfferKeys, PerformanceChatTTS}} {
			for _, key := range list.keys {
				o, ok := offers[key]
				if !ok || o.Capability != list.cap {
					return performanceInvalid("modes/offerKeys")
				}
			}
		}
		for _, pair := range []struct {
			key  *string
			list []string
		}{{m.DefaultTextOfferKey, m.TextOfferKeys}, {m.DefaultTtsOfferKey, m.TtsOfferKeys}} {
			if pair.key == nil {
				if m.Enabled {
					return performanceInvalid("modes/defaultOfferKey")
				}
				continue
			}
			if !performanceContains(pair.list, *pair.key) {
				return performanceInvalid("modes/defaultOfferKey")
			}
			o, ok := offers[*pair.key]
			if !ok || len(o.RequiredModeKeys) > 0 && !performanceContains(o.RequiredModeKeys, m.Key) {
				return performanceInvalid("modes/defaultOfferEligibility")
			}
		}
		modes[m.Key] = m
	}
	for _, q := range d.QuotaPolicies {
		if q.ModeKey != nil {
			if _, ok := modes[*q.ModeKey]; !ok {
				return performanceInvalid("quotaPolicies/modeKey")
			}
		}
		if q.OfferKey != nil {
			o, ok := offers[*q.OfferKey]
			if !ok || o.Capability != q.Capability {
				return performanceInvalid("quotaPolicies/offerKey")
			}
		}
	}
	subscriptions := map[string]bool{}
	for i, s := range d.Subscriptions {
		if !performancePlainKey(s.Key) || !validPerformanceLabel(s.Label) || !performanceKeys(s.GrantedModeKeys, 3, validExperienceMode) || len(s.GrantedModeKeys) == 0 || !performanceKeys(s.QuotaPolicyKeys, 32, performancePlainKey) || !performancePriceCurrencyPattern.MatchString(s.Price.Currency) || !performanceUnitsPattern.MatchString(s.Price.MinorUnits) || s.Price.BillingInterval != "month" {
			return performanceInvalid(fmt.Sprintf("subscriptions/%d", i))
		}
		if subscriptions[s.Key] {
			return performanceInvalid("subscriptions/duplicate_key")
		}
		subscriptions[s.Key] = true
		for _, key := range s.GrantedModeKeys {
			m, ok := modes[key]
			if !ok || s.Enabled && !m.Enabled {
				return performanceInvalid("subscriptions/grantedModeKeys")
			}
		}
		for _, key := range s.QuotaPolicyKeys {
			if _, ok := quotas[key]; !ok {
				return performanceInvalid("subscriptions/quotaPolicyKeys")
			}
		}
	}
	size, err := performancePolicyCanonicalByteLength(d)
	if err != nil {
		return performanceInvalid("definition/encoding")
	}
	if size > MaxPerformancePolicyBytes {
		return ErrPerformancePolicyBudget
	}
	return nil
}

// Exact JCS byte length for this admitted closed definition only. Its numbers
// are bounded unsigned integers and every string has already passed scalar
// validation. Object ordering changes no byte lengths. This does not produce
// canonical request bytes or a content hash; the application owns those.
func performancePolicyCanonicalByteLength(d PerformancePolicyDefinitionV1) (int, error) {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(d); err != nil {
		return 0, err
	}
	raw := encoded.Bytes()
	size := len(raw) - 1 // Encode appends one newline outside the JSON value.
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		// Go escapes these two admitted scalar values even with HTML escaping
		// disabled; JCS emits each as three UTF8 bytes. Consume actual escape
		// tokens so literal backslash-u text and escaped quotes stay unchanged.
		if i+5 < len(raw) && raw[i+1] == 'u' && raw[i+2] == '2' && raw[i+3] == '0' && raw[i+4] == '2' && (raw[i+5] == '8' || raw[i+5] == '9') {
			size -= 3
			i += 5
		} else {
			i++
		}
	}
	return size, nil
}
