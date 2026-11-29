package facade

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func operationCancelCommand(t *testing.T, s *PerformanceOperationService, m *operationMemory, p ApprovedPerformanceAdmission, version uint64) PerformanceCancellationCommand {
	t.Helper()
	r := PerformanceCancellationRequest{OwnerScopeHash: p.Input.Source.OwnerScopeHash, AdmissionContentHash: m.original.Record.AdmissionHash, ExpectedControlVersion: version, Reason: "user_requested"}
	c, e := s.DecodeCancellation(accountJSON(r), p.OperationID, "cancel_operation_key_123")
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func operationCancelProof(m *operationMemory, a PerformanceOperationActor, p ApprovedPerformanceAdmission) ApprovedPerformanceCancellation {
	actor := operationControlActor(a, p.Control)
	n := PerformanceNegativeEvidence{PerformanceFundingEvidence: PerformanceFundingEvidence{OperationID: p.OperationID, AdmissionHash: m.original.Record.AdmissionHash, ControlVersion: p.Control.ControlVersion + 1, Fence: p.Control.Fence, AuthorityGeneration: p.Control.AuthorityGeneration}, ClosedFence: p.Control.Fence, NextFence: p.Control.Fence + 1, Reason: "user_cancelled", ExclusionHash: "sha256:" + strings.Repeat("b", 64)}
	return ApprovedPerformanceCancellation{Negative: &ApprovedPerformanceTerminal{Actor: actor, Admission: *m.original.Record, Kind: "aborted", Negative: &n}}
}
func TestPerformanceOperationCancellationRequiresKnownExclusionAndOriginalFirst(t *testing.T) {
	s, m, a, c, p := operationUnit(t, false)
	if _, e := s.Accept(context.Background(), a, c, p); e != nil {
		t.Fatal(e)
	}
	operationOpenState(t, m, p)
	command := operationCancelCommand(t, s, m, p, 1)
	if _, e := s.Cancel(context.Background(), a, command, ApprovedPerformanceCancellation{}); e == nil || m.terminal.Located {
		t.Fatal("missing exclusion released")
	}
	proof := operationCancelProof(m, a, p)
	write, e := s.Cancel(context.Background(), a, command, proof)
	if e != nil || write.Decision.Body.Disposition != "aborted" {
		t.Fatal(e)
	}
	m.calls = nil
	old, e := s.Cancel(context.Background(), a, command, ApprovedPerformanceCancellation{})
	if e != nil || !operationSame(old, write) {
		t.Fatal("exact cancellation required fresh proof", e)
	}
	for _, call := range m.calls {
		if call == "terminal" || call == "cancel" || call == "current" {
			t.Fatal("original replay mutated")
		}
	}
	changed := operationCancelCommand(t, s, m, p, 2)
	if _, e := s.Cancel(context.Background(), a, changed, proof); !errors.Is(e, ErrPerformanceOperationConflict) {
		t.Fatal("changed cancellation did not conflict", e)
	}
}
func TestPerformanceOperationPublicCancellationCannotReleasePreparedOrUnknown(t *testing.T) {
	s, m, a, c, p := operationUnit(t, false)
	if _, e := s.Accept(context.Background(), a, c, p); e != nil {
		t.Fatal(e)
	}
	operationOpenState(t, m, p)
	actor := operationControlActor(a, p.Control)
	result, _, _, manifest := operationResultFixture(t, p)
	control, e := s.PrepareResult(context.Background(), actor, result, manifest)
	if e != nil {
		t.Fatal(e)
	}
	p.Control = control
	command := operationCancelCommand(t, s, m, p, 2)
	proof := operationCancelProof(m, a, p)
	if _, e := s.Cancel(context.Background(), a, command, proof); !errors.Is(e, ErrPerformanceOperationStateConflict) || m.terminal.Located {
		t.Fatal("prepared user assertion released funds", e)
	}
}
func TestPerformanceOperationCancellationPrereadRetainsExclusiveIntent(t *testing.T) {
	s, m, a, c, p := operationUnit(t, false)
	if _, e := s.Accept(context.Background(), a, c, p); e != nil {
		t.Fatal(e)
	}
	operationOpenState(t, m, p)
	if _, e := s.ReadCancellationCurrent(context.Background(), a, p.OperationID); e != nil {
		t.Fatal(e)
	}
	if len(m.currentIntents) != 1 || m.currentIntents[0] != "cancellation_create" {
		t.Fatal("cancellation entered shared current-read path", m.currentIntents)
	}
}
