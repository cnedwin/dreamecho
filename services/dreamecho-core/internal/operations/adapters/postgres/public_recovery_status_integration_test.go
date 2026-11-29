//go:build integration

package postgres_test

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"testing"
)

func consumePublicRecoveryDispatch(t *testing.T, f *fixture, c core.AcceptCommand) core.DispatchPayload {
	t.Helper()
	builder, command, _ := dispatchFixture(f, c, "public-recovery")
	admission, err := f.service.AdmitDispatch(context.Background(), f.scope, command, builder)
	if err != nil || admission.Knowledge != core.Committed || admission.Permit == nil {
		t.Fatalf("admit original dispatch: %+v %v", admission, err)
	}
	payload, err := admission.Permit.Consume()
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func recordPublicRecoveryUnknown(t *testing.T, f *fixture, payload core.DispatchPayload) {
	t.Helper()
	knowledge, err := f.service.FinalizeDispatch(context.Background(), f.scope, core.DispatchOutcome{Identity: payload.Spec.Identity, DispatchID: payload.Spec.DispatchID, RequestHash: payload.Spec.RequestHash, Outcome: "UNKNOWN"})
	if err != nil || knowledge != core.Committed {
		t.Fatalf("persist unknown original dispatch: %s %v", knowledge, err)
	}
}

type publicRecoveryEvidence struct {
	Balance, Held, WorldRevision                                                                                  uint64
	Dispatches, UnknownOutcomes, Calls, WorldEvents, CommitReceipts, AbortReceipts, Settlements, ProviderReceipts int
}

func readPublicRecoveryEvidence(t *testing.T, f *fixture, c core.AcceptCommand) publicRecoveryEvidence {
	t.Helper()
	var evidence publicRecoveryEvidence
	f.tx(func(ctx context.Context) error {
		wallet, err := f.config.Commerce.Wallet(ctx, commerce.Scope(f.scope), "CREDIT")
		if err != nil {
			return err
		}
		evidence.Balance, evidence.Held = uint64(wallet.Balance), uint64(wallet.Held)
		tx, err := platform.Session(ctx)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT
 (SELECT revision FROM dreamecho_world.branches WHERE branch_id=$1),
 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$2),
 (SELECT count(*) FROM dreamecho_operations.dispatch_outcomes WHERE turn_id=$2 AND outcome='UNKNOWN'),
 (SELECT normal_calls_used FROM dreamecho_interaction.turn_controls WHERE turn_id=$2),
 (SELECT count(*) FROM dreamecho_world.events WHERE turn_id=$2),
 (SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE turn_id=$2),
 (SELECT count(*) FROM dreamecho_interaction.abort_decision_receipts WHERE turn_id=$2),
 (SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE turn_id=$2),
 (SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE turn_id=$2)`, f.scope.BranchID, c.Identity.TurnID).Scan(&evidence.WorldRevision, &evidence.Dispatches, &evidence.UnknownOutcomes, &evidence.Calls, &evidence.WorldEvents, &evidence.CommitReceipts, &evidence.AbortReceipts, &evidence.Settlements, &evidence.ProviderReceipts)
	})
	return evidence
}

func assertPublicRecoveryOriginal(t *testing.T, h *httpFixture, c core.AcceptCommand, status string) {
	t.Helper()
	run := decodeHTTP(t, h.call("GET", "/api/dreamecho/v1/runs/"+c.Identity.RunID, "", ""))
	if run["status"] != status || run["runId"] != c.Identity.RunID || run["turnId"] != c.Identity.TurnID || run["commitKey"] != c.Identity.CommitKey {
		t.Fatalf("original run projection: %+v", run)
	}
	if status == "reconciling" && (run["commitStatus"] != "reconciling" || run["businessOutcome"] != "open" || run["recovery"].(map[string]any)["mode"] != "inspect_original" || run["result"].(map[string]any)["kind"] != "pending") {
		t.Fatalf("unknown original must remain pending inspection: %+v", run)
	}
	if status == "running" && run["commitStatus"] != "not_started" {
		t.Fatalf("SENT was incorrectly classified as unknown commit: %+v", run)
	}
	query, err := json.Marshal(map[string]any{"kind": "operation_id", "operationId": c.OperationID, "operationType": "turn.create", "targetId": h.scope.BranchID, "payloadHash": c.Identity.InputFingerprint})
	if err != nil {
		t.Fatal(err)
	}
	recovery := decodeHTTP(t, h.call("POST", "/api/dreamecho/v1/operation-recovery-queries", string(query), ""))
	if recovery["kind"] != "located" || recovery["runId"] != c.Identity.RunID || recovery["status"] != status || recovery["operation"].(map[string]any)["idempotencyKey"] != c.IdempotencyKey {
		t.Fatalf("recovery replaced or misclassified original: %+v", recovery)
	}
	if status != "committed" && recovery["receipt"].(map[string]any)["kind"] != "pending" {
		t.Fatalf("missing receipt became a negative terminal proof: %+v", recovery)
	}
}

func TestAuthenticatedHTTPDurableUnknownDispatchProjectsReconcilingWithoutMutation(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("public-recovery-unknown")
	c.SessionEpoch = 11
	f.accept(c)
	payload := consumePublicRecoveryDispatch(t, f, c)
	recordPublicRecoveryUnknown(t, f, payload)
	h := realHTTP(t, f)
	before := readPublicRecoveryEvidence(t, f, c)
	if before != (publicRecoveryEvidence{Balance: 100, Held: 25, Dispatches: 1, UnknownOutcomes: 1, Calls: 1}) {
		t.Fatalf("unknown dispatch fixture is not the original held operation: %+v", before)
	}
	for range 3 {
		assertPublicRecoveryOriginal(t, h, c, "reconciling")
	}
	if after := readPublicRecoveryEvidence(t, f, c); after != before {
		t.Fatalf("read/recovery purchased, released or mutated original: before=%+v after=%+v", before, after)
	}
}

func TestAuthenticatedHTTPPreparedOriginalProjectsReconcilingAndRetainsCommitPermit(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("public-recovery-prepared")
	c.SessionEpoch = 11
	f.accept(c)
	p := f.prepare(c)
	h := realHTTP(t, f)
	before := readPublicRecoveryEvidence(t, f, c)
	if before != (publicRecoveryEvidence{Balance: 100, Held: 25}) {
		t.Fatalf("prepared original already mutated: %+v", before)
	}
	assertPublicRecoveryOriginal(t, h, c, "reconciling")
	if after := readPublicRecoveryEvidence(t, f, c); after != before {
		t.Fatalf("prepared recovery mutated original: before=%+v after=%+v", before, after)
	}
	result, err := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
	if err != nil || result.Knowledge != core.Committed {
		t.Fatalf("read invalidated original owner's commit permit: %+v %v", result, err)
	}
	assertPublicRecoveryOriginal(t, h, c, "committed")
	if after := readPublicRecoveryEvidence(t, f, c); after != (publicRecoveryEvidence{Balance: 75, WorldRevision: 1, WorldEvents: 1, CommitReceipts: 1, Settlements: 1}) {
		t.Fatalf("original commit did not settle exactly once: %+v", after)
	}
}

func TestAuthenticatedHTTPSentDispatchProjectsRunningWithoutReconciliation(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("public-recovery-sent")
	c.SessionEpoch = 11
	f.accept(c)
	consumePublicRecoveryDispatch(t, f, c)
	h := realHTTP(t, f)
	before := readPublicRecoveryEvidence(t, f, c)
	assertPublicRecoveryOriginal(t, h, c, "running")
	if after := readPublicRecoveryEvidence(t, f, c); after != before {
		t.Fatalf("inflight recovery mutated original: before=%+v after=%+v", before, after)
	}
}

func TestAuthenticatedHTTPTerminalReceiptWinsOverLateUnknownDispatch(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("public-recovery-terminal")
	c.SessionEpoch = 11
	f.accept(c)
	payload := consumePublicRecoveryDispatch(t, f, c)
	p := f.prepare(c)
	result, err := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
	if err != nil || result.Knowledge != core.Committed {
		t.Fatal(result, err)
	}
	recordPublicRecoveryUnknown(t, f, payload)
	h := realHTTP(t, f)
	before := readPublicRecoveryEvidence(t, f, c)
	if before != (publicRecoveryEvidence{Balance: 75, WorldRevision: 1, Dispatches: 1, UnknownOutcomes: 1, Calls: 1, WorldEvents: 1, CommitReceipts: 1, Settlements: 1}) {
		t.Fatalf("terminal/unknown fixture evidence: %+v", before)
	}
	assertPublicRecoveryOriginal(t, h, c, "committed")
	if after := readPublicRecoveryEvidence(t, f, c); after != before {
		t.Fatalf("late unknown dispatch changed terminal settlement: before=%+v after=%+v", before, after)
	}
}
