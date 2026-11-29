//go:build integration

package postgres_test

import (
	"context"
	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestAccountAddressPreferenceUpgradePreservesUnprovenMetadataAndProvesOnlyEmpty(t *testing.T) {
	base := newAddressFixture(t)
	name := "dreamecho_preference_upgrade_" + strings.TrimPrefix(prefID("record"), "de_record_")
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := base.pool.Exec(context.Background(), "CREATE DATABASE "+quoted); err != nil {
		t.Fatal(err)
	}
	var oid uint32
	if err := base.pool.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&oid); err != nil {
		t.Fatal(err)
	}
	config := base.pool.Config().Copy()
	config.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		var actual uint32
		if e := base.pool.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&actual); e != nil || actual != oid {
			t.Errorf("owned database identity changed: %v", e)
			return
		}
		if _, e := base.pool.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH(FORCE)"); e != nil {
			t.Error(e)
		}
	})
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	files, err := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if filepath.Base(file) >= "0022_" {
			break
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(context.Background(), string(raw)); e != nil {
			tx.Rollback(context.Background())
			t.Fatal(filepath.Base(file), e)
		}
	}
	if err = tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	manager, err := platform.NewManager(pool, platform.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	newOldAccount := func() *addressFixture {
		f := *base
		f.pool = pool
		f.manager = manager
		f.scope = platform.Scope{TenantID: prefID("tenant"), PrincipalID: prefID("principal"), Region: "address-upgrade"}
		f.account = facade.AccountScope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}
		if e := f.tx(func(ctx context.Context) error {
			session, _ := platform.Session(ctx)
			_, e := session.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region) VALUES($1,$2,$3)`, f.account.TenantID, f.account.PrincipalID, f.account.Region)
			return e
		}); e != nil {
			t.Fatal(e)
		}
		return &f
	}
	active, erased, empty, multiple, sourceOnly := newOldAccount(), newOldAccount(), newOldAccount(), newOldAccount(), newOldAccount()
	oldFact, oldSource := prefID("fact"), prefID("source")
	if err = active.tx(func(ctx context.Context) error {
		return active.legacy.SetAccountPreference(ctx, active.account, facade.AccountPreference{FactID: oldFact, SourceID: oldSource, SourceKind: "EXPLICIT_SETTING", Text: "Historical active", BodyHash: hash("Historical active"), Facet: "address", Purpose: facade.PreferencePurpose, ValueKind: "TEXT", TextValue: "Historical active", EvidenceStatus: "EXPLICIT_SETTING"})
	}); err != nil {
		t.Fatal(err)
	}
	var recorded time.Time
	if err = pool.QueryRow(context.Background(), `SELECT recorded_at FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND fact_id=$4`, active.account.TenantID, active.account.PrincipalID, active.account.Region, oldFact).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	erasedSource := prefID("source")
	if err = erased.tx(func(ctx context.Context) error {
		if e := erased.legacy.SetAccountPreference(ctx, erased.account, facade.AccountPreference{FactID: prefID("fact"), SourceID: erasedSource, SourceKind: "EXPLICIT_SETTING", Text: "Historical erased", BodyHash: hash("Historical erased"), Facet: "address", Purpose: facade.PreferencePurpose, ValueKind: "TEXT", TextValue: "Historical erased", EvidenceStatus: "EXPLICIT_SETTING"}); e != nil {
			return e
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Seed a real historical erased storage row using only this owned disposable
	// database's administrator. Pre-0022 Core's ACTIVE-only policy itself denies
	// the transition; this fixture does not claim the old public path supported it.
	if _, err = pool.Exec(context.Background(), `UPDATE dreamecho_memory.account_sources SET lifecycle='ERASED' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4`, erased.account.TenantID, erased.account.PrincipalID, erased.account.Region, erasedSource); err != nil {
		t.Fatal(err)
	}
	for _, f := range []*addressFixture{empty, multiple} {
		if err = f.tx(func(ctx context.Context) error {
			session, _ := platform.Session(ctx)
			_, e := session.Exec(ctx, `INSERT INTO dreamecho_memory.account_governance(tenant_id,principal_id,region,learning_enabled,read_ready) VALUES($1,$2,$3,true,true)`, f.account.TenantID, f.account.PrincipalID, f.account.Region)
			return e
		}); err != nil {
			t.Fatal(err)
		}
	}
	second := multiple.scope
	second.Region = "second-upgrade"
	if _, err = manager.Within(context.Background(), second, func(ctx context.Context) error {
		session, _ := platform.Session(ctx)
		if _, e := session.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region) VALUES($1,$2,$3)`, second.TenantID, second.PrincipalID, second.Region); e != nil {
			return e
		}
		_, e := session.Exec(ctx, `INSERT INTO dreamecho_memory.account_governance(tenant_id,principal_id,region,learning_enabled,read_ready) VALUES($1,$2,$3,true,true)`, second.TenantID, second.PrincipalID, second.Region)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if err = sourceOnly.tx(func(ctx context.Context) error {
		session, _ := platform.Session(ctx)
		_, e := session.Exec(ctx, `INSERT INTO dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,source_kind,content_hash,private_body) VALUES($1,$2,$3,$4,'ACCOUNT_INPUT',$5,'orphan historical source')`, sourceOnly.account.TenantID, sourceOnly.account.PrincipalID, sourceOnly.account.Region, prefID("source"), hash("orphan historical source"))
		return e
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "migrations", "0022_explicit_account_preferences.sql"))
	if err != nil {
		t.Fatal(err)
	}
	upgrade, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = upgrade.Exec(context.Background(), string(raw)); err != nil {
		upgrade.Rollback(context.Background())
		t.Fatal("actual21-to22 upgrade", err)
	}
	if err = upgrade.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, f := range []*addressFixture{active, erased, multiple, sourceOnly} {
		if _, e := f.current(); !errors.Is(e, facade.ErrPreferenceUnmigrated) {
			t.Fatal("historical account appeared empty or fabricated", e)
		}
	}
	var text string
	var after time.Time
	if err = pool.QueryRow(context.Background(), `SELECT text_value,recorded_at FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND fact_id=$4`, active.account.TenantID, active.account.PrincipalID, active.account.Region, oldFact).Scan(&text, &after); err != nil || text != "Historical active" || after != recorded {
		t.Fatal("upgrade rewrote original evidence/time", text, after, err)
	}
	var body *string
	var lifecycle string
	if err = pool.QueryRow(context.Background(), `SELECT private_body,lifecycle FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND source_id=$4`, erased.account.TenantID, erased.account.PrincipalID, erased.account.Region, erasedSource).Scan(&body, &lifecycle); err != nil || body != nil || lifecycle != "ERASED" {
		t.Fatal("migration revived erased source", err)
	}
	if current, e := empty.current(); e != nil || current.Availability != "not_initialized" || current.ProfileRevision != 0 {
		t.Fatal("actual zero-evidence account was not proven empty", current, e)
	}
	// This verifies 0022's historical migration above; the current executable
	// requires the additive 0023 capability before issuing new commands below.
	continued, e := os.ReadFile(filepath.Join(root, "migrations", "0023_explicit_preference_forget.sql"))
	if e != nil {
		t.Fatal(e)
	}
	continuation, e := pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = continuation.Exec(context.Background(), string(continued)); e != nil {
		continuation.Rollback(context.Background())
		t.Fatal("explicit22-to23 continuation", e)
	}
	if e = continuation.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	if _, e := empty.set(addressCommand("First real declaration", 0, "dreamecho_address_upgrade_empty_01")); e != nil {
		t.Fatal(e)
	}
	var fabricated, policies int
	if err = pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2`, active.account.TenantID, active.account.PrincipalID).Scan(&fabricated); err != nil || fabricated != 0 {
		t.Fatal("migration fabricated original receipts", fabricated, err)
	}
	if err = pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_policies WHERE policyname LIKE 'account_metadata_upgrade_%'`).Scan(&policies); err != nil || policies != 0 {
		t.Fatal("temporary migration privilege persisted", policies, err)
	}
}
