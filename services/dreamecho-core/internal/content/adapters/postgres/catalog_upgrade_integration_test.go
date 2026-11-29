//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func catalogNamedCommand(f *draftFixture, label, title string) content.CreateCommand {
	c := f.command(label, "en-US")
	var r map[string]any
	json.Unmarshal(c.RequestJSON, &r)
	r["definition"].(map[string]any)["title"] = title
	c.RequestJSON, _ = json.Marshal(r)
	return c
}

// This is an actual valid PostgreSQL write with a deliberately backdated clock
// field. It does not change the OS clock or pretend to reproduce an NTP event.
func createBackdatedCatalogSnapshot(f *draftFixture, c content.CreateCommand) {
	f.t.Helper()
	d, e := f.service.DecodeCreate(c.RequestJSON)
	if e != nil {
		f.t.Fatal(e)
	}
	m := content.Metadata{PackageID: c.PackageID, DraftID: c.DraftID, Revision: 1, ContentHash: d.ContentHash, Locale: d.Locale}
	m.ETag = domain.DraftETag(m)
	f.tx(func(ctx context.Context) error {
		if e := f.service.LockCreationKey(ctx, f.scope, c.IdempotencyKey); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_definition_bodies(tenant_id,principal_id,region,content_hash,definition_json)VALUES($1,$2,$3,$4,$5)ON CONFLICT DO NOTHING`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.ContentHash, string(d.DefinitionJSON)); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.packages(tenant_id,principal_id,region,package_id,revision,content_hash)VALUES($1,$2,$3,$4,1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.PackageID, m.ContentHash); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,package_id,draft_id,operation_id,revision,content_hash,etag,locale,created_at)VALUES($1,$2,$3,$4,$5,$6,1,$7,$8,$9,clock_timestamp()-interval '1 year')`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.PackageID, m.DraftID, c.OperationID, m.ContentHash, m.ETag, m.Locale); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.package_creation_receipts(tenant_id,principal_id,region,operation_id,operation_kind,idempotency_key,request_fingerprint,package_id,draft_id,revision,content_hash,etag,locale,accepted_session_epoch,accepted_authorization_version)VALUES($1,$2,$3,$4,'package.create',$5,$6,$7,$8,1,$9,$10,$11,0,1)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.OperationID, c.IdempotencyKey, d.RequestFingerprint, m.PackageID, m.DraftID, m.ContentHash, m.ETag, m.Locale)
		return e
	})
}

// Seed actual historical25 rows without invoking a reader that requires43.
// Every write still uses the real scoped Core UOW, old RLS and old deferred
// receipt/body closure; the returned original is read from its persisted row.
func seedPreCatalogOriginal(f *draftFixture, c content.CreateCommand) content.CreationReceipt {
	f.t.Helper()
	d, e := f.service.DecodeCreate(c.RequestJSON)
	if e != nil {
		f.t.Fatal(e)
	}
	m := content.Metadata{PackageID: c.PackageID, DraftID: c.DraftID, Revision: 1, ContentHash: d.ContentHash, Locale: d.Locale}
	m.ETag = domain.DraftETag(m)
	var receipt content.CreationReceipt
	f.tx(func(ctx context.Context) error {
		if e := f.service.LockCreationKey(ctx, f.scope, c.IdempotencyKey); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_definition_bodies(tenant_id,principal_id,region,content_hash,definition_json)VALUES($1,$2,$3,$4,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.ContentHash, string(d.DefinitionJSON)); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.packages(tenant_id,principal_id,region,package_id,revision,content_hash)VALUES($1,$2,$3,$4,1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.PackageID, m.ContentHash); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,package_id,draft_id,operation_id,revision,content_hash,etag,locale)VALUES($1,$2,$3,$4,$5,$6,1,$7,$8,$9)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.PackageID, m.DraftID, c.OperationID, m.ContentHash, m.ETag, m.Locale); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.package_creation_receipts(tenant_id,principal_id,region,operation_id,operation_kind,idempotency_key,request_fingerprint,package_id,draft_id,revision,content_hash,etag,locale,accepted_session_epoch,accepted_authorization_version)VALUES($1,$2,$3,$4,'package.create',$5,$6,$7,$8,1,$9,$10,$11,$12,$13)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.OperationID, c.IdempotencyKey, d.RequestFingerprint, m.PackageID, m.DraftID, m.ContentHash, m.ETag, m.Locale, c.SessionEpoch, c.AuthorizationVersion); e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT operation_id,idempotency_key,request_fingerprint,package_id,draft_id,revision,content_hash,etag,locale,created_at FROM dreamecho_content.package_creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_kind='package.create' AND idempotency_key=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.IdempotencyKey).Scan(&receipt.OperationID, &receipt.IdempotencyKey, &receipt.RequestFingerprint, &receipt.Metadata.PackageID, &receipt.Metadata.DraftID, &receipt.Metadata.Revision, &receipt.Metadata.ContentHash, &receipt.Metadata.ETag, &receipt.Metadata.Locale, &receipt.CreatedAt)
	})
	return receipt
}

func TestDraftCatalogUpgradePreservesOriginalMetadataAndRejectsClockFieldOrdering(t *testing.T) {
	f := newDraftFixture(t)
	name := "dreamecho_catalog_upgrade_" + strings.TrimPrefix(f.id("draft", "catalog_upgrade"), "de_draft_")
	quoted := pgx.Identifier{name}.Sanitize()
	if _, e := f.admin.Exec(context.Background(), "CREATE DATABASE "+quoted); e != nil {
		t.Fatal(e)
	}
	var oid uint32
	if e := f.admin.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&oid); e != nil {
		t.Fatal(e)
	}
	config := f.admin.Config().Copy()
	config.ConnConfig.Database = name
	pool, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		pool.Close()
		var actual uint32
		if e := f.admin.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&actual); e != nil || actual != oid {
			t.Errorf("owned upgrade database identity changed: %v", e)
			return
		}
		if _, e := f.admin.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH(FORCE)"); e != nil {
			t.Error(e)
		}
	})
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	files, e := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if e != nil {
		t.Fatal(e)
	}
	sort.Strings(files)
	before, e := pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	for _, file := range files {
		if filepath.Base(file) >= "0026_" {
			break
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = before.Exec(context.Background(), string(raw)); e != nil {
			before.Rollback(context.Background())
			t.Fatal(filepath.Base(file), e)
		}
	}
	if e = before.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	var catalogExists, logicalReaderExists bool
	if e := pool.QueryRow(context.Background(), `SELECT to_regclass('dreamecho_content.private_draft_catalogs') IS NOT NULL,to_regprocedure('dreamecho_content.generation_revision_erased_at(text,text,text,text,text,bigint)') IS NOT NULL`).Scan(&catalogExists, &logicalReaderExists); e != nil || catalogExists || logicalReaderExists {
		t.Fatal("pre26 fixture already contains future schema", catalogExists, logicalReaderExists, e)
	}
	manager, e := platform.NewManager(pool, platform.DefaultOptions())
	if e != nil {
		t.Fatal(e)
	}
	g := *f
	g.manager = manager
	g.pool = pool
	g.admin = pool
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region)VALUES($1,$2,$3)`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region)
		return e
	})
	a := catalogNamedCommand(&g, "before_a", "Already erased before catalog")
	b := catalogNamedCommand(&g, "before_b", "Independent old B")
	d := catalogNamedCommand(&g, "before_d", "Independent old D")
	originalA := seedPreCatalogOriginal(&g, a)
	originalB := seedPreCatalogOriginal(&g, b)
	originalD := seedPreCatalogOriginal(&g, d)
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		// Existing25 suppression trigger performs the actual body redaction.
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.draft_suppressions(tenant_id,principal_id,region,content_hash,erasure_id)VALUES($1,$2,$3,$4,$5)`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region, originalA.Metadata.ContentHash, g.id("erasure", "before_catalog"))
		return e
	})
	readOriginalRows := func() string {
		var rows string
		g.tx(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			return tx.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(r) ORDER BY operation_id)::text FROM dreamecho_content.package_creation_receipts r WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=ANY($4::text[])`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region, []string{a.OperationID, b.OperationID, d.OperationID}).Scan(&rows)
		})
		return rows
	}
	beforeReceipts := readOriginalRows()
	var originalBirth time.Time
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT created_at FROM dreamecho_content.private_draft_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region, b.PackageID).Scan(&originalBirth)
	})
	raw, e := os.ReadFile(filepath.Join(root, "migrations", "0026_private_draft_catalog.sql"))
	if e != nil {
		t.Fatal(e)
	}
	upgrade, e := pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = upgrade.Exec(context.Background(), string(raw)); e != nil {
		upgrade.Rollback(context.Background())
		t.Fatal("actual0025-to0026 catalog backfill", e)
	}
	if e = upgrade.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	// Prove26 backfill on the genuinely historical rows BEFORE later migrations.
	var sequence, entries, available, temporaryPolicies int
	var migratedOrder []string
	var historicalAErased bool
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if e := tx.QueryRow(ctx, `SELECT c.sequence,(SELECT count(*)FROM dreamecho_content.private_draft_catalog_entries e WHERE e.tenant_id=c.tenant_id AND e.principal_id=c.principal_id AND e.region=c.region),(SELECT count(*)FROM dreamecho_content.private_draft_snapshots s JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE s.tenant_id=c.tenant_id AND s.principal_id=c.principal_id AND s.region=c.region AND b.body_state='ACTIVE'),(SELECT count(*)FROM pg_policies WHERE policyname='draft_catalog_migration') FROM dreamecho_content.private_draft_catalogs c WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region).Scan(&sequence, &entries, &available, &temporaryPolicies); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, `SELECT array_agg(package_id::text ORDER BY creation_ordinal)FROM dreamecho_content.private_draft_catalog_entries WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region).Scan(&migratedOrder); e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT body_state='ERASED'AND definition_json IS NULL FROM dreamecho_content.private_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND content_hash=$4`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region, originalA.Metadata.ContentHash).Scan(&historicalAErased)
	})
	if sequence != 3 || entries != 3 || available != 2 || temporaryPolicies != 0 || !historicalAErased || strings.Join(migratedOrder, ",") != strings.Join([]string{a.PackageID, b.PackageID, d.PackageID}, ",") || readOriginalRows() != beforeReceipts {
		t.Fatal("actual26 backfill changed historical membership/order/erasure/originals or retained authority", sequence, entries, available, temporaryPolicies)
	}
	// The current adapter has43 dependencies; use it only after the real tail.
	for _, file := range files {
		if filepath.Base(file) < "0027_" {
			continue
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(context.Background(), string(raw)); e != nil {
			t.Fatal("current-reader tail", filepath.Base(file), e)
		}
	}
	if readOriginalRows() != beforeReceipts {
		t.Fatal("later migrations rewrote original receipt rows")
	}
	svc := draftCatalogService(&g)
	first := draftCatalogPage(&g, svc, content.DraftListQuery{Limit: 1})
	if first.Watermark != 3 || len(first.Items) != 1 || first.Items[0].Metadata.PackageID != b.PackageID || first.NextCursor == "" {
		t.Fatal("backfill lost real originals or revived an erased title")
	}
	late := catalogNamedCommand(&g, "clock_backdated", "Later creation with older clock field")
	createBackdatedCatalogSnapshot(&g, late)
	var lateBirth time.Time
	var ordinal uint64
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT s.created_at,e.creation_ordinal FROM dreamecho_content.private_draft_snapshots s JOIN dreamecho_content.private_draft_catalog_entries e USING(tenant_id,principal_id,region,package_id) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.package_id=$4`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region, late.PackageID).Scan(&lateBirth, &ordinal)
	})
	if !lateBirth.Before(originalBirth) || ordinal != 4 {
		t.Fatal("controlled timestamp regression did not get a later persistent ordinal")
	}
	next := draftCatalogPage(&g, svc, content.DraftListQuery{Limit: 1, Cursor: first.NextCursor})
	if next.Watermark != 3 || len(next.Items) != 1 || next.Items[0].Metadata.PackageID != d.PackageID || next.NextCursor != "" {
		t.Fatal("backdated new creation leaked into old membership watermark")
	}
	for i, c := range []content.CreateCommand{a, b, d} {
		want := []content.CreationReceipt{originalA, originalB, originalD}[i]
		if got := g.create(c); got.Receipt != want {
			t.Fatal("catalog backfill rewrote immutable original receipt")
		}
	}
	var birthAfter time.Time
	var policies int
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT created_at FROM dreamecho_content.private_draft_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region, b.PackageID).Scan(&birthAfter)
	})
	if e = pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_policies WHERE policyname='draft_catalog_migration'`).Scan(&policies); e != nil || policies != 0 || !birthAfter.Equal(originalBirth) {
		t.Fatal("backfill changed original timestamps or retained temporary authority", policies, e)
	}
}
