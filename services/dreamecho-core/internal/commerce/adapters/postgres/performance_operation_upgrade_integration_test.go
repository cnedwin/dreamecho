//go:build integration

package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/commerce/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func operationUpgradeReceipt(t *testing.T, parent *pgxpool.Pool, name string, oid uint32) {
	t.Helper()
	directory, nonce := os.Getenv("DREAMECHO_CORE_FIXTURE_RECEIPTS"), os.Getenv("DREAMECHO_CORE_FIXTURE_NONCE")
	if directory == "" && nonce == "" {
		return
	}
	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(nonce) || !regexp.MustCompile(`^(dreamecho_grant_|dreamecho_d1_commerce_)[0-9a-f]{16}$`).MatchString(name) {
		t.Fatal("owned upgrade receipt required")
	}
	for p := directory; ; p = filepath.Dir(p) {
		info, e := os.Lstat(p)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatal("plain owned receipt directory required")
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	var parentName string
	var parentOID uint32
	if e := parent.QueryRow(context.Background(), `SELECT current_database(),(SELECT oid FROM pg_database WHERE datname=current_database())`).Scan(&parentName, &parentOID); e != nil || !strings.HasPrefix(parentName, "dreamecho_d1_") || parentOID == 0 {
		t.Fatal("owned parent required", e)
	}
	kind, suffix := "dreamecho.core-test.fixture-intent.v1", ".pending.json"
	value := map[string]any{"name": name, "parentName": parentName, "parentOID": parentOID, "nonce": nonce}
	if oid != 0 {
		kind, suffix = "dreamecho.core-test.fixture.v1", ".complete.json"
		value["actualOID"] = oid
	}
	value["kind"] = kind
	raw, e := json.Marshal(value)
	if e != nil || len(raw) > 4096 {
		t.Fatal(e)
	}
	file, e := os.OpenFile(filepath.Join(directory, name+suffix), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		t.Fatal(e)
	}
	n, e := file.Write(raw)
	if e == nil && n != len(raw) {
		e = io.ErrShortWrite
	}
	if e == nil {
		e = file.Sync()
	}
	closeError := file.Close()
	if e != nil || closeError != nil {
		t.Fatal("durable owned upgrade receipt required", e, closeError)
	}
}

func TestPerformanceOperationStorageLegacyIdentityBackfillPreservesAllMoneyRows(t *testing.T) {
	parent := performanceStorageAdmin(t)
	var random [8]byte
	if _, e := rand.Read(random[:]); e != nil {
		t.Fatal(e)
	}
	name := "dreamecho_grant_" + hex.EncodeToString(random[:])
	quoted := pgx.Identifier{name}.Sanitize()
	operationUpgradeReceipt(t, parent, name, 0)
	if _, e := parent.Exec(context.Background(), "CREATE DATABASE "+quoted); e != nil {
		t.Fatal(e)
	}
	var oid, owner uint32
	if e := parent.QueryRow(context.Background(), `SELECT oid,datdba FROM pg_database WHERE datname=$1`, name).Scan(&oid, &owner); e != nil {
		t.Fatal(e)
	}
	operationUpgradeReceipt(t, parent, name, oid)
	config := parent.Config().Copy()
	config.ConnConfig.Database = name
	pool, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		pool.Close()
		var actualOID, actualOwner uint32
		if e := parent.QueryRow(context.Background(), `SELECT oid,datdba FROM pg_database WHERE datname=$1`, name).Scan(&actualOID, &actualOwner); e != nil || actualOID != oid || actualOwner != owner {
			t.Errorf("owned upgrade identity changed: %v", e)
			return
		}
		if _, e := parent.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH(FORCE)"); e != nil {
			t.Error(e)
		}
	})
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	files, e := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if e != nil {
		t.Fatal(e)
	}
	sort.Strings(files)
	tx, e := pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	for _, file := range files {
		if filepath.Base(file) >= "0036_" {
			break
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(context.Background(), string(raw)); e != nil {
			t.Fatal(filepath.Base(file), e)
		}
	}
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	manager, e := platform.NewManager(pool, platform.DefaultOptions())
	if e != nil {
		t.Fatal(e)
	}
	tag := "upgrade-" + hex.EncodeToString(random[:])
	f := &fixture{pool: pool, manager: manager, api: facade.New(New()), scope: ports.Scope{TenantID: StableID("tenant", tag), PrincipalID: StableID("principal", tag), Region: "legacy-upgrade", InstanceID: StableID("instance", tag), BranchID: StableID("branch", tag)}, turn: StableID("turn", tag), run: StableID("run", tag), commit: StableID("commit", tag)}
	f.within(t, func(ctx context.Context) error {
		session, _ := platform.Session(ctx)
		if _, e := session.Exec(ctx, `INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
			return e
		}
		if _, e := session.Exec(ctx, `INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id)VALUES($1,$2,$3,$4)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID); e != nil {
			return e
		}
		return f.addTurn(ctx)
	})
	f.within(t, func(ctx context.Context) error {
		_, e := f.api.SeedDevelopmentCredits(ctx, f.scope, "CREDIT", "explicit-legacy-upgrade-seed", 100)
		return e
	})
	quote := f.quote(t, 7, time.Now().Add(time.Hour))
	// Build the historical35 money rows using only its real columns. The
	// current Reserve reader intentionally requires44's retail_quote_id and
	// must not be called against this genuinely pre36 schema. Old quote/FK,
	// account-hold and wallet-clock triggers still enforce this scoped write.
	var futureColumn, futureAnchor bool
	if e := pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='dreamecho_commerce.reservations'::regclass AND attname='retail_quote_id' AND NOT attisdropped),to_regclass('dreamecho_commerce.reservation_anchors') IS NOT NULL`).Scan(&futureColumn, &futureAnchor); e != nil || futureColumn || futureAnchor {
		t.Fatal("historical35 already contains future money schema", futureColumn, futureAnchor, e)
	}
	legacyAccount, _ := accountIDs(f.scope, "CREDIT")
	legacyReservation := originalID("reservation", f.scope, f.turn, f.run)
	f.within(t, func(ctx context.Context) error {
		session, _ := platform.Session(ctx)
		args := append(scopeArgs(f.scope), quote.ID, f.turn, f.run)
		updated, e := session.Exec(ctx, `UPDATE dreamecho_commerce.action_quotes SET accepted_turn_id=$7,accepted_run_id=$8 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND quote_id=$6 AND accepted_turn_id IS NULL`, args...)
		if e != nil {
			return e
		}
		if updated.RowsAffected() != 1 {
			return ports.ErrConflict
		}
		_, e = session.Exec(ctx, `INSERT INTO dreamecho_commerce.reservations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,reservation_id,account_id,currency,reserved_units,held_units,quote_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'CREDIT',7,7,$10)`, append(scopeArgs(f.scope), f.turn, f.run, legacyReservation, legacyAccount, quote.ID)...)
		return e
	})
	// Exact observed row snapshots only. jsonb::text is never a protocol JCS hash.
	snapshot := func(table string) string {
		t.Helper()
		var raw string
		if e := pool.QueryRow(context.Background(), `SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY to_jsonb(x)::text),'[]'::jsonb)::text FROM dreamecho_commerce.`+table+` x`).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		return raw
	}
	tables := []string{"accounts", "account_holds", "ledger_transactions", "ledger_entries", "wallet_clocks", "reservations", "action_quotes", "user_settlements"}
	before := map[string]string{}
	for _, table := range tables {
		before[table] = snapshot(table)
	}
	raw, e := os.ReadFile(filepath.Join(root, "migrations", "0036_performance_author_operations.sql"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(context.Background(), string(raw)); e != nil {
		t.Fatal("actual0036 upgrade", e)
	}
	for _, table := range tables {
		if after := snapshot(table); after != before[table] {
			t.Fatalf("identity-only backfill changed old %s rows", table)
		}
	}
	var anchors int
	if e = pool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_commerce.reservation_anchors a JOIN dreamecho_commerce.reservations r USING(tenant_id,principal_id,region,reservation_id,account_id,currency)WHERE a.anchor_kind='world_turn'AND a.legacy_reservation_id=r.reservation_id AND a.operation_id IS NULL`).Scan(&anchors); e != nil || anchors != 1 {
		t.Fatal("not exactly one actual legacy identity backfill", anchors, e)
	}
	var oldSourceFK, commonFK int
	if e = pool.QueryRow(context.Background(), `SELECT count(*)FILTER(WHERE confrelid='dreamecho_commerce.reservations'::regclass),count(*)FILTER(WHERE confrelid='dreamecho_commerce.reservation_anchors'::regclass)FROM pg_constraint WHERE conrelid='dreamecho_commerce.account_holds'::regclass AND contype='f'`).Scan(&oldSourceFK, &commonFK); e != nil || oldSourceFK != 0 || commonFK != 1 {
		t.Fatal("obsolete source FK was not replaced by exactly one validated common identity", oldSourceFK, commonFK, e)
	}
	// The target36 identity backfill and its exact FK/snapshot assertions above
	// are checked before applying any later schema. Only after the complete
	// current migration chain may the current reservation/wallet reader run.
	for _, file := range files {
		if filepath.Base(file) < "0037_" {
			continue
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(context.Background(), string(raw)); e != nil {
			t.Fatal(filepath.Base(file), e)
		}
	}
	var relisted int
	if e := pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_commerce.reservations WHERE quote_id IS NULL OR retail_quote_id IS NOT NULL`).Scan(&relisted); e != nil || relisted != 0 {
		t.Fatal("historical quote reservation was moved to a different price lane", relisted, e)
	}
	currentBefore := map[string]string{}
	for _, table := range tables {
		currentBefore[table] = snapshot(table)
		legacyFields := currentBefore[table]
		if table == "reservations" {
			//44 adds exactly this nullable field. Preserve every old money field,
			// rather than mistaking the new null key for a changed legacy value.
			if e := pool.QueryRow(context.Background(), `SELECT coalesce(jsonb_agg(to_jsonb(x)-'retail_quote_id' ORDER BY (to_jsonb(x)-'retail_quote_id')::text),'[]'::jsonb)::text FROM dreamecho_commerce.reservations x`).Scan(&legacyFields); e != nil {
				t.Fatal(e)
			}
		}
		if legacyFields != before[table] {
			t.Fatalf("complete upgrade changed historical %s money rows", table)
		}
	}
	f.within(t, func(ctx context.Context) error {
		r, e := f.api.Reserve(ctx, f.scope, f.turn, f.run, []string{quote.ID}, 7)
		if e != nil {
			return e
		}
		if r.ID != legacyReservation || r.QuoteID != quote.ID || r.AccountID != legacyAccount || r.Reserved != 7 || r.Held != 7 || r.Captured != 0 || r.Released != 0 || r.CaptureTransactionID != "" {
			return ports.ErrConflict
		}
		w, e := f.api.Wallet(ctx, f.scope, "CREDIT")
		if e != nil {
			return e
		}
		if w.AccountID != legacyAccount || w.Currency != "CREDIT" || w.Balance != 100 || w.Held != 7 || w.Available != 93 {
			return ports.ErrConflict
		}
		return nil
	})
	for _, table := range tables {
		if after := snapshot(table); after != currentBefore[table] {
			t.Fatalf("legacy exact replay after complete upgrade changed %s rows", table)
		}
	}

}
