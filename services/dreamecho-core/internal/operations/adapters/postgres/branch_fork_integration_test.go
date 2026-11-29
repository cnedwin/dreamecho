//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

type branchForkCommitAckFault struct {
	inner ports.UnitOfWork
	fired atomic.Bool
}

func (f *branchForkCommitAckFault) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	inserted := false
	k, e := f.inner.Within(ctx, s, func(txctx context.Context) error {
		count := func() (int, error) {
			if s.InstanceID == "" {
				return 0, nil
			}
			tx, _ := platform.Session(txctx)
			var n int
			e := tx.QueryRow(txctx, `SELECT count(*)FROM dreamecho_world.branch_fork_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID).Scan(&n)
			return n, e
		}
		before, e := count()
		if e != nil {
			return e
		}
		if e = fn(txctx); e != nil {
			return e
		}
		after, e := count()
		inserted = after > before
		return e
	})
	if e == nil && k == domain.Committed && inserted && f.fired.CompareAndSwap(false, true) {
		return domain.Reconciling, core.ErrReconciliationRequired
	}
	return k, e
}

// This uses the existing deterministic local fixture Runtime and real original
// TxA/TxB/ledger paths. It is not a model-quality or production acceptance test.
func TestBranchForkActualEventTenPrefixPreservesMetricOriginalAndRejectsParentEleven(t *testing.T) {
	testBranchForkActualTenPrefix(t, false)
}

// Only the first complete mount uses production-default statement/transaction
// budgets. Remaining lifecycle assertions retain the existing HTTP fixture.
func TestBranchForkDefaultBudgetMountActualPostgres(t *testing.T) {
	testBranchForkActualTenPrefix(t, true)
}

func testBranchForkActualTenPrefix(t *testing.T, defaultMountBudget bool) {
	a := newTwoPublicSceneHTTPWithPolicy(t, recentV5Policy, func(c *core.Config) { c.CommittedExperienceCaptureEnabled = true })
	a.launchWorld(t)
	a.seed(t)
	root := a.scope
	_, e := a.f.bootstrap.Within(context.Background(), platform.Scope{TenantID: root.TenantID, PrincipalID: root.PrincipalID, Region: root.Region, InstanceID: root.InstanceID, BranchID: root.BranchID}, func(ctx context.Context) error {
		_, e := a.f.author.config.Commerce.SeedDevelopmentCredits(ctx, commerce.Scope(root), "CREDIT", "branch-fork-test-extra-credits", 1000)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	option := a.template["options"].([]any)[0].(map[string]any)["optionId"]
	a.run(t, twoSceneTurnWithPolicy(t, a, recentV5Policy, map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": option}, 0, "branch_prefix_01"))
	for n := 1; n < 10; n++ {
		a.run(t, twoSceneTurnWithPolicy(t, a, recentV5Policy, map[string]any{"type": "say", "text": fmt.Sprintf("Actual accepted prefix %d", n+1)}, n, fmt.Sprintf("branch_prefix_%02d", n+1)))
	}
	path := "/api/dreamecho/v1/world-instances/" + root.InstanceID + "/timeline-branches"
	request := privatePlaytestJSON(t, map[string]any{"fromBranchId": root.BranchID, "forkAtEventSequence": 10, "expectedWorldRevision": 10})
	a14StartFunctionProfile(t, a.f.author.pool)
	before := branchForkFinancialRows(t, a)
	originalUOW := a.f.fault.inner
	if defaultMountBudget {
		manager, e := platform.NewManager(a.f.author.loginPool, platform.DefaultOptions())
		if e != nil {
			t.Fatal(e)
		}
		a.f.fault.inner = observedHTTPUnitOfWork{composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(manager), a.f.identity, time.Now), t}
	}
	started := time.Now()
	firstResponse := a.f.player.call("POST", path, string(request), "branch_fork_event_ten_01")
	a.f.fault.inner = originalUOW
	t.Logf("A14 first mount HTTP elapsed=%s production_default_budget=%v", time.Since(started), defaultMountBudget)
	created := privatePlaytestHTTPValue(t, firstResponse, 201)
	child := created["branchId"].(string)
	if child == root.BranchID || created["parentBranchId"] != root.BranchID || created["forkEventSequence"] != float64(10) || created["worldRevision"] != float64(10) {
		t.Fatal("fork did not preserve exact original identity", created)
	}
	if after := branchForkFinancialRows(t, a); after != before {
		t.Fatal("fork changed money/provider/turn work", before, after)
	}
	var localEvents, localTurns, actualAcquisitions int
	var trust, metricRevision, inheritedRevision uint64
	var basisBranch string
	e = a.f.author.pool.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_world.events WHERE instance_id=$1 AND branch_id=$2),(SELECT count(*)FROM dreamecho_interaction.turns WHERE instance_id=$1 AND branch_id=$2),(SELECT count(*)FROM dreamecho_memory.acquisitions WHERE instance_id=$1 AND branch_id=$2),(SELECT value FROM dreamecho_world.runtime_relationship_metrics WHERE instance_id=$1 AND branch_id=$2),(SELECT revision FROM dreamecho_world.runtime_relationship_metrics WHERE instance_id=$1 AND branch_id=$2),(SELECT inherited_revision FROM dreamecho_world.runtime_relationship_metrics WHERE instance_id=$1 AND branch_id=$2),(SELECT inherited_rule_event_branch_id FROM dreamecho_world.runtime_relationship_metrics WHERE instance_id=$1 AND branch_id=$2)`, root.InstanceID, child).Scan(&localEvents, &localTurns, &actualAcquisitions, &trust, &metricRevision, &inheritedRevision, &basisBranch)
	if e != nil || localEvents != 0 || localTurns != 0 || actualAcquisitions != 0 || trust != 55 || metricRevision != 1 || inheritedRevision != 1 || basisBranch != root.BranchID {
		t.Fatal("fork fabricated work/observations or lost exact metric version", localEvents, localTurns, actualAcquisitions, trust, metricRevision, inheritedRevision, basisBranch, e)
	}
	parentNext := twoSceneTurnWithPolicy(t, a, recentV5Policy, map[string]any{"type": "say", "text": "Parent event eleven must stay outside the saved prefix"}, 10, "branch_parent_11")
	a.run(t, parentNext)
	afterParent := branchForkFinancialRows(t, a)
	replay := privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(request), "branch_fork_event_ten_01"), 201)
	if string(privatePlaytestJSON(t, replay)) != string(privatePlaytestJSON(t, created)) {
		t.Fatal("exact original retry was replaced after parent advanced")
	}
	entry := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+root.InstanceID+"/entry-view?branchId="+child, "", ""), 200)
	if entry["kind"] != "available" || entry["worldRevision"] != float64(10) || entry["binding"].(map[string]any)["scope"].(map[string]any)["branchId"] != child {
		t.Fatal("child entry used root scope or later root state", entry)
	}
	var prefixSource, futureSource string
	e = a.f.author.pool.QueryRow(context.Background(), `SELECT(SELECT source_id FROM dreamecho_world.committed_experience_observations WHERE instance_id=$1 AND branch_id=$2 AND event_sequence=10 AND experience_kind='player_input'LIMIT 1),(SELECT source_id FROM dreamecho_world.committed_experience_observations WHERE instance_id=$1 AND branch_id=$2 AND event_sequence=11 AND experience_kind='player_input'LIMIT 1)`, root.InstanceID, root.BranchID).Scan(&prefixSource, &futureSource)
	if e != nil {
		t.Fatal(e)
	}
	actor := entry["projection"].(map[string]any)["characters"].([]any)[0].(map[string]any)["characterId"].(string)
	childScope := platform.Scope{TenantID: root.TenantID, PrincipalID: root.PrincipalID, Region: root.Region, InstanceID: root.InstanceID, BranchID: child, ObserverID: actor}
	_, e = a.f.bootstrap.Within(context.Background(), childScope, func(ctx context.Context) error {
		s := memory.Scope{TenantID: root.TenantID, PrincipalID: root.PrincipalID, Region: root.Region, InstanceID: root.InstanceID, BranchID: child}
		if _, e := a.f.author.config.Memory.ReadSourceBody(ctx, s, prefixSource); e != nil {
			return e
		}
		if _, e := a.f.author.config.Memory.ReadSourceBody(ctx, s, futureSource); !errors.Is(e, memory.ErrNotFound) {
			t.Fatalf("parent event eleven readable in child: %v", e)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	// A second real branch contains a synthetic private source fixture. It never
	// becomes a source, acquisition or body in its sibling's inherited prefix.
	siblingReq := privatePlaytestJSON(t, map[string]any{"fromBranchId": root.BranchID, "forkAtEventSequence": 0, "expectedWorldRevision": 11})
	sibling := privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(siblingReq), "branch_fork_sibling_zero_01"), 201)["branchId"].(string)
	secretID := a.f.author.id("source", "branch-sibling-private-fixture")
	secret := "Synthetic private sibling statement"
	sum := sha256.Sum256([]byte(secret))
	siblingScope := childScope
	siblingScope.BranchID = sibling
	_, e = a.f.bootstrap.Within(context.Background(), siblingScope, func(ctx context.Context) error {
		_, e := a.f.author.config.Memory.CreateInputSource(ctx, memory.Scope{TenantID: root.TenantID, PrincipalID: root.PrincipalID, Region: root.Region, InstanceID: root.InstanceID, BranchID: sibling}, memory.InputSource{SourceID: secretID, Kind: "message", ObserverID: actor, BodyHash: "sha256:" + hex.EncodeToString(sum[:]), Text: secret})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	_, e = a.f.bootstrap.Within(context.Background(), childScope, func(ctx context.Context) error {
		_, e := a.f.author.config.Memory.ReadSourceBody(ctx, memory.Scope{TenantID: root.TenantID, PrincipalID: root.PrincipalID, Region: root.Region, InstanceID: root.InstanceID, BranchID: child}, secretID)
		if !errors.Is(e, memory.ErrNotFound) {
			t.Fatalf("sibling private body crossed prefix: %v", e)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	// A lost acknowledgement after the ACTUAL fork COMMIT recovers this exact
	// original key. It must not mint another branch, model job or reservation.
	ack := &branchForkCommitAckFault{inner: a.f.fault.inner}
	a.f.fault.inner = ack
	unknownReq := privatePlaytestJSON(t, map[string]any{"fromBranchId": root.BranchID, "forkAtEventSequence": 10, "expectedWorldRevision": 11})
	if response := a.f.player.call("POST", path, string(unknownReq), "branch_fork_unknown_ack_01"); response.Code != 503 || !ack.fired.Load() {
		t.Fatal("real fork acknowledgement fault not reached", response.Code, response.Body.String())
	}
	recovered := privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(unknownReq), "branch_fork_unknown_ack_01"), 201)
	a.f.fault.inner = originalUOW
	if recovered["forkEventSequence"] != float64(10) {
		t.Fatal("original fork did not recover")
	}
	if after := branchForkFinancialRows(t, a); after != afterParent {
		t.Fatal("fork created non-fork business work", afterParent, after)
	}
	// Exercise the saved child's NEXT actual TxA/TxB and strict private-entry
	// reader without rewriting the root WorldInstance or cloning prior receipts.
	a.scope.BranchID = child
	a14ResetQueryTrace()
	a.run(t, twoSceneTurnWithPolicy(t, a, recentV5Policy, map[string]any{"type": "say", "text": "Continue the saved child prefix"}, 10, "branch_child_next_11"))
	var rootRevision, childRevision uint64
	e = a.f.author.pool.QueryRow(context.Background(), `SELECT(SELECT revision FROM dreamecho_world.branches WHERE instance_id=$1 AND branch_id=$2),(SELECT revision FROM dreamecho_world.branches WHERE instance_id=$1 AND branch_id=$3)`, root.InstanceID, root.BranchID, child).Scan(&rootRevision, &childRevision)
	if e != nil || rootRevision != 11 || childRevision != 11 {
		t.Fatal("child continuation changed the parent", rootRevision, childRevision, e)
	}
	// Actual revocation invalidates the child's certificate and OLD manifest.
	// Recent first-acquisition permissions are permanent identities: an attempted
	// regrant must be rejected rather than restoring the old acquisition.
	parentActorScope := childScope
	parentActorScope.BranchID = root.BranchID
	_, e = a.f.bootstrap.Within(context.Background(), parentActorScope, func(ctx context.Context) error {
		s := memory.Scope{TenantID: root.TenantID, PrincipalID: root.PrincipalID, Region: root.Region, InstanceID: root.InstanceID, BranchID: root.BranchID}
		ref, e := a.f.author.config.Memory.ReadSource(ctx, s, prefixSource)
		if e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		manifest := privatePlaytestJSON(t, map[string]any{"sources": []any{ref}})
		var current bool
		if e = tx.QueryRow(ctx, `SELECT dreamecho_memory.branch_fork_original_manifest_current($1,$2,$3,$4,$5,$6::jsonb)`, root.TenantID, root.PrincipalID, root.Region, root.InstanceID, root.BranchID, manifest).Scan(&current); e != nil || !current {
			t.Fatalf("original manifest did not start current: %v", e)
		}
		var grant []byte
		var firstMarker int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.recent_first_acquisitions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND source_id=$6 AND observer_id=$7 AND purpose='character_response'`, root.TenantID, root.PrincipalID, root.Region, root.InstanceID, root.BranchID, prefixSource, actor).Scan(&firstMarker); e != nil {
			return e
		}
		if firstMarker != 1 {
			t.Fatal("actual recent first-acquisition marker missing")
		}
		if e = tx.QueryRow(ctx, `SELECT to_jsonb(g)FROM dreamecho_memory.source_grants g WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND source_id=$6 AND observer_id=$7 AND purpose='character_response'AND permission='generation.use'`, root.TenantID, root.PrincipalID, root.Region, root.InstanceID, root.BranchID, prefixSource, actor).Scan(&grant); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `DELETE FROM dreamecho_memory.source_grants WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND source_id=$6 AND observer_id=$7 AND purpose='character_response'AND permission='generation.use'`, root.TenantID, root.PrincipalID, root.Region, root.InstanceID, root.BranchID, prefixSource, actor); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "SAVEPOINT a14_regrant_probe"); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_grants SELECT *FROM jsonb_populate_record(NULL::dreamecho_memory.source_grants,$1::jsonb)`, grant)
		var denied *pgconn.PgError
		if !errors.As(e, &denied) || denied.Code != "23514" || denied.Message != "Recent first permission/acquisition cannot be recreated or widened" {
			t.Fatalf("recent first permission was recreated: %v", e)
		}
		if _, e = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT a14_regrant_probe"); e != nil {
			return e
		}
		var permissions int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.source_grants WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND source_id=$6 AND observer_id=$7 AND purpose='character_response' AND permission='generation.use'`, root.TenantID, root.PrincipalID, root.Region, root.InstanceID, root.BranchID, prefixSource, actor).Scan(&permissions); e != nil {
			return e
		}
		if permissions != 0 {
			t.Fatal("regrant probe restored revoked permission")
		}
		if e = tx.QueryRow(ctx, `SELECT dreamecho_memory.branch_fork_original_manifest_current($1,$2,$3,$4,$5,$6::jsonb)`, root.TenantID, root.PrincipalID, root.Region, root.InstanceID, root.BranchID, manifest).Scan(&current); e != nil || current {
			t.Fatalf("regrant revived old manifest: %v", e)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	_, e = a.f.bootstrap.Within(context.Background(), childScope, func(ctx context.Context) error {
		_, e := a.f.author.config.Memory.ReadSourceBody(ctx, memory.Scope{TenantID: root.TenantID, PrincipalID: root.PrincipalID, Region: root.Region, InstanceID: root.InstanceID, BranchID: child}, prefixSource)
		if e == nil {
			t.Fatal("parent revoke/regrant revived an old child source certificate")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

type branchForkFinancial struct{ turns, reservations, settlements, dispatches int }

func branchForkFinancialRows(t *testing.T, a *authoredChoiceHTTP) branchForkFinancial {
	t.Helper()
	var v branchForkFinancial
	e := a.f.author.pool.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_interaction.turns WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_commerce.reservations WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&v.turns, &v.reservations, &v.settlements, &v.dispatches)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
