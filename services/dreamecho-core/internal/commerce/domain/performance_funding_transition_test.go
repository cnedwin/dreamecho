package domain

import (
	"strings"
	"testing"
	"time"
)

func fundingTestValue(t *testing.T, kind string) PerformanceFunding {
	t.Helper()
	day := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	month := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	free := uint64(0)
	units := CreditUnits(0)
	if kind == "free_allowance" {
		free = 1
	}
	if kind == "diamonds" {
		units = 17
	}
	a := []PerformanceQuotaAllocation{{Window: PerformanceQuotaWindowKey{LogicalKey: "shared", Kind: "day", StartsAt: day, EndsAt: day.AddDate(0, 0, 1)}, HardQuantity: 1, FreeQuantity: free, State: "RESERVED"}, {Window: PerformanceQuotaWindowKey{LogicalKey: "shared", Kind: "month", StartsAt: month, EndsAt: month.AddDate(0, 1, 0)}, HardQuantity: 1, FreeQuantity: free, State: "RESERVED"}}
	f, e := NewPerformanceFunding(PerformanceAcceptedCharge{OperationID: "de_perfop_00000000000000000000000000", ReservationID: "de_reservation_00000000000000000000000000", ChargeKind: kind, Units: units}, a)
	if e != nil {
		t.Fatal(e)
	}
	return f
}
func fundingTestEvidence(f PerformanceFunding) PerformanceFundingEvidence {
	return PerformanceFundingEvidence{OperationID: f.Accepted.OperationID, AdmissionHash: "sha256:" + strings.Repeat("a", 64), ControlVersion: 1, Fence: 1, AuthorityGeneration: 1, EvidenceHash: "sha256:" + strings.Repeat("b", 64)}
}
func fundingTestCommit(f PerformanceFunding) PerformanceCommitEvidence {
	h := "sha256:" + strings.Repeat("c", 64)
	return PerformanceCommitEvidence{PerformanceFundingEvidence: fundingTestEvidence(f), Result: PerformanceGeneratedResultReference{ResultID: "de_perfresult_00000000000000000000000000", Kind: "text", Source: PerformanceGenerationSourceReference{OwnerScopeHash: h, SourceID: "de_gensource_00000000000000000000000000", SourceRevision: 1, ContentHash: h}, ContentHash: h, CanonicalBytes: 20}}
}
func fundingTestAbort(f PerformanceFunding) PerformanceNegativeEvidence {
	return PerformanceNegativeEvidence{PerformanceFundingEvidence: fundingTestEvidence(f), ClosedFence: 1, NextFence: 2, Reason: "failed_known_negative", ExclusionHash: "sha256:" + strings.Repeat("d", 64)}
}
func TestPerformanceFundingFreePaidRetailZeroKeepDifferentAllocations(t *testing.T) {
	for _, kind := range []string{"free_allowance", "diamonds", "retail_zero"} {
		t.Run(kind, func(t *testing.T) {
			f := fundingTestValue(t, kind)
			committed, e := CommitPerformanceFunding(f, fundingTestCommit(f))
			if e != nil || committed.Money.HeldUnits != 0 || committed.Money.CapturedUnits != f.Accepted.Units {
				t.Fatal(e)
			}
			for _, a := range committed.Allocations {
				if a.State != "USED" || a.HardQuantity != 1 || a.FreeQuantity != f.Allocations[0].FreeQuantity {
					t.Fatal("complete original counters not used")
				}
			}
			aborted, e := AbortPerformanceFunding(f, fundingTestAbort(f))
			if e != nil || aborted.Money.ReleasedUnits != f.Accepted.Units {
				t.Fatal(e)
			}
			if f.Phase != "OPEN" || f.Allocations[0].State != "RESERVED" {
				t.Fatal("terminal aliases original")
			}
		})
	}
}
func TestPerformanceFundingCommitAbortAreExclusiveAndIdempotent(t *testing.T) {
	f := fundingTestValue(t, "diamonds")
	p := fundingTestCommit(f)
	used, e := CommitPerformanceFunding(f, p)
	if e != nil {
		t.Fatal(e)
	}
	again, e := CommitPerformanceFunding(used, p)
	if e != nil {
		t.Fatal(e)
	}
	again.Allocations[0].State = "RELEASED"
	if used.Allocations[0].State != "USED" {
		t.Fatal("terminal clone aliases")
	}
	if _, e := AbortPerformanceFunding(used, fundingTestAbort(f)); e == nil {
		t.Fatal("committed released")
	}
	p.EvidenceHash = "sha256:" + strings.Repeat("e", 64)
	if _, e := CommitPerformanceFunding(used, p); e == nil {
		t.Fatal("changed positive terminal accepted")
	}
	aborted, e := AbortPerformanceFunding(f, fundingTestAbort(f))
	if e != nil {
		t.Fatal(e)
	}
	if _, e := CommitPerformanceFunding(aborted, fundingTestCommit(f)); e == nil {
		t.Fatal("aborted captured")
	}
}
func TestPerformanceFundingUnknownCannotReleaseOrExpire(t *testing.T) {
	f := fundingTestValue(t, "free_allowance")
	n := fundingTestAbort(f)
	for _, reason := range []string{"timeout", "sent", "unknown", "membership_expired", "not_located"} {
		n.Reason = reason
		if _, e := AbortPerformanceFunding(f, n); e == nil {
			t.Fatal("unknown became negative", reason)
		}
	}
	if PerformanceFundingAt(f, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("expired original window admitted fresh use")
	}
	if f.Phase != "OPEN" || f.Allocations[0].State != "RESERVED" {
		t.Fatal("timer released hold")
	}
}
func TestPerformanceFundingRejectsPartialSetOverflowAndCallerMutation(t *testing.T) {
	f := fundingTestValue(t, "diamonds")
	cases := []func(*PerformanceFunding){func(x *PerformanceFunding) { x.Allocations = x.Allocations[:1] }, func(x *PerformanceFunding) { x.Allocations[1].Window.LogicalKey = "other" }, func(x *PerformanceFunding) {
		x.Allocations[1].Window.EndsAt = x.Allocations[1].Window.EndsAt.Add(time.Nanosecond)
	}, func(x *PerformanceFunding) { x.Allocations[0].FreeQuantity = 1 }, func(x *PerformanceFunding) { x.Money.ReservedUnits = MaxCreditUnits + 1 }, func(x *PerformanceFunding) { x.Money.CapturedUnits = MaxCreditUnits }, func(x *PerformanceFunding) { x.Phase = "UNKNOWN" }}
	for i, mutate := range cases {
		bad := ClonePerformanceFunding(f)
		mutate(&bad)
		if ValidatePerformanceFunding(bad) == nil {
			t.Fatal("invalid partial/overflow snapshot", i)
		}
	}
	if ValidatePerformanceFunding(f) != nil {
		t.Fatal("caller aliases baseline")
	}
}
