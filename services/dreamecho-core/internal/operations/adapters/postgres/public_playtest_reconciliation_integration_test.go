//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

// The underlying callback and COMMIT are real. This wrapper loses only the
// caller's acknowledgement of one exact persisted original boundary.
type privatePlaytestReconciliationFault struct {
	inner        ports.UnitOfWork
	turnID, kind string
	fired        atomic.Bool
	afterCommit  func()
}

func (u *privatePlaytestReconciliationFault) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	changed := false
	k, e := u.inner.Within(ctx, s, func(txctx context.Context) error {
		query := ""
		switch u.kind {
		case "sent":
			query = `SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1 AND consumed_at IS NOT NULL`
		case "prepared":
			query = `SELECT count(*) FROM dreamecho_interaction.prepared_commits WHERE turn_id=$1`
		case "commit":
			query = `SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1`
		}
		if query == "" {
			return core.ErrInvalid
		}
		tx, _ := platform.Session(txctx)
		var before, after int
		if e := tx.QueryRow(txctx, query, u.turnID).Scan(&before); e != nil {
			return e
		}
		if e := fn(txctx); e != nil {
			return e
		}
		if e := tx.QueryRow(txctx, query, u.turnID).Scan(&after); e != nil {
			return e
		}
		changed = after > before
		return nil
	})
	if e == nil && k == domain.Committed && changed && u.fired.CompareAndSwap(false, true) {
		if u.afterCommit != nil {
			u.afterCommit()
		}
		return domain.Reconciling, core.ErrReconciliationRequired
	}
	return k, e
}
func privatePlaytestInstallReconciliationFault(p *privatePlaytestHTTPTurn, kind string, after func()) *privatePlaytestReconciliationFault {
	fault := &privatePlaytestReconciliationFault{inner: p.fixture.fault.inner, turnID: p.location.Identity.TurnID, kind: kind, afterCommit: after}
	p.fixture.fault.inner = fault
	return fault
}

type privatePlaytestReconciliationState struct {
	Dispatches, Sent, Unknown, Succeeded, Failed, Outcomes, Prepared, Commits, Aborts, Settlements, Refunds, WorldEvents, ProviderReceipts int
	NormalUsed, ExtraUsed                                                                                                                  int
	Held, Captured, Released                                                                                                               string
	DispatchIdentityJSON                                                                                                                   string
	WalletBalance, WalletHeld, WalletAvailable                                                                                             uint64
}

func privatePlaytestReadReconciliationState(t *testing.T, p *privatePlaytestHTTPTurn) privatePlaytestReconciliationState {
	t.Helper()
	var out privatePlaytestReconciliationState
	e := p.fixture.author.pool.QueryRow(context.Background(), `SELECT
 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1),
 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1 AND status='SENT'),
 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1 AND status='UNKNOWN'),
 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1 AND status='SUCCEEDED'),
 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1 AND status='FAILED'),
 (SELECT count(*) FROM dreamecho_operations.dispatch_outcomes WHERE turn_id=$1),
 (SELECT count(*) FROM dreamecho_interaction.prepared_commits WHERE turn_id=$1),
 (SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1),
 (SELECT count(*) FROM dreamecho_interaction.abort_decision_receipts WHERE turn_id=$1),
 (SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE turn_id=$1),
 (SELECT count(*) FROM dreamecho_commerce.refunds r JOIN dreamecho_commerce.user_settlements s ON (s.tenant_id,s.principal_id,s.region,s.transaction_id)=(r.tenant_id,r.principal_id,r.region,r.original_transaction_id) WHERE s.turn_id=$1),
 (SELECT count(*) FROM dreamecho_world.events WHERE turn_id=$1),
 (SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE turn_id=$1),
 (SELECT normal_calls_used FROM dreamecho_interaction.turn_controls WHERE turn_id=$1),
 (SELECT extra_calls_used FROM dreamecho_interaction.turn_controls WHERE turn_id=$1),
 (SELECT held_units::text FROM dreamecho_commerce.reservations WHERE turn_id=$1),
 (SELECT captured_units::text FROM dreamecho_commerce.reservations WHERE turn_id=$1),
 (SELECT released_units::text FROM dreamecho_commerce.reservations WHERE turn_id=$1),
 (SELECT coalesce(jsonb_agg(to_jsonb(d) ORDER BY d.dispatch_id),'[]'::jsonb)::text FROM dreamecho_operations.dispatch_authorizations d WHERE turn_id=$1)`, p.location.Identity.TurnID).Scan(
		&out.Dispatches, &out.Sent, &out.Unknown, &out.Succeeded, &out.Failed, &out.Outcomes, &out.Prepared, &out.Commits, &out.Aborts, &out.Settlements, &out.Refunds, &out.WorldEvents, &out.ProviderReceipts, &out.NormalUsed, &out.ExtraUsed, &out.Held, &out.Captured, &out.Released, &out.DispatchIdentityJSON)
	if e != nil {
		t.Fatal("read exact original durable reconciliation boundary", e)
	}
	scope := p.location.Scope
	k, e := p.fixture.bootstrap.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}, func(ctx context.Context) error {
		wallet, e := p.fixture.author.config.Commerce.Wallet(ctx, commerce.Scope(scope), "CREDIT")
		if e == nil {
			out.WalletBalance, out.WalletHeld, out.WalletAvailable = uint64(wallet.Balance), uint64(wallet.Held), uint64(wallet.Available)
		}
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("read original actual wallet", k, e)
	}
	return out
}
func privatePlaytestAssertOriginalHeld(t *testing.T, p *privatePlaytestHTTPTurn) {
	t.Helper()
	got, e := p.fixture.coordinator.InspectOriginalCommit(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || got.Snapshot.Accepted.Identity != core.Identity(p.location.Identity) || got.Snapshot.BusinessOutcome != "OPEN" || got.Snapshot.HeldUnits != 1 || got.Snapshot.CapturedUnits != 0 || got.Snapshot.ReleasedUnits != 0 || got.Snapshot.AbortReceipt != nil || got.Snapshot.Receipt != nil {
		t.Fatal("uncertain original identity/funds changed", got, e)
	}
}
func privatePlaytestAssertPendingRun(t *testing.T, p *privatePlaytestHTTPTurn, status string) {
	t.Helper()
	run := privatePlaytestHTTPValue(t, p.fixture.player.call("GET", "/api/dreamecho/v1/runs/"+p.location.Identity.RunID, "", ""), 200)
	if run["runId"] != p.location.Identity.RunID || run["turnId"] != p.location.Identity.TurnID || run["commitKey"] != p.location.Identity.CommitKey || run["businessOutcome"] != "open" || run["status"] != status || run["operation"].(map[string]any)["operationId"] != p.accepted["operationId"] || run["result"].(map[string]any)["kind"] != "pending" {
		t.Fatal("uncertain original metadata was rewritten or falsely closed", run["status"], run["businessOutcome"], run["operation"])
	}
	wantCommitStatus := "reconciling"
	if status == "running" {
		wantCommitStatus = "not_started"
	}
	if run["commitStatus"] != wantCommitStatus {
		t.Fatal("dispatch uncertainty falsely changed commit knowledge", run["commitStatus"], status)
	}
	query := privatePlaytestJSON(t, map[string]any{"kind": "operation_id", "operationId": p.accepted["operationId"], "operationType": "turn.create", "targetId": p.location.Scope.BranchID, "payloadHash": p.location.Identity.InputFingerprint})
	recovery := privatePlaytestHTTPValue(t, p.fixture.player.call("POST", "/api/dreamecho/v1/operation-recovery-queries", string(query), ""), 200)
	if recovery["kind"] != "located" || recovery["runId"] != p.location.Identity.RunID || recovery["status"] != status || !reflect.DeepEqual(recovery["operation"], run["operation"]) || recovery["receipt"].(map[string]any)["kind"] != "pending" {
		t.Fatal("recovery replaced or falsely closed the original operation", recovery["kind"], recovery["status"], recovery["operation"], recovery["receipt"])
	}
}

func privatePlaytestRealDispatchCommand(t *testing.T, p *privatePlaytestHTTPTurn) (core.DispatchCommand, *bridge.Assembler) {
	t.Helper()
	f := p.fixture
	scope := p.location.Scope
	id := core.Identity(p.location.Identity)
	original, e := f.coordinator.InspectOriginalCommit(p.ctx, scope, id)
	if e != nil {
		t.Fatal(e)
	}
	var compiled memory.CompiledContext
	var input memory.SourceContent
	k, e := f.bootstrap.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}, func(ctx context.Context) error {
		state, e := f.author.config.World.Read(ctx, world.Scope(scope))
		if e != nil {
			return e
		}
		compiled, e = f.author.config.Memory.Compile(ctx, memory.Scope(scope), memory.CompileCommand{ContextID: f.author.id("context", "private-reconciliation-dispatch"), RunID: id.RunID, TurnID: id.TurnID, SceneID: state.SceneID, Role: "actor", Projection: "public", ObserverID: state.PresentCharacterIDs[0], Purpose: "character_response", PolicyVersion: digest("private-reconciliation-policy"), BudgetVersion: digest("private-reconciliation-budget"), ParticipantCharacterIDs: state.PresentCharacterIDs, World: memory.WorldPerception{SceneID: state.SceneID, WorldRevision: state.Revision, VisibleCharacterIDs: state.PresentCharacterIDs, VisibleItemIDs: []string{}, AllowedActions: []string{"say", "choose", "explore", "use_item"}, ObservationRefs: []string{}, Sources: []memory.SourceRef{}}, MaxBytes: 65536})
		if e != nil {
			return e
		}
		input, e = f.author.config.Memory.ReadSourceBody(ctx, memory.Scope(scope), original.Snapshot.Accepted.InputSourceID)
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("compile actual original ingress closure", k, e)
	}
	builder, e := bridge.NewAssembler(f.validator, []byte(strings.Repeat("k", 32)), bridge.StepInput{Context: compiled, Input: input, IntentJSON: []byte(input.Text), ProviderIdentity: "deterministic-fixture:test-only", ProviderIdempotencyKey: "private-reconciliation-provider", CostUpperBound: "0", CostCurrency: "USD", Lifetime: 90 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	c := builder.Bind(core.DispatchCommand{Identity: id, DispatchID: f.author.id("dispatch", "private-reconciliation"), ProviderCallID: f.author.id("providercall", "private-reconciliation"), StepID: f.author.id("step", "private-reconciliation"), ConsumptionOperationID: f.author.id("operation", "private-reconciliation"), RouteHash: digest("fixture-route"), PlanRevision: 1, CallAttempt: 1, Fence: original.Snapshot.Fence, AuthorityGeneration: original.Snapshot.AuthorityGeneration, ExpectedRevision: original.Snapshot.Accepted.AcceptedRevision, BudgetKind: "NORMAL"})
	c.LineagePlan = &memory.LineagePlan{Identity: memory.LineagePlanIdentity{TurnID: id.TurnID, RunID: id.RunID, CommitKey: id.CommitKey, Fence: c.Fence, AuthorityGeneration: c.AuthorityGeneration, PlanRevision: 1}, CandidateSourceID: f.author.id("source", "private-reconciliation-candidate"), DeliverySourceID: f.author.id("source", "private-reconciliation-delivery"), ContextBindingHash: compiled.ContextHash, Sources: builder.Manifest().Sources}
	return c, builder
}

func TestPrivatePlaytestReconciliationSentAcknowledgementLossNeverMintsPermitOrRepurchases(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	command, builder := privatePlaytestRealDispatchCommand(t, p)
	fault := privatePlaytestInstallReconciliationFault(p, "sent", nil)
	admission, e := f.coordinator.AdmitDispatch(p.ctx, p.location.Scope, command, builder)
	if !fault.fired.Load() || admission.Knowledge != core.Reconciling || admission.Permit != nil || !errors.Is(e, core.ErrReconciliationRequired) {
		t.Fatal("SENT acknowledgement loss minted a permit or erased unknown knowledge", admission.Knowledge, admission.Permit != nil, e)
	}
	before := privatePlaytestReadReconciliationState(t, p)
	if before.Dispatches != 1 || before.Sent != 1 || before.NormalUsed != 1 || before.Outcomes != 0 || before.Commits != 0 || before.Aborts != 0 || before.Held != "1" || before.ProviderReceipts != 0 || before.WalletBalance != 100 || before.WalletHeld != 1 || before.WalletAvailable != 99 {
		t.Fatal("SENT boundary was not durably consumed exactly once", before)
	}
	p.revoke(t)
	runtime := &privatePlaytestCountingRuntime{inner: realPythonRuntime(t, f.validator)}
	engine := p.engine(t, runtime)
	for i := 0; i < 2; i++ {
		r, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
		if r.Knowledge != core.Reconciling || e == nil {
			t.Fatal("revoked SENT original was treated as a known failure", r, e)
		}
	}
	privatePlaytestAssertOriginalHeld(t, p)
	privatePlaytestAssertPendingRun(t, p, "running")
	if after := privatePlaytestReadReconciliationState(t, p); !reflect.DeepEqual(after, before) || runtime.calls != 0 {
		t.Fatal("revocation or Process retry rebought/refunded SENT original", before, after, runtime.calls)
	}
}

// The real fixture executes; this boundary deliberately discards its response
// before Core learns the provider outcome. All durable identifiers are retained.
type privatePlaytestLostRuntimeReply struct {
	inner core.RuntimeInvoker
	calls int
}

func (r *privatePlaytestLostRuntimeReply) Execute(ctx context.Context, permit *core.DispatchPermit) (core.RuntimeExecution, error) {
	r.calls++
	actual, e := r.inner.Execute(ctx, permit)
	if e != nil {
		return actual, e
	}
	actual.Status = "provider_unknown"
	actual.Proposals = nil
	actual.Outcome.Outcome = "UNKNOWN"
	actual.Outcome.ResponseHash = ""
	return actual, core.ErrReconciliationRequired
}
func TestPrivatePlaytestReconciliationUnknownProviderOutcomeSurvivesRevocationAndRetry(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	runtime := &privatePlaytestLostRuntimeReply{inner: realPythonRuntime(t, p.fixture.validator)}
	engine := p.engine(t, runtime)
	r, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e == nil || r.Knowledge != core.Reconciling || runtime.calls != 1 {
		t.Fatal("lost actual Runtime reply did not remain original-only", r, e, runtime.calls)
	}
	before := privatePlaytestReadReconciliationState(t, p)
	if before.Dispatches != 1 || before.Unknown != 1 || before.Outcomes != 1 || before.Failed != 0 || before.NormalUsed != 1 || before.Held != "1" || before.Aborts != 0 || before.Commits != 0 || before.ProviderReceipts != 0 || before.WalletBalance != 100 || before.WalletHeld != 1 || before.WalletAvailable != 99 {
		t.Fatal("actual unknown dispatch was falsely finalized", before)
	}
	p.revoke(t)
	for i := 0; i < 2; i++ {
		r, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
		if e == nil || r.Knowledge != core.Reconciling {
			t.Fatal("unknown provider original automatically failed or restarted", r, e)
		}
	}
	privatePlaytestAssertOriginalHeld(t, p)
	privatePlaytestAssertPendingRun(t, p, "reconciling")
	if after := privatePlaytestReadReconciliationState(t, p); !reflect.DeepEqual(after, before) || runtime.calls != 1 {
		t.Fatal("unknown provider original was re-purchased or falsely refunded", before, after, runtime.calls)
	}
}

func privatePlaytestResolveCommand(p *privatePlaytestHTTPTurn, label string) core.AbortCommand {
	f := p.fixture
	return core.AbortCommand{Identity: core.Identity(p.location.Identity), DecisionID: f.author.id("decision", label), AbortDecisionID: f.author.id("abortdecision", label), OutboxEventID: f.author.id("event", label), Reason: "FAILED"}
}
func TestPrivatePlaytestReconciliationPreparedRevocationRequiresExplicitOriginalBarrier(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	runtime := &privatePlaytestCountingRuntime{inner: realPythonRuntime(t, f.validator)}
	fault := privatePlaytestInstallReconciliationFault(p, "prepared", func() { p.revoke(t) })
	engine := p.engine(t, runtime)
	first, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if !fault.fired.Load() || first.Knowledge != core.Reconciling || first.Permit != nil || e == nil {
		t.Fatal("prepared acknowledgement loss continued Commit", first, e)
	}
	before := privatePlaytestReadReconciliationState(t, p)
	if before.Dispatches != 2 || before.Succeeded != 2 || before.Prepared != 1 || before.Commits != 0 || before.Aborts != 0 || before.Held != "1" || before.Captured != "0" || before.Released != "0" || before.WalletBalance != 100 || before.WalletHeld != 1 || before.WalletAvailable != 99 {
		t.Fatal("prepared original was not durably open/funded", before)
	}
	for i := 0; i < 2; i++ {
		r, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
		if r.Knowledge != core.Reconciling || r.Snapshot.Prepared == nil || e == nil {
			t.Fatal("automatic Process changed prepared original", r, e)
		}
	}
	privatePlaytestAssertOriginalHeld(t, p)
	privatePlaytestAssertPendingRun(t, p, "reconciling")
	if after := privatePlaytestReadReconciliationState(t, p); !reflect.DeepEqual(after, before) || runtime.calls != 2 {
		t.Fatal("prepared original was automatically re-executed or refunded", before, after, runtime.calls)
	}
	resolved, e := f.coordinator.ResolveCommitOutcome(p.ctx, p.location.Scope, privatePlaytestResolveCommand(p, "prepared-original-resolution"))
	if e != nil || resolved.Knowledge != core.Committed || resolved.Snapshot.BusinessOutcome != "ABORTED" || resolved.Snapshot.AbortReceipt == nil || resolved.Snapshot.Receipt != nil || resolved.Snapshot.HeldUnits != 0 || resolved.Snapshot.ReleasedUnits != 1 {
		t.Fatal("explicit actual original barrier could not prove known noncommit", resolved, e)
	}
	after := privatePlaytestReadReconciliationState(t, p)
	if after.DispatchIdentityJSON != before.DispatchIdentityJSON || after.Aborts != 1 || after.Commits != 0 || after.Settlements != 0 || after.Captured != "0" || after.Released != "1" || after.Held != "0" || after.WalletBalance != 100 || after.WalletHeld != 0 || after.WalletAvailable != 100 {
		t.Fatal("explicit original resolution fabricated commit/dispatch/accounting", before, after)
	}
	replay, e := f.coordinator.ResolveCommitOutcome(p.ctx, p.location.Scope, privatePlaytestResolveCommand(p, "prepared-original-resolution-replay"))
	if e != nil || replay.Snapshot.AbortReceipt == nil || *replay.Snapshot.AbortReceipt != *resolved.Snapshot.AbortReceipt {
		t.Fatal("resolution replay changed exact abort original", replay, e)
	}
}

func TestPrivatePlaytestReconciliationCommittedAcknowledgementLossCannotRefundAfterRevocation(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	runtime := &privatePlaytestCountingRuntime{inner: realPythonRuntime(t, f.validator)}
	fault := privatePlaytestInstallReconciliationFault(p, "commit", func() { p.revoke(t) })
	engine := p.engine(t, runtime)
	first, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if !fault.fired.Load() || first.Knowledge != core.Reconciling || e == nil {
		t.Fatal("actual TxB acknowledgement loss became ordinary success/failure", first, e)
	}
	before := privatePlaytestReadReconciliationState(t, p)
	if before.Dispatches != 2 || before.Succeeded != 2 || before.Commits != 1 || before.Aborts != 0 || before.Settlements != 1 || before.Refunds != 0 || before.WorldEvents != 1 || before.Held != "0" || before.Captured != "1" || before.Released != "0" || before.WalletBalance != 99 || before.WalletHeld != 0 || before.WalletAvailable != 99 {
		t.Fatal("actual committed original was not settled once", before)
	}
	original, e := f.coordinator.InspectOriginalCommit(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || original.Knowledge != core.Committed || original.Snapshot.Receipt == nil || original.Snapshot.BusinessOutcome != "COMMITTED" {
		t.Fatal("read-only original could not locate actual TxB", original, e)
	}
	run := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/runs/"+p.location.Identity.RunID, "", ""), 200)
	if run["status"] != "committed" || run["result"].(map[string]any)["bodyAvailability"] != "revoked" || run["operation"].(map[string]any)["operationId"] != p.accepted["operationId"] {
		t.Fatal("revoked committed original leaked a body or changed identity", run)
	}
	var request struct{ ClientCapabilities json.RawMessage }
	_ = json.Unmarshal(f.launchBody(t), &request)
	plan := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/presentation-read-queries", string(privatePlaytestJSON(t, map[string]any{"runId": p.location.Identity.RunID, "clientCapabilities": request.ClientCapabilities})), ""), 200)
	if plan["kind"] != "unavailable" || plan["reason"] != "revoked" {
		t.Fatal("revocation restored committed content body", plan)
	}
	resolved, e := f.coordinator.ResolveCommitOutcome(p.ctx, p.location.Scope, privatePlaytestResolveCommand(p, "committed-original-resolution"))
	if e != nil || resolved.Knowledge != core.Committed || resolved.Snapshot.Receipt == nil || *resolved.Snapshot.Receipt != *original.Snapshot.Receipt || resolved.Snapshot.AbortReceipt != nil {
		t.Fatal("actual commit was converted to a refund/abort", resolved, e)
	}
	retry, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || retry.Snapshot.Receipt == nil || *retry.Snapshot.Receipt != *original.Snapshot.Receipt {
		t.Fatal("Process retry replaced actual committed original", retry, e)
	}
	if after := privatePlaytestReadReconciliationState(t, p); !reflect.DeepEqual(after, before) || runtime.calls != 2 {
		t.Fatal("committed acknowledgement loss duplicated/refunded actual settlement", before, after, runtime.calls)
	}
}
