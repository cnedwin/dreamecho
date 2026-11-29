package domain

import "time"

type PerformanceQuotaUsage struct {
	DailyUsed, DailyReserved, MonthlyUsed, MonthlyReserved                 uint64
	DailyFreeUsed, DailyFreeReserved, MonthlyFreeUsed, MonthlyFreeReserved uint64
}
type PerformanceQuotaDecision struct {
	Allowed              bool
	Free                 bool
	DailyRemaining       *uint64
	MonthlyRemaining     *uint64
	DailyFreeRemaining   *uint64
	MonthlyFreeRemaining *uint64
}
type PerformanceQuotaWindow struct {
	Key        string
	Start, End time.Time
}
type PerformanceQuotaWindowPair struct{ Day, Month PerformanceQuotaWindow }

func performanceQuotaApplies(q PerformanceQuotaPolicyV1, cap PerformanceCapabilityKey, mode *ExperienceModeKey, offer string) bool {
	if q.Capability != cap {
		return false
	}
	switch q.Scope {
	case "account_capability":
		return true
	case "account_mode":
		return mode != nil && q.ModeKey != nil && *q.ModeKey == *mode
	case "account_offer":
		return q.OfferKey != nil && *q.OfferKey == offer
	}
	return false
}

// Remaining includes existing reservations. Limit changes never erase counters.
func performanceQuotaRemaining(limit *uint64, used, reserved uint64) *uint64 {
	if limit == nil {
		return nil
	}
	remaining := uint64(0)
	if used < *limit && reserved < *limit-used {
		remaining = *limit - used - reserved
	}
	return &remaining
}

// EvaluatePerformanceQuota is an admission calculation, not a reservation or a
// settlement. Every applicable hard window must allow one logical request;
// every configured free window must also have one slot for a free quote.
func EvaluatePerformanceQuota(q PerformanceQuotaPolicyV1, u PerformanceQuotaUsage) (PerformanceQuotaDecision, error) {
	if !validPerformanceQuota(q) {
		return PerformanceQuotaDecision{}, ErrPerformancePolicyInvalid
	}
	for _, counter := range []uint64{u.DailyUsed, u.DailyReserved, u.MonthlyUsed, u.MonthlyReserved, u.DailyFreeUsed, u.DailyFreeReserved, u.MonthlyFreeUsed, u.MonthlyFreeReserved} {
		if counter > 9007199254740991 {
			return PerformanceQuotaDecision{}, ErrPerformancePolicyInvalid
		}
	}
	d := PerformanceQuotaDecision{Allowed: true, DailyRemaining: performanceQuotaRemaining(q.DailyHardLimit, u.DailyUsed, u.DailyReserved), MonthlyRemaining: performanceQuotaRemaining(q.MonthlyHardLimit, u.MonthlyUsed, u.MonthlyReserved), DailyFreeRemaining: performanceQuotaRemaining(q.DailyFreeLimit, u.DailyFreeUsed, u.DailyFreeReserved), MonthlyFreeRemaining: performanceQuotaRemaining(q.MonthlyFreeLimit, u.MonthlyFreeUsed, u.MonthlyFreeReserved)}
	for _, remaining := range []*uint64{d.DailyRemaining, d.MonthlyRemaining} {
		if remaining != nil && *remaining == 0 {
			d.Allowed = false
		}
	}
	d.Free = d.Allowed && (d.DailyFreeRemaining != nil || d.MonthlyFreeRemaining != nil)
	for _, remaining := range []*uint64{d.DailyFreeRemaining, d.MonthlyFreeRemaining} {
		if remaining != nil && *remaining == 0 {
			d.Free = false
		}
	}
	return d, nil
}

// UTC windows derive only from the caller-supplied authoritative instant. They
// contain no policy revision, so a revision cannot reset an existing bucket.
func PerformanceQuotaWindows(now time.Time) PerformanceQuotaWindowPair {
	utc := now.UTC()
	day := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
	return PerformanceQuotaWindowPair{Day: PerformanceQuotaWindow{Key: day.Format("2006-01-02"), Start: day, End: day.AddDate(0, 0, 1)}, Month: PerformanceQuotaWindow{Key: month.Format("2006-01"), Start: month, End: month.AddDate(0, 1, 0)}}
}
