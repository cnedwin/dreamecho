//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func addressV1Database(t *testing.T) (*addressFixture, func() *addressFixture) {
	t.Helper()
	base := newAddressFixture(t)
	name := "dreamecho_forget_upgrade_" + strings.TrimPrefix(prefID("record"), "de_record_")
	quoted := pgx.Identifier{name}.Sanitize()
	if _, e := base.pool.Exec(context.Background(), "CREATE DATABASE "+quoted); e != nil {
		t.Fatal(e)
	}
	var oid uint32
	if e := base.pool.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&oid); e != nil {
		t.Fatal(e)
	}
	cfg := base.pool.Config().Copy()
	cfg.ConnConfig.Database = name
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		pool.Close()
		var actual uint32
		if e := base.pool.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&actual); e != nil || actual != oid {
			t.Errorf("owned upgrade database identity changed: %v", e)
			return
		}
		if _, e := base.pool.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH(FORCE)"); e != nil {
			t.Error(e)
		}
	})
	files, e := filepath.Glob(filepath.Join("..", "..", "..", "..", "..", "..", "migrations", "*.sql"))
	if e != nil {
		t.Fatal(e)
	}
	sort.Strings(files)
	tx, e := pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	for _, file := range files {
		if filepath.Base(file) >= "0023_" {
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
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	manager, e := platform.NewManager(pool, platform.DefaultOptions())
	if e != nil {
		t.Fatal(e)
	}
	newFixture := func() *addressFixture {
		f := *base
		f.pool = pool
		f.manager = manager
		f.scope = platform.Scope{TenantID: prefID("tenant"), PrincipalID: prefID("principal"), Region: "forget-upgrade"}
		f.account = facade.AccountScope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}
		if e := f.tx(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region) VALUES($1,$2,$3)`, f.account.TenantID, f.account.PrincipalID, f.account.Region)
			return e
		}); e != nil {
			t.Fatal(e)
		}
		return &f
	}
	return newFixture(), newFixture
}

// Seed the frozen address.v1 protocol through its actual restricted Core role,
// INSERT guards and deferred closure, before installing the additive migration.
func seedAddressV1(t *testing.T, f *addressFixture, c facade.AddressPreferenceCommand) {
	t.Helper()
	d, e := f.service.DecodeAddress(c.RequestJSON)
	if e != nil {
		t.Fatal(e)
	}
	e = f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		args := []any{f.account.TenantID, f.account.PrincipalID, f.account.Region}
		for _, q := range []string{`INSERT INTO dreamecho_memory.account_preference_residencies VALUES($1,$2,$3,'BOUND')`, `INSERT INTO dreamecho_memory.account_governance(tenant_id,principal_id,region,learning_enabled,read_ready) VALUES($1,$2,$3,true,true)`} {
			if _, e := tx.Exec(ctx, q, args...); e != nil {
				return e
			}
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_heads(tenant_id,principal_id,region,profile_id) VALUES($1,$2,$3,$4)`, append(args, c.ProfileID)...); e != nil {
			return e
		}
		var created time.Time
		if e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&created); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,source_kind,content_hash,private_body) VALUES($1,$2,$3,$4,'EXPLICIT_SETTING',$5,$6)`, append(args, c.SourceID, d.ContentHash, d.Text)...); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_facts(tenant_id,principal_id,region,fact_id,source_id,source_revision,facet,purpose,value_kind,text_value,evidence_status,recorded_at) VALUES($1,$2,$3,$4,$5,1,'address','profile_personalization','TEXT',$6,'EXPLICIT_SETTING',$7)`, append(args, c.FactID, c.SourceID, d.Text, created)...); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_commands(tenant_id,principal_id,region,operation_id,operation_type,idempotency_key,request_fingerprint,profile_id,previous_profile_revision,profile_revision,fact_id,source_id,content_hash,source_sequence,scope_revision,source_epoch,deletion_epoch,suppression_epoch,session_epoch,authorization_version,created_at) VALUES($1,$2,$3,$4,'profile.preference.set',$5,$6,$7,0,1,$8,$9,$10,1,1,1,0,0,1,1,$11)`, append(args, c.OperationID, c.IdempotencyKey, d.RequestFingerprint, c.ProfileID, c.FactID, c.SourceID, d.ContentHash, created)...); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_heads SET profile_revision=1,current_operation_id=$4 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, append(args, c.OperationID)...)
		return e
	})
	if e != nil {
		t.Fatal("actual address.v1 Core admission", e)
	}
}

func TestAccountAddressPreferenceForgetUpgradePreservesActiveOriginalAndUnprovenAccounts(t *testing.T) {
	active, newFixture := addressV1Database(t)
	unproven, empty, blocked := newFixture(), newFixture(), newFixture()
	c := addressCommand("Original v1", 0, "dreamecho_forget_upgrade_active")
	seedAddressV1(t, active, c)
	seedAddressV1(t, blocked, addressCommand("Blocked v1", 0, "dreamecho_forget_upgrade_blocked"))
	if e := blocked.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.account_governance SET read_ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, blocked.account.TenantID, blocked.account.PrincipalID, blocked.account.Region)
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if e := unproven.tx(func(ctx context.Context) error {
		return unproven.legacy.SetAccountPreference(ctx, unproven.account, facade.AccountPreference{FactID: prefID("fact"), SourceID: prefID("source"), SourceKind: "EXPLICIT_SETTING", Text: "Untracked v1", BodyHash: hash("Untracked v1"), Facet: "address", Purpose: facade.PreferencePurpose, ValueKind: "TEXT", TextValue: "Untracked v1", EvidenceStatus: "EXPLICIT_SETTING"})
	}); e != nil {
		t.Fatal(e)
	}
	if e := empty.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_governance(tenant_id,principal_id,region,learning_enabled,read_ready) VALUES($1,$2,$3,true,true)`, empty.account.TenantID, empty.account.PrincipalID, empty.account.Region)
		return e
	}); e != nil {
		t.Fatal(e)
	}
	var before, after []byte
	if e := active.pool.QueryRow(context.Background(), `SELECT to_jsonb(c)::text FROM dreamecho_memory.account_preference_commands c WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, active.account.TenantID, active.account.PrincipalID, active.account.Region).Scan(&before); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "migrations", "0023_explicit_preference_forget.sql"))
	if e != nil {
		t.Fatal(e)
	}
	tx, e := active.pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(context.Background(), string(raw)); e != nil {
		tx.Rollback(context.Background())
		t.Fatal("actual22-to23 upgrade", e)
	}
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	if e = active.pool.QueryRow(context.Background(), `SELECT (to_jsonb(c)-'erased_source_revision')::text FROM dreamecho_memory.account_preference_commands c WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, active.account.TenantID, active.account.PrincipalID, active.account.Region).Scan(&after); e != nil {
		t.Fatal(e)
	}
	var left, right any
	if json.Unmarshal(before, &left) != nil || json.Unmarshal(after, &right) != nil || !reflect.DeepEqual(left, right) {
		t.Fatal("upgrade rewrote original v1 receipt, clock, identity or timestamp")
	}
	current, e := active.current()
	if e != nil || current.Availability != "available" || current.ProfileID != c.ProfileID || current.ProfileRevision != 1 || current.Fact == nil || current.Fact.Text != "Original v1" || current.Watermark.SourceSequence != 1 {
		t.Fatal("upgrade fabricated available state", e)
	}
	if _, e = unproven.current(); !errors.Is(e, facade.ErrPreferenceUnmigrated) {
		t.Fatal("upgrade silently repaired unproven account", e)
	}
	if _, e = unproven.forget(forgetCommand(prefID("fact"), 0, "dreamecho_forget_upgrade_unproven")); !errors.Is(e, facade.ErrPreferenceUnmigrated) {
		t.Fatal("unproven history entered withdrawal", e)
	}
	if value, e := empty.current(); e != nil || value.Availability != "not_initialized" || value.ProfileRevision != 0 {
		t.Fatal("upgrade fabricated empty history", e)
	}
	if _, e = blocked.current(); !errors.Is(e, facade.ErrPreferenceNotReady) {
		t.Fatal("upgrade bypassed blocked governance", e)
	}
	if _, e = active.forget(forgetCommand(c.FactID, 1, "dreamecho_forget_upgrade_forget")); e != nil {
		t.Fatal(e)
	}
	decoded, _ := active.service.DecodeAddress(c.RequestJSON)
	if e = active.tx(func(ctx context.Context) error {
		out, e := active.service.InspectPreference(ctx, active.account, facade.PreferenceSetOperation, c.IdempotencyKey, decoded.RequestFingerprint)
		if e == nil && (out.Receipt.ProfileRevision != 1 || out.Receipt.OperationID != c.OperationID) {
			t.Fatal("upgrade withdrawal replaced old original")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
