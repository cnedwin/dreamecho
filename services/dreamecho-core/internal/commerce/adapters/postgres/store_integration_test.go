//go:build integration

package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	pg "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fixture struct {
	pool              *pgxpool.Pool
	manager           *pg.Manager
	api               *facade.Service
	scope             ports.Scope
	turn, run, commit string
}

func newFixture(t *testing.T, tag string) *fixture {
	t.Helper()
	dsn := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("real disposable Core test database required")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var db string
	if err = pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&db); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(db, "dreamecho_d1_") && !strings.HasPrefix(db, "dreamecho_d0_test_") {
		t.Fatal("refusing non-disposable database")
	}
	manager, err := pg.NewManager(pool, pg.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{pool: pool, manager: manager, api: facade.New(New()), scope: ports.Scope{TenantID: StableID("tenant", tag), PrincipalID: StableID("principal", tag), Region: "commerce-test", InstanceID: StableID("instance", tag), BranchID: StableID("branch", tag)}, turn: StableID("turn", tag), run: StableID("run", tag), commit: StableID("commit", tag)}
	f.within(t, func(ctx context.Context) error {
		tx, _ := pg.Session(ctx)
		s := f.scope
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES ($1,$2,$3)", s.TenantID, s.PrincipalID, s.Region); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id) VALUES ($1,$2,$3,$4)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID); err != nil {
			return err
		}
		return f.addTurn(ctx)
	})
	return f
}
func (f *fixture) scopePG() pg.Scope {
	s := f.scope
	return pg.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
}
func (f *fixture) within(t *testing.T, fn func(context.Context) error) {
	t.Helper()
	k, err := f.manager.Within(context.Background(), f.scopePG(), fn)
	if err != nil || k != pg.Committed {
		t.Fatalf("transaction %s: %v", k, err)
	}
}
func (f *fixture) addTurn(ctx context.Context) error {
	tx, _ := pg.Session(ctx)
	s := f.scope
	if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id,active_turn_id) VALUES ($1,$2,$3,$4,$5,$6)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, f.turn); err != nil {
		return err
	}
	args := []any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, f.turn, f.run}
	if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,input_fingerprint) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", append(args, f.commit, "sha256:"+strings.Repeat("a", 64))...); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7)", args...); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turn_controls(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7)", args...)
	return err
}
func (f *fixture) quote(t *testing.T, units domain.CreditUnits, expires time.Time) ports.Quote {
	t.Helper()
	var q ports.Quote
	f.within(t, func(ctx context.Context) error {
		var err error
		q, err = f.api.QuoteAction(ctx, f.scope, ports.ActionBinding{ActionType: "TURN", TargetID: f.scope.BranchID, ActionFingerprint: "sha256:" + strings.Repeat("a", 64)}, ports.PinnedPrice{Currency: "CREDIT", Version: "sha256:" + strings.Repeat("b", 64), Units: units, ExpiresAt: expires}, expires.Add(-time.Hour))
		return err
	})
	return q
}

func TestRealParallelBranchesCannotOverspendPrincipalWallet(t *testing.T) {
	f := newFixture(t, "parallel-commerce")
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.SeedDevelopmentCredits(ctx, f.scope, "CREDIT", "initial", 10)
		return err
	})
	other := *f
	other.scope.BranchID = StableID("branch", "parallel-other")
	other.turn = StableID("turn", "parallel-other")
	other.run = StableID("run", "parallel-other")
	other.commit = StableID("commit", "parallel-other")
	other.within(t, func(ctx context.Context) error { return other.addTurn(ctx) })
	q1 := f.quote(t, 7, time.Now().Add(time.Hour))
	q2 := other.quote(t, 7, time.Now().Add(time.Hour))
	var wg sync.WaitGroup
	results := make(chan error, 2)
	start := make(chan struct{})
	for i, item := range []*fixture{f, &other} {
		wg.Add(1)
		go func(x *fixture, q ports.Quote) {
			defer wg.Done()
			<-start
			_, err := x.manager.Within(context.Background(), x.scopePG(), func(ctx context.Context) error {
				_, err := x.api.Reserve(ctx, x.scope, x.turn, x.run, []string{q.ID}, 7)
				return err
			})
			results <- err
		}(item, []ports.Quote{q1, q2}[i])
	}
	close(start)
	wg.Wait()
	close(results)
	success, insufficient := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, domain.ErrInsufficientCredits) {
			insufficient++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || insufficient != 1 {
		t.Fatalf("got successes=%d insufficient=%d", success, insufficient)
	}
	f.within(t, func(ctx context.Context) error {
		w, err := f.api.Wallet(ctx, f.scope, "CREDIT")
		if err == nil && (w.Balance != 10 || w.Held != 7 || w.Available != 3) {
			t.Fatalf("cross-branch aggregate: %+v", w)
		}
		return err
	})
}

func TestRealQuoteExpiryAndSingleOriginalAcceptance(t *testing.T) {
	f := newFixture(t, "quote-expiry")
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.SeedDevelopmentCredits(ctx, f.scope, "CREDIT", "initial", 20)
		return err
	})
	expired := f.quote(t, 5, time.Now().Add(-time.Minute))
	_, err := f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error {
		_, err := f.api.Reserve(ctx, f.scope, f.turn, f.run, []string{expired.ID}, 5)
		return err
	})
	if !errors.Is(err, ports.ErrQuoteInvalid) {
		t.Fatalf("accepted expired quote: %v", err)
	}
	q := f.quote(t, 5, time.Now().Add(time.Hour))
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.Reserve(ctx, f.scope, f.turn, f.run, []string{q.ID}, 5)
		return err
	})
	f.within(t, func(ctx context.Context) error {
		r, err := f.api.Reserve(ctx, f.scope, f.turn, f.run, []string{q.ID}, 5)
		if err == nil && r.Held != 5 {
			t.Fatalf("replay: %+v", r)
		}
		return err
	})

	second := f.quote(t, 5, time.Now().Add(time.Hour))
	_, err = f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error {
		tx, _ := pg.Session(ctx)
		_, err := tx.Exec(ctx, `UPDATE dreamecho_commerce.action_quotes SET accepted_turn_id=$7,accepted_run_id=$8 WHERE `+objectWhere+` AND quote_id=$6`, append(scopeArgs(f.scope), second.ID, f.turn, f.run)...)
		return err
	})
	if err == nil {
		t.Fatal("original turn accepted a second price quote")
	}
	// A new original turn on this branch may not reuse the acceptance.
	_, err = f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error {
		_, err := f.api.Reserve(ctx, f.scope, StableID("turn", "other-original"), StableID("run", "other-original"), []string{q.ID}, 5)
		return err
	})
	if !errors.Is(err, ports.ErrQuoteInvalid) {
		t.Fatalf("reused accepted quote: %v", err)
	}
}

func TestRealOpenUnknownOutcomeCannotReleaseByDeadline(t *testing.T) {
	f := newFixture(t, "unknown-release")
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.SeedDevelopmentCredits(ctx, f.scope, "CREDIT", "initial", 9)
		return err
	})
	q := f.quote(t, 9, time.Now().Add(time.Hour))
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.Reserve(ctx, f.scope, f.turn, f.run, []string{q.ID}, 9)
		return err
	})
	knowledge, err := f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error { _, err := f.api.AbortRelease(ctx, f.scope, f.turn, f.run); return err })
	if err == nil || knowledge != pg.KnownNotCommitted {
		t.Fatalf("open release committed: %s %v", knowledge, err)
	}
	f.within(t, func(ctx context.Context) error {
		w, err := f.api.Wallet(ctx, f.scope, "CREDIT")
		if err == nil && (w.Held != 9 || w.Available != 0) {
			t.Fatalf("released unknown outcome: %+v", w)
		}
		return err
	})
}

func TestRealDevelopmentFixtureUsesExact18DigitBalancedUnits(t *testing.T) {
	f := newFixture(t, "exact-credit")
	for n := 0; n < 2; n++ {
		f.within(t, func(ctx context.Context) error {
			w, err := f.api.SeedDevelopmentCredits(ctx, f.scope, "CREDIT", "initial", 999999999999999999)
			if err == nil && w.Balance != 999999999999999999 {
				t.Fatalf("lost exact units: %+v", w)
			}
			return err
		})
	}
	f.within(t, func(ctx context.Context) error {
		tx, _ := pg.Session(ctx)
		var total string
		var count int
		err := tx.QueryRow(ctx, "SELECT sum(units)::text,count(*) FROM dreamecho_commerce.ledger_entries WHERE tenant_id=$1", f.scope.TenantID).Scan(&total, &count)
		if err == nil && (total != "0" || count != 2) {
			t.Fatalf("unbalanced/doubled seed: total=%s entries=%d", total, count)
		}
		return err
	})
}

func TestRealCaptureCommitIsBalancedAndOriginalSettlementReplays(t *testing.T) {
	f := newFixture(t, "capture-commit")
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.SeedDevelopmentCredits(ctx, f.scope, "CREDIT", "initial", 10)
		return err
	})
	q := f.quote(t, 7, time.Now().Add(time.Hour))
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.Reserve(ctx, f.scope, f.turn, f.run, []string{q.ID}, 7)
		return err
	})
	attempt, manifest := StableID("attempt", "capture-commit"), StableID("manifest", "capture-commit")
	f.within(t, func(ctx context.Context) error {
		tx, _ := pg.Session(ctx)
		args := append(scopeArgs(f.scope), f.turn, f.run)
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_memory.manifests(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,manifest_id,context_hash,sealed) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,true)`, append(args, manifest, "sha256:"+strings.Repeat("b", 64))...); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.prepared_commits(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_attempt_id,commit_key,proposal_digest,candidate_ref,source_manifest_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, append(args, attempt, f.commit, "sha256:"+strings.Repeat("b", 64), StableID("candidate", "capture-commit"), manifest)...); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE dreamecho_interaction.turn_controls SET active_commit_attempt_id=$8 WHERE `+objectWhere+` AND turn_id=$6 AND run_id=$7`, append(args, attempt)...)
		return err
	})
	var original ports.Settlement
	f.within(t, func(ctx context.Context) error {
		var err error
		original, err = f.api.Settle(ctx, f.scope, f.turn, f.run, 5)
		if err != nil {
			return err
		}
		if original.Captured != 5 || original.Released != 2 || original.LedgerTransactionID == "" {
			t.Fatalf("settlement: %+v", original)
		}
		tx, _ := pg.Session(ctx)
		args := append(scopeArgs(f.scope), f.turn, f.run)
		if _, err = tx.Exec(ctx, `UPDATE dreamecho_interaction.prepared_commits SET status='COMMITTED' WHERE commit_attempt_id=$1`, attempt); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE dreamecho_interaction.turn_controls SET business_outcome='COMMITTED' WHERE `+objectWhere+` AND turn_id=$6 AND run_id=$7`, args...); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE dreamecho_interaction.runs SET execution_status='COMMITTED' WHERE `+objectWhere+` AND turn_id=$6 AND run_id=$7`, args...); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE dreamecho_world.branches SET revision=1,active_turn_id=NULL WHERE `+objectWhere, scopeArgs(f.scope)...); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_sequence,event_kind,world_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,1,'TURN_COMMITTED',1)`, append(args, StableID("event", "capture-commit"))...); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_operations.outbox(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_type,schema_version,sequence,attempt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'dreamecho.world.event_committed.v1',1,1,1)`, append(args, StableID("event", "outbox-capture-commit"))...); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_interaction.commit_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,receipt_id,commit_key,input_fingerprint,proposal_digest,commit_attempt_id,world_revision_after,user_settlement_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,1,$13)`, append(args, StableID("receipt", "capture-commit"), f.commit, "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64), attempt, original.ID)...)
		return err
	})
	f.within(t, func(ctx context.Context) error {
		replay, err := f.api.Settle(ctx, f.scope, f.turn, f.run, 5)
		if err != nil {
			return err
		}
		if replay != original {
			t.Fatalf("original settlement changed: %+v vs %+v", replay, original)
		}
		inspected, err := f.api.InspectReservation(ctx, f.scope, f.turn, f.run)
		if err != nil {
			return err
		}
		if inspected.SettlementID != original.ID || inspected.CaptureTransactionID != original.LedgerTransactionID || inspected.Captured != 5 || inspected.Released != 2 || inspected.Held != 0 {
			t.Fatalf("settled reservation inspection: %+v", inspected)
		}
		tx, _ := pg.Session(ctx)
		var total, debit string
		var count int
		if err = tx.QueryRow(ctx, `SELECT sum(units)::text,count(*),(-sum(units) FILTER(WHERE units<0))::text FROM dreamecho_commerce.ledger_entries WHERE `+ownerWhere+` AND transaction_id=$4`, append(ownerArgs(f.scope), original.LedgerTransactionID)...).Scan(&total, &count, &debit); err != nil {
			return err
		}
		if total != "0" || count != 2 || debit != "5" {
			t.Fatalf("capture ledger total=%s entries=%d debit=%s", total, count, debit)
		}
		w, err := f.api.Wallet(ctx, f.scope, "CREDIT")
		if err == nil && (w.Balance != 5 || w.Held != 0 || w.Available != 5) {
			t.Fatalf("capture wallet: %+v", w)
		}
		return err
	})
	_, err := f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error { _, err := f.api.Settle(ctx, f.scope, f.turn, f.run, 6); return err })
	if !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("replaced original capture: %v", err)
	}
}

func TestRealAbortReleaseClosesWithStableProofAndNoSecondCredit(t *testing.T) {
	f := newFixture(t, "abort-proof")
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.SeedDevelopmentCredits(ctx, f.scope, "CREDIT", "initial", 8)
		return err
	})
	q := f.quote(t, 8, time.Now().Add(time.Hour))
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.Reserve(ctx, f.scope, f.turn, f.run, []string{q.ID}, 8)
		return err
	})
	var original ports.ReleaseProof
	f.within(t, func(ctx context.Context) error {
		var err error
		original, err = f.api.AbortRelease(ctx, f.scope, f.turn, f.run)
		if err != nil {
			return err
		}
		if original.Released != 8 || original.Held != 0 || original.OperationID == "" {
			t.Fatalf("release proof: %+v", original)
		}
		tx, _ := pg.Session(ctx)
		args := append(scopeArgs(f.scope), f.turn, f.run)
		if _, err = tx.Exec(ctx, `UPDATE dreamecho_interaction.turn_controls SET business_outcome='ABORTED',execution_fence=2 WHERE `+objectWhere+` AND turn_id=$6 AND run_id=$7`, args...); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE dreamecho_interaction.runs SET execution_status='EXPIRED' WHERE `+objectWhere+` AND turn_id=$6 AND run_id=$7`, args...); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE dreamecho_world.branches SET active_turn_id=NULL WHERE `+objectWhere, scopeArgs(f.scope)...); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_interaction.abort_decision_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,abort_decision_id,commit_key,reason,release_operation_id,closed_fence) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'EXPIRED',$10,2)`, append(args, StableID("abort", "abort-proof"), f.commit, original.OperationID)...)
		return err
	})
	f.within(t, func(ctx context.Context) error {
		proof, err := f.api.AbortRelease(ctx, f.scope, f.turn, f.run)
		if err != nil {
			return err
		}
		if proof != original {
			t.Fatalf("release replay: %+v", proof)
		}
		w, err := f.api.Wallet(ctx, f.scope, "CREDIT")
		if err == nil && (w.Balance != 8 || w.Held != 0) {
			t.Fatalf("release credited twice: %+v", w)
		}
		return err
	})
}

func TestRealInspectReservationIsLockedReadOnlySnapshotAndScopeBound(t *testing.T) {
	f := newFixture(t, "inspect-reservation")
	f.within(t, func(ctx context.Context) error {
		_, err := f.api.SeedDevelopmentCredits(ctx, f.scope, "CREDIT", "initial", 12)
		return err
	})
	q := f.quote(t, 7, time.Now().Add(time.Hour))
	var admitted ports.Reservation
	f.within(t, func(ctx context.Context) error {
		var err error
		admitted, err = f.api.Reserve(ctx, f.scope, f.turn, f.run, []string{q.ID}, 7)
		return err
	})
	f.within(t, func(ctx context.Context) error {
		snapshot, err := f.api.InspectReservation(ctx, f.scope, f.turn, f.run)
		if err != nil {
			return err
		}
		if snapshot != admitted || snapshot.Held != 7 || snapshot.Captured != 0 || snapshot.Released != 0 || snapshot.SettlementID != "" {
			t.Fatalf("inspection changed admission: %+v", snapshot)
		}
		snapshot.Held = 0
		snapshot.QuoteID = "changed-copy"
		again, err := f.api.InspectReservation(ctx, f.scope, f.turn, f.run)
		if err != nil {
			return err
		}
		if again != admitted {
			t.Fatalf("snapshot alias mutated reservation: %+v", again)
		}
		after, err := f.api.Wallet(ctx, f.scope, "CREDIT")
		if err != nil {
			return err
		}
		if after.Balance != 12 || after.Held != 7 || after.Available != 5 {
			t.Fatalf("inspection changed wallet: %+v", after)
		}
		tx, _ := pg.Session(ctx)
		var settlementCount, receiptCount, ledgerEntries int
		if err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_commerce.user_settlements),(SELECT count(*) FROM dreamecho_commerce.receipts),(SELECT count(*) FROM dreamecho_commerce.ledger_entries)`).Scan(&settlementCount, &receiptCount, &ledgerEntries); err != nil {
			return err
		}
		if settlementCount != 0 || receiptCount != 0 || ledgerEntries != 2 {
			t.Fatalf("inspection wrote terminal/ledger facts: %d %d %d", settlementCount, receiptCount, ledgerEntries)
		}
		for _, other := range []ports.Scope{{TenantID: f.scope.TenantID, PrincipalID: StableID("principal", "inspect-other"), Region: f.scope.Region, InstanceID: f.scope.InstanceID, BranchID: f.scope.BranchID}, {TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region, InstanceID: f.scope.InstanceID, BranchID: StableID("branch", "inspect-other")}} {
			if _, err = f.api.InspectReservation(ctx, other, f.turn, f.run); !errors.Is(err, ports.ErrNotFound) {
				t.Fatalf("cross-scope inspection exposed reservation: %v", err)
			}
		}
		return nil
	})
	free := newFixture(t, "inspect-free")
	free.within(t, func(ctx context.Context) error {
		if _, err := free.api.Reserve(ctx, free.scope, free.turn, free.run, nil, 0); err != nil {
			return err
		}
		_, err := free.api.InspectReservation(ctx, free.scope, free.turn, free.run)
		if !errors.Is(err, ports.ErrNotFound) {
			t.Fatalf("missing reservation became zero proof: %v", err)
		}
		return nil
	})
	rollback := errors.New("zero settlement snapshot rollback")
	_, err := f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error {
		if _, err := f.api.InspectReservation(ctx, f.scope, f.turn, f.run); err != nil {
			return err
		}
		st, err := f.api.Settle(ctx, f.scope, f.turn, f.run, 0)
		if err != nil {
			return err
		}
		snapshot, err := f.api.InspectReservation(ctx, f.scope, f.turn, f.run)
		if err != nil {
			return err
		}
		if snapshot.SettlementID != st.ID || snapshot.SettlementID == "" || snapshot.CaptureTransactionID != "" || snapshot.Captured != 0 || snapshot.Released != 7 || snapshot.Held != 0 {
			t.Fatalf("zero settlement lost actual identity: %+v", snapshot)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("zero settlement snapshot: %v", err)
	}
}

func TestRealValidateQuoteLocksPriceMetadataUntilSharedTransactionEnds(t *testing.T) {
	f := newFixture(t, "validate-quote-lock")
	q := f.quote(t, 3, time.Now().Add(time.Hour))
	acquired := make(chan error, 1)
	finished := make(chan error, 1)
	release := make(chan struct{})
	go func() {
		_, err := f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error {
			_, err := f.api.ValidateQuote(ctx, f.scope, q.ID, q.Binding, q.Currency, q.PriceVersion, time.Now())
			acquired <- err
			if err != nil {
				return err
			}
			<-release
			return nil
		})
		finished <- err
	}()
	if err := <-acquired; err != nil {
		close(release)
		<-finished
		t.Fatal(err)
	}
	_, secondErr := f.manager.Within(context.Background(), f.scopePG(), func(ctx context.Context) error {
		_, err := f.api.ValidateQuote(ctx, f.scope, q.ID, q.Binding, q.Currency, q.PriceVersion, time.Now())
		return err
	})
	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	var server *pgconn.PgError
	if !errors.As(secondErr, &server) || server.Code != "55P03" {
		t.Fatalf("quote validation did not retain metadata lock: %v", secondErr)
	}
}
