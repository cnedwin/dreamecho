package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestPerformanceFundingMediaCaptureIsOnceOnly(t *testing.T) {
	initial, err := NewPerformanceFunding(PerformanceAcceptedCharge{OperationID: "de_perfop_00000000000000000000000000", ReservationID: "de_reservation_00000000000000000000000000", ChargeKind: "diamonds", Units: 7}, []PerformanceQuotaAllocation{})
	if err != nil {
		t.Fatal(err)
	}
	before := ClonePerformanceFunding(initial)
	evidence := fundingTestCommit(initial)
	evidence.Result.Kind = "media"
	committed, err := CommitPerformanceFunding(initial, evidence)
	if err != nil || committed.Phase != "COMMITTED" || committed.Money.HeldUnits != 0 || committed.Money.CapturedUnits != 7 || committed.Money.ReleasedUnits != 0 {
		t.Fatalf("media capture: %+v %v", committed.Money, err)
	}
	if !reflect.DeepEqual(initial, before) {
		t.Fatal("original funding changed")
	}
	replay, err := CommitPerformanceFunding(committed, evidence)
	if err != nil || !reflect.DeepEqual(replay, committed) {
		t.Fatalf("replay differs: %v", err)
	}
	changed := evidence
	changed.EvidenceHash = "sha256:" + strings.Repeat("e", 64)
	if _, err = CommitPerformanceFunding(committed, changed); !errors.Is(err, ErrPerformanceOperationStateConflict) {
		t.Fatalf("changed evidence: %v", err)
	}
	invalid := evidence
	invalid.Result.Source.ContentHash = "sha256:" + strings.Repeat("f", 64)
	if _, err = CommitPerformanceFunding(initial, invalid); !errors.Is(err, ErrPerformanceOperationInvalid) {
		t.Fatalf("invalid result: %v", err)
	}
	if !reflect.DeepEqual(initial, before) {
		t.Fatal("rejected transition changed original funding")
	}
}
