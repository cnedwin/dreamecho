package domain

import "time"

func ClonePerformanceFunding(v PerformanceFunding) PerformanceFunding {
	if v.Allocations != nil {
		v.Allocations = append([]PerformanceQuotaAllocation{}, v.Allocations...)
	}
	return v
}
func NewPerformanceFunding(a PerformanceAcceptedCharge, allocations []PerformanceQuotaAllocation) (PerformanceFunding, error) {
	if allocations == nil {
		return PerformanceFunding{}, ErrPerformanceOperationInvalid
	}
	v := PerformanceFunding{Accepted: a, Phase: "OPEN", Money: PerformanceMoneyState{ReservedUnits: a.Units, HeldUnits: a.Units}, Allocations: append([]PerformanceQuotaAllocation{}, allocations...)}
	if e := ValidatePerformanceFunding(v); e != nil {
		return PerformanceFunding{}, e
	}
	return v, nil
}
func fundingWindowValid(w PerformanceQuotaWindowKey) bool {
	if !performanceAccountKey.MatchString(w.LogicalKey) || w.StartsAt.IsZero() || w.EndsAt.IsZero() {
		return false
	}
	_, startOffset := w.StartsAt.Zone()
	_, endOffset := w.EndsAt.Zone()
	if startOffset != 0 || endOffset != 0 || w.StartsAt.Hour() != 0 || w.StartsAt.Minute() != 0 || w.StartsAt.Second() != 0 || w.StartsAt.Nanosecond() != 0 {
		return false
	}
	switch w.Kind {
	case "day":
		return w.EndsAt.Equal(w.StartsAt.AddDate(0, 0, 1))
	case "month":
		return w.StartsAt.Day() == 1 && w.EndsAt.Equal(w.StartsAt.AddDate(0, 1, 0))
	}
	return false
}
func ValidatePerformanceFunding(v PerformanceFunding) error {
	a := v.Accepted
	if !validID(a.OperationID, "perfop") || !validID(a.ReservationID, "reservation") || a.Units.Validate() != nil || v.Allocations == nil || len(v.Allocations) > 512 || len(v.Allocations)%2 != 0 {
		return ErrPerformanceOperationInvalid
	}
	if (a.ChargeKind == "diamonds" && a.Units == 0) || (a.ChargeKind != "diamonds" && a.ChargeKind != "free_allowance" && a.ChargeKind != "retail_zero") || (a.ChargeKind != "diamonds" && a.Units != 0) {
		return ErrPerformanceOperationInvalid
	}
	if v.Money.ReservedUnits != a.Units || v.Money.HeldUnits.Validate() != nil || v.Money.CapturedUnits.Validate() != nil || v.Money.ReleasedUnits.Validate() != nil {
		return ErrPerformanceOperationInvalid
	}
	sum, e := v.Money.HeldUnits.Add(v.Money.CapturedUnits)
	if e != nil {
		return ErrPerformanceOperationInvalid
	}
	sum, e = sum.Add(v.Money.ReleasedUnits)
	if e != nil || sum != a.Units {
		return ErrPerformanceOperationInvalid
	}
	state := ""
	switch v.Phase {
	case "OPEN":
		state = "RESERVED"
		if v.Money.HeldUnits != a.Units || v.Money.CapturedUnits != 0 || v.Money.ReleasedUnits != 0 || v.TerminalEvidenceHash != "" {
			return ErrPerformanceOperationInvalid
		}
	case "COMMITTED":
		state = "USED"
		if v.Money.HeldUnits != 0 || v.Money.CapturedUnits != a.Units || v.Money.ReleasedUnits != 0 || !performanceAccountHash.MatchString(v.TerminalEvidenceHash) {
			return ErrPerformanceOperationInvalid
		}
	case "ABORTED":
		state = "RELEASED"
		if v.Money.HeldUnits != 0 || v.Money.CapturedUnits != 0 || v.Money.ReleasedUnits != a.Units || !performanceAccountHash.MatchString(v.TerminalEvidenceHash) {
			return ErrPerformanceOperationInvalid
		}
	default:
		return ErrPerformanceOperationInvalid
	}
	freeKeys := 0
	for i := 0; i < len(v.Allocations); i += 2 {
		day, month := v.Allocations[i], v.Allocations[i+1]
		if !fundingWindowValid(day.Window) || !fundingWindowValid(month.Window) || day.Window.Kind != "day" || month.Window.Kind != "month" || day.Window.LogicalKey != month.Window.LogicalKey || day.Window.StartsAt.Before(month.Window.StartsAt) || !day.Window.StartsAt.Before(month.Window.EndsAt) || day.HardQuantity != 1 || month.HardQuantity != 1 || day.FreeQuantity > 1 || day.FreeQuantity != month.FreeQuantity || day.State != state || month.State != state || (i > 0 && v.Allocations[i-2].Window.LogicalKey >= day.Window.LogicalKey) {
			return ErrPerformanceOperationInvalid
		}
		if day.FreeQuantity == 1 {
			freeKeys++
		}
	}
	if (a.ChargeKind == "free_allowance" && freeKeys != 1) || (a.ChargeKind != "free_allowance" && freeKeys != 0) {
		return ErrPerformanceOperationInvalid
	}
	return nil
}
func fundingEvidenceValid(p PerformanceFundingEvidence, operation string) bool {
	return p.OperationID == operation && performanceAccountHash.MatchString(p.AdmissionHash) && performanceAccountHash.MatchString(p.EvidenceHash) && p.ControlVersion > 0 && p.ControlVersion <= MaxPerformanceAccountCounter && p.Fence > 0 && p.Fence <= MaxPerformanceAccountCounter && p.AuthorityGeneration > 0 && p.AuthorityGeneration <= MaxPerformanceAccountCounter
}
func CommitPerformanceFunding(current PerformanceFunding, p PerformanceCommitEvidence) (PerformanceFunding, error) {
	if ValidatePerformanceFunding(current) != nil || !fundingEvidenceValid(p.PerformanceFundingEvidence, current.Accepted.OperationID) || ValidatePerformanceGeneratedResultReference(p.Result) != nil {
		return PerformanceFunding{}, ErrPerformanceOperationInvalid
	}
	if current.Phase != "OPEN" {
		if current.Phase == "COMMITTED" && current.TerminalEvidenceHash == p.EvidenceHash {
			return ClonePerformanceFunding(current), nil
		}
		return PerformanceFunding{}, ErrPerformanceOperationStateConflict
	}
	next := ClonePerformanceFunding(current)
	next.Phase = "COMMITTED"
	next.TerminalEvidenceHash = p.EvidenceHash
	next.Money.HeldUnits = 0
	next.Money.CapturedUnits = next.Accepted.Units
	for i := range next.Allocations {
		next.Allocations[i].State = "USED"
	}
	return next, ValidatePerformanceFunding(next)
}
func AbortPerformanceFunding(current PerformanceFunding, p PerformanceNegativeEvidence) (PerformanceFunding, error) {
	if ValidatePerformanceFunding(current) != nil || !fundingEvidenceValid(p.PerformanceFundingEvidence, current.Accepted.OperationID) || !performanceAccountHash.MatchString(p.ExclusionHash) || p.ClosedFence != p.Fence || p.ClosedFence >= MaxPerformanceAccountCounter || p.NextFence != p.ClosedFence+1 {
		return PerformanceFunding{}, ErrPerformanceOperationInvalid
	}
	switch p.Reason {
	case "user_cancelled", "failed_before_dispatch", "failed_known_negative", "source_unavailable", "budget_exhausted":
	default:
		return PerformanceFunding{}, ErrPerformanceOperationInvalid
	}
	if current.Phase != "OPEN" {
		if current.Phase == "ABORTED" && current.TerminalEvidenceHash == p.EvidenceHash {
			return ClonePerformanceFunding(current), nil
		}
		return PerformanceFunding{}, ErrPerformanceOperationStateConflict
	}
	next := ClonePerformanceFunding(current)
	next.Phase = "ABORTED"
	next.TerminalEvidenceHash = p.EvidenceHash
	next.Money.HeldUnits = 0
	next.Money.ReleasedUnits = next.Accepted.Units
	for i := range next.Allocations {
		next.Allocations[i].State = "RELEASED"
	}
	return next, ValidatePerformanceFunding(next)
}

// Explicit UTC instants, never a real clock, define quota allocation identity.
func PerformanceFundingAt(f PerformanceFunding, at time.Time) bool {
	if ValidatePerformanceFunding(f) != nil || at.IsZero() {
		return false
	}
	for _, a := range f.Allocations {
		if at.Before(a.Window.StartsAt) || !at.Before(a.Window.EndsAt) {
			return false
		}
	}
	return true
}
