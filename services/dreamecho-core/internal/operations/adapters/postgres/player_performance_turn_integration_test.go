//go:build integration

package postgres_test

import (
	"context"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
)

// Initial raw storage RED. Financial/admission assertions are added before this
// slice can claim behavior GREEN; namespace presence alone is not acceptance.
func TestCorePlayerRetailStorageRawClosureAndRLS(t *testing.T) {
	f := newScopedFixture(t, false, "player-retail-world-storage")
	for _, name := range []string{"player_turn_admissions", "player_turn_quota_allocations", "player_turn_quota_mutations"} {
		var enforced bool
		e := f.pool.QueryRow(context.Background(), `SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE oid=$1::regclass`, "dreamecho_commerce."+name).Scan(&enforced)
		if e != nil || !enforced {
			t.Fatalf("World retail storage requires actual owner RLS %s: %v", name, e)
		}
	}
	p := newPlayerRetailFixture(t, "player-retail-raw-closure")
	request := p.request(t, p.quote, "raw-closure-input")
	c := p.op.command("raw-unfunded-turn")
	c.ExpectedRevision = 0
	var captured struct {
		ClientMessageID string          `json:"clientMessageId"`
		Intent          json.RawMessage `json:"intent"`
	}
	if json.Unmarshal(request, &captured) != nil {
		t.Fatal("captured raw request")
	}
	c.ClientMessageID = captured.ClientMessageID
	c.RequestJSON = request
	c.IntentJSON = captured.Intent
	c.Locale = "en-US"
	c.Identity.InputFingerprint, _ = core.RequestFingerprint(p.scope, c)
	quoteID := p.quote["quote"].(map[string]any)["metadata"].(map[string]any)["quoteId"].(string)
	before := retailFinancialCounts(t, p.player)
	k, e := p.op.config.UnitOfWork.Within(context.Background(), p.scope, func(ctx context.Context) error {
		if _, e := p.op.config.Memory.LockGovernance(ctx, memory.Scope(p.scope)); e != nil {
			return e
		}
		branch, e := p.op.config.World.LockBranch(ctx, world.Scope(p.scope))
		if e != nil {
			return e
		}
		authority, e := p.op.config.Store.Authority(ctx, p.scope, true)
		if e != nil {
			return e
		}
		intent := performanceCanonical(t, json.RawMessage(c.IntentJSON))
		if _, e = p.op.config.Memory.CreateInputSource(ctx, memory.Scope(p.scope), memory.InputSource{SourceID: c.InputSourceID, Kind: "message", Text: intent, BodyHash: digest(intent)}); e != nil {
			return e
		}
		_, e = p.op.config.Interaction.Accept(ctx, interaction.Scope(p.scope), interaction.Admission{Identity: c.Identity, OperationID: c.OperationID, ClientMessageID: c.ClientMessageID, IdempotencyKey: c.IdempotencyKey, ExpectedRevision: 0, AcceptedRevision: 0, RetailQuoteID: quoteID, ReservedUnits: 7, InputSourceID: c.InputSourceID, Locale: c.Locale, AuthorityGeneration: authority.Generation, Fence: c.Fence})
		if e != nil {
			return e
		}
		return p.op.config.World.SetActiveTurn(ctx, world.Scope(p.scope), branch.Revision, "", c.Identity.TurnID)
	})
	var pgerr *pgconn.PgError
	if e == nil || k != core.KnownNotCommitted || !errors.As(e, &pgerr) || pgerr.Code != "23503" || pgerr.ConstraintName != "turn_admission_exact_retail_quote" {
		t.Fatalf("raw unfunded World retail original must fail actual deferred exact funding FK: knowledge=%v error=%v pg=%+v", k, e, pgerr)
	}
	if before != retailFinancialCounts(t, p.player) {
		t.Fatal("failed raw admission left financial or turn state")
	}
	decodeContentHTTP(t, p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(request), "player_retail_raw_valid_01"), 202)
	before = retailFinancialCounts(t, p.player)
	for _, test := range []struct{ name, sql string }{
		{"immutable-admission", `UPDATE dreamecho_commerce.player_turn_admissions SET route_json='{}',route_hash=dreamecho_commerce.performance_account_raw_hash('{}')`},
		{"no-forged-terminal", `INSERT INTO dreamecho_commerce.player_turn_terminal_proofs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,terminal_kind,receipt_id)SELECT tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,'ABORTED','de_abort_00000000000000000000000000'FROM dreamecho_commerce.player_turn_admissions`},
		{"no-early-quota-use", `UPDATE dreamecho_commerce.player_turn_quota_allocations SET allocation_state='USED'`},
		{"no-counter-reset", `UPDATE dreamecho_commerce.performance_quota_buckets SET hard_reserved=0,counter_revision=counter_revision+1`},
		{"no-release-without-receipt", `UPDATE dreamecho_commerce.reservations SET held_units=0,released_units=reserved_units`},
	} {
		t.Run(test.name, func(t *testing.T) {
			k, e := p.op.config.UnitOfWork.Within(context.Background(), p.scope, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				_, e := tx.Exec(ctx, test.sql)
				return e
			})
			if e == nil || k != core.KnownNotCommitted {
				t.Fatal("raw mutation committed without actual World closure", k, e)
			}
			if before != retailFinancialCounts(t, p.player) {
				t.Fatal("rejected raw mutation changed resource counts")
			}
		})
	}
	wrong := p.scope
	wrong.BranchID = p.op.id("branch", "foreign-world-retail")
	k, e = p.op.config.UnitOfWork.Within(context.Background(), wrong, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var rows int
		if e := tx.QueryRow(ctx, `SELECT count(*)FROM dreamecho_commerce.player_turn_admissions`).Scan(&rows); e != nil {
			return e
		}
		if rows != 0 {
			t.Fatal("different World read actual retail original", rows)
		}
		return nil
	})
	if e != nil || k != core.Committed {
		t.Fatal("actual different-World RLS", k, e)
	}
}

// Genuine published offer -> explicit PLAYER grant -> public retail quote ->
// actual World turn request. It cannot pass by merely declaring the new tables.
func TestCorePlayerRetailTxAAcceptsOneActualQuote(t *testing.T) {
	p := newPlayerRetailFixture(t, "player-retail-paid-turn")
	q := p.quote["quote"].(map[string]any)
	metadata := q["metadata"].(map[string]any)
	terms := q["terms"].(map[string]any)
	var input map[string]any
	if json.Unmarshal(p.input, &input) != nil {
		t.Fatal("actual input")
	}
	request := map[string]any{"clientMessageId": p.op.id("clientmsg", "player-retail-input"), "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "performance_quote", "quoteId": metadata["quoteId"], "quoteTag": metadata["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": digest(performanceCanonical(t, terms["task"]))}, "intent": input["intent"], "locale": "en-US"}
	raw, _ := json.Marshal(request)
	if loadHTTPValidator(t).Validate("#/$defs/CreateTurnRequest", raw) != nil {
		t.Fatal("actual request violates approved D0")
	}
	reply := p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(raw), "player_retail_paid_turn_01")
	if reply.Code != 202 {
		t.Fatalf("actual PLAYER retail TxA requires202, got%d: %s", reply.Code, reply.Body.String())
	}
	var admissions, reservations, holds, allocations int
	var held string
	var route string
	e := p.op.pool.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1 AND principal_id=$2),(SELECT count(*)FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2),(SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND principal_id=$2),(SELECT count(*)FROM dreamecho_commerce.player_turn_quota_allocations WHERE tenant_id=$1 AND principal_id=$2),(SELECT coalesce(sum(held_units),0)::text FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND principal_id=$2),(SELECT route_json FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1 AND principal_id=$2)`, p.scope.TenantID, p.scope.PrincipalID).Scan(&admissions, &reservations, &holds, &allocations, &held, &route)
	if e != nil || admissions != 1 || reservations != 1 || holds != 1 || allocations != 2 || held != "7" {
		t.Fatal("one actual World hold+complete day/month quota required", admissions, reservations, holds, allocations, held, e)
	}
	if route != string(p.logicalRoute(t)) {
		t.Fatal("accepted logical route differs from actual policy/selected offer")
	}
	frozen := route
	t.Run("original-before-current-policy", func(t *testing.T) {
		before := retailFinancialCounts(t, p.player)
		var changed map[string]any
		if json.Unmarshal([]byte(performanceCanonical(t, p.definition)), &changed) != nil {
			t.Fatal("policy copy")
		}
		changed["models"].([]any)[0].(map[string]any)["label"].(map[string]any)["en"] = "Later configured model label is not the admitted route"
		update, _ := json.Marshal(map[string]any{"definition": changed})
		meta := policyMetadata(p.policy)
		policyProof(t, contentRevisionCall(p.op, "PUT", "/api/dreamecho/v1/performance-policies/"+meta["policyId"].(string), update, "player_retail_policy_after_accept_02", meta["etag"].(string)), 200)
		repeated := p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(raw), "player_retail_paid_turn_01")
		if repeated.Code != 202 || repeated.Body.String() != reply.Body.String() {
			t.Fatal("exact original was repriced or rerouted", repeated.Code, repeated.Body.String())
		}
		var different map[string]any
		json.Unmarshal(raw, &different)
		different["locale"] = "zh-CN"
		conflict, _ := json.Marshal(different)
		if w := p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(conflict), "player_retail_paid_turn_01"); w.Code != 409 {
			t.Fatal("changed captured request reused original", w.Code, w.Body.String())
		}
		if before != retailFinancialCounts(t, p.player) {
			t.Fatal("original read changed money/quota/turn resources")
		}
		if e = p.op.pool.QueryRow(context.Background(), `SELECT route_json FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1 AND principal_id=$2`, p.scope.TenantID, p.scope.PrincipalID).Scan(&route); e != nil || route != frozen {
			t.Fatal("inflight route changed with current policy", route, e)
		}
	})
	t.Run("known-negative-releases-once", func(t *testing.T) {
		accepted := decodeContentHTTP(t, reply, 202)
		run := accepted["runId"].(string)
		before := retailFinancialCounts(t, p.player)
		cancel := p.player.call("POST", "/api/dreamecho/v1/runs/"+run+"/cancellations", `{"reason":"user_requested"}`, "player_retail_cancel_original_01")
		if cancel.Code != 200 {
			t.Fatal("actual known-negative closure failed", cancel.Code, cancel.Body.String())
		}
		if decodeContentHTTP(t, cancel, 200)["status"] != "cancelled" {
			t.Fatal("actual cancellation not terminal")
		}
		var held, captured, released string
		var reservedQuota, usedQuota, ended, aborts, dispatches, settlements int
		e = p.op.pool.QueryRow(context.Background(), `SELECT(SELECT held_units::text FROM dreamecho_commerce.reservations WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.reservations WHERE tenant_id=$1),(SELECT released_units::text FROM dreamecho_commerce.reservations WHERE tenant_id=$1),(SELECT coalesce(sum(hard_reserved),0)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1),(SELECT coalesce(sum(hard_used),0)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.player_turn_quota_allocations WHERE tenant_id=$1 AND allocation_state='RELEASED'),(SELECT count(*)FROM dreamecho_interaction.abort_decision_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.dispatch_bindings WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1)`, p.scope.TenantID).Scan(&held, &captured, &released, &reservedQuota, &usedQuota, &ended, &aborts, &dispatches, &settlements)
		if e != nil || held != "0" || captured != "0" || released != "7" || reservedQuota != 0 || usedQuota != 0 || ended != 2 || aborts != 1 || dispatches != 0 || settlements != 0 {
			t.Fatal("known-negative must release sole wallet hold and both quota allocations without provider/capture", held, captured, released, reservedQuota, usedQuota, ended, aborts, dispatches, settlements, e)
		}
		after := retailFinancialCounts(t, p.player)
		if before != after {
			t.Fatal("known-negative created another wallet/quote/turn/counter")
		}
		repeated := p.player.call("POST", "/api/dreamecho/v1/runs/"+run+"/cancellations", `{"reason":"user_requested"}`, "player_retail_cancel_original_01")
		if repeated.Code != 200 || repeated.Body.String() != cancel.Body.String() || after != retailFinancialCounts(t, p.player) {
			t.Fatal("negative original released twice", repeated.Code, repeated.Body.String())
		}
		replay := p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(raw), "player_retail_paid_turn_01")
		if replay.Code != 202 || replay.Body.String() != reply.Body.String() || after != retailFinancialCounts(t, p.player) {
			t.Fatal("terminal admission original restarted work", replay.Code, replay.Body.String())
		}
	})
}
