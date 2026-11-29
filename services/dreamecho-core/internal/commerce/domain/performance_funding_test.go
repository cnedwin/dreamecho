package domain

import (
	"testing"
	"time"
)

func TestPerformanceFundingExactMoneyAndAllOriginalQuotaWindows(t *testing.T) {
	at := time.Date(2026, 10, 31, 23, 59, 0, 0, time.UTC)
	windows := []PerformanceQuotaAllocation{
		{Window: PerformanceQuotaWindowKey{LogicalKey: "one", Kind: "day", StartsAt: at.Truncate(24 * time.Hour), EndsAt: at.Truncate(24*time.Hour).AddDate(0, 0, 1)}, HardQuantity: 1, FreeQuantity: 0, State: "RESERVED"},
		{Window: PerformanceQuotaWindowKey{LogicalKey: "one", Kind: "month", StartsAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}, HardQuantity: 1, FreeQuantity: 0, State: "RESERVED"},
	}
	v, e := NewPerformanceFunding(PerformanceAcceptedCharge{OperationID: "de_perfop_00000000000000000000000000", ReservationID: "de_reservation_00000000000000000000000000", ChargeKind: "diamonds", Units: 999999999999999999}, windows)
	if e != nil || v.Money.HeldUnits != 999999999999999999 || len(v.Allocations) != 2 {
		t.Fatalf("real complete funding %+v %v", v, e)
	}
	windows[0].Window.LogicalKey = "caller_mutated"
	if v.Allocations[0].Window.LogicalKey != "one" {
		t.Fatal("funding aliases caller allocation")
	}
}

func TestPerformanceFundingRejectsMissingAllocationArray(t *testing.T) {
	a := PerformanceAcceptedCharge{OperationID: "de_perfop_00000000000000000000000000", ReservationID: "de_reservation_00000000000000000000000000", ChargeKind: "retail_zero"}
	if _, e := NewPerformanceFunding(a, nil); e == nil {
		t.Fatal("nil required quota allocation array became empty")
	}
	if _, e := NewPerformanceFunding(a, []PerformanceQuotaAllocation{}); e != nil {
		t.Fatal(e)
	}
}
func TestPerformanceFundingCloneDoesNotRepairMalformedRequiredArray(t *testing.T) {
	v := fundingTestValue(t, "retail_zero")
	v.Allocations = nil
	copy := ClonePerformanceFunding(v)
	if copy.Allocations != nil || ValidatePerformanceFunding(copy) == nil {
		t.Fatal("clone repaired malformed required array")
	}
}

func TestPerformanceFundingRejectsZeroAuthorityCounters(t *testing.T) {
	for _, field := range []string{"control_version", "fence"} {
		t.Run(field, func(t *testing.T) {
			funding := fundingTestValue(t, "diamonds")
			positive, negative := fundingTestCommit(funding), fundingTestAbort(funding)
			if field == "control_version" {
				positive.ControlVersion, negative.ControlVersion = 0, 0
			} else {
				positive.Fence, negative.Fence = 0, 0
				negative.ClosedFence, negative.NextFence = 0, 1
			}
			if _, err := CommitPerformanceFunding(funding, positive); err == nil {
				t.Error("zero authority counter committed held funds")
			}
			if _, err := AbortPerformanceFunding(funding, negative); err == nil {
				t.Error("zero authority counter released held funds")
			}
			if funding.Phase != "OPEN" || funding.Money.HeldUnits != funding.Accepted.Units || funding.Allocations[0].State != "RESERVED" {
				t.Fatal("rejected transition changed the original funding")
			}
		})
	}
}
