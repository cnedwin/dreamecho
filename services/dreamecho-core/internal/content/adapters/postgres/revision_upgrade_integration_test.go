//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestPrivateDraftRevisionUpgradePreservesExistingAvailableAndErasedCreation(t *testing.T) {
	f := newDraftFixture(t)
	name := "dreamecho_cas_upgrade_" + strings.TrimPrefix(f.id("draft", "upgrade"), "de_draft_")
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
		var current uint32
		if e := f.admin.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&current); e != nil || current != oid {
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
		if filepath.Base(file) >= "0021_" {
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
	// Use the same real non-owner Core login as the ordinary fixture, in the
	// separately owned old-schema database. Migration execution remains admin-only.
	coreConfig := f.pool.Config().Copy()
	coreConfig.ConnConfig.Database = name
	corePool, e := pgxpool.NewWithConfig(context.Background(), coreConfig)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(corePool.Close)
	manager, e := platform.NewManager(corePool, platform.DefaultOptions())
	if e != nil {
		t.Fatal(e)
	}
	g := *f
	g.manager = manager
	g.pool = corePool
	g.admin = pool
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region)VALUES($1,$2,$3)`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region)
		return e
	})
	a := g.command("old_erased", "en-US")
	originalA := seedRevisionUpgradeV20(&g, a)
	b := g.command("old_available", "ja-JP")
	b.RequestJSON = bytes.Replace(b.RequestJSON, []byte("Private original DreamEcho"), []byte("Independent original DreamEcho"), 1)
	originalB := seedRevisionUpgradeV20(&g, b)
	g.tx(func(ctx context.Context) error {
		// This is the actual migration-0020 erasure entry point and trigger. No
		// current facade read may run before its required migrations exist.
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.draft_suppressions(tenant_id,principal_id,region,content_hash,erasure_id) VALUES($1,$2,$3,$4,$5)`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region, originalA.Receipt.Metadata.ContentHash, g.id("erasure", "old"))
		return e
	})
	oldA, oldB := readRevisionUpgradeV20Rows(&g, a.PackageID), readRevisionUpgradeV20Rows(&g, b.PackageID)
	g.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var erased bool
		if e := tx.QueryRow(ctx, `SELECT b.body_state='ERASED' AND b.definition_json IS NULL AND b.erased_at=s.erased_at FROM dreamecho_content.private_definition_bodies b JOIN dreamecho_content.draft_suppressions s USING(tenant_id,principal_id,region,content_hash) WHERE b.tenant_id=$1 AND b.principal_id=$2 AND b.region=$3 AND b.content_hash=$4`, g.scope.TenantID, g.scope.PrincipalID, g.scope.Region, originalA.Receipt.Metadata.ContentHash).Scan(&erased); e != nil {
			return e
		}
		if !erased {
			t.Fatal("actual 0020 suppression trigger did not erase the old body")
		}
		return nil
	})
	// Apply the complete ordered upgrade before calling any current reader.
	for _, file := range files {
		if filepath.Base(file) < "0021_" {
			continue
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		upgrade, e := pool.Begin(context.Background())
		if e != nil {
			t.Fatal(e)
		}
		if _, e = upgrade.Exec(context.Background(), string(raw)); e != nil {
			upgrade.Rollback(context.Background())
			t.Fatal("actual ordered 0020 upgrade", filepath.Base(file), e)
		}
		if e = upgrade.Commit(context.Background()); e != nil {
			t.Fatal(filepath.Base(file), e)
		}
	}
	if h := g.head(a.PackageID); h.Metadata.Revision != 1 || h.Snapshot.Availability != "erased" || h.Metadata.ContentHash != originalA.Receipt.Metadata.ContentHash {
		t.Fatal("migration revived or changed erased creation")
	}
	if h := g.head(b.PackageID); h.Metadata.Revision != 1 || !bytes.Equal(h.Snapshot.DefinitionJSON, originalB.Snapshot.DefinitionJSON) {
		t.Fatal("migration changed available original")
	}
	for n, c := range []content.CreateCommand{a, b} {
		want := []content.Creation{originalA, originalB}[n]
		if replay := g.create(c); replay.Receipt != want.Receipt {
			t.Fatal("migration replaced original creation receipt")
		}
		before := []revisionUpgradeV20Rows{oldA, oldB}[n]
		after := readRevisionUpgradeV20Rows(&g, c.PackageID)
		if !bytes.Equal(before.snapshot, after.snapshot) || !bytes.Equal(before.body, after.body) || !bytes.Equal(before.receipt, after.receipt) {
			t.Fatal("migration rewrote original timestamps, metadata or stored body")
		}
	}
	updated := g.update(g.updateCommand("after_upgrade", b.PackageID, g.head(b.PackageID).Metadata.ETag, "First edited revision", "en-US"))
	if updated.Receipt.Metadata.Revision != 2 || g.create(b).Receipt != originalB.Receipt {
		t.Fatal("new update changed the original creation identity")
	}
	g.tx(func(ctx context.Context) error {
		history, e := g.service.ReadRevision(ctx, g.scope, b.PackageID, 1)
		if e == nil && (history.Availability != "available" || !bytes.Equal(history.DefinitionJSON, originalB.Snapshot.DefinitionJSON)) {
			t.Fatal("new update changed the migrated first revision body")
		}
		return e
	})
	var policies int
	if e = pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_policies WHERE policyname IN ('revision_catalog_migration','draft_catalog_migration')`).Scan(&policies); e != nil || policies != 0 {
		t.Fatal("temporary migration authority persisted", policies, e)
	}
}

// The migration test seeds only columns and constraints that existed in 0020.
// It deliberately does not use today's Create/Inspect/GetSnapshot implementation.
func seedRevisionUpgradeV20(f *draftFixture, c content.CreateCommand) content.Creation {
	f.t.Helper()
	d, e := f.service.DecodeCreate(c.RequestJSON)
	if e != nil {
		f.t.Fatal(e)
	}
	m := content.Metadata{PackageID: c.PackageID, DraftID: c.DraftID, Revision: 1, ContentHash: d.ContentHash, Locale: d.Locale}
	m.ETag = domain.DraftETag(m)
	out := content.Creation{Receipt: content.CreationReceipt{OperationID: c.OperationID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: d.RequestFingerprint, Metadata: m}, Snapshot: content.Snapshot{Availability: "available", Metadata: m, DefinitionJSON: append([]byte(nil), d.DefinitionJSON...)}}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `SELECT dreamecho_content.lock_private_draft_owner($1,$2,$3)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_definition_bodies(tenant_id,principal_id,region,content_hash,definition_json) VALUES($1,$2,$3,$4,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.ContentHash, string(d.DefinitionJSON)); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.packages(tenant_id,principal_id,region,package_id,revision,content_hash) VALUES($1,$2,$3,$4,1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.PackageID, m.ContentHash); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,package_id,draft_id,operation_id,revision,content_hash,etag,locale) VALUES($1,$2,$3,$4,$5,$6,1,$7,$8,$9)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, m.PackageID, m.DraftID, c.OperationID, m.ContentHash, m.ETag, m.Locale); e != nil {
			return e
		}
		return tx.QueryRow(ctx, `INSERT INTO dreamecho_content.package_creation_receipts(tenant_id,principal_id,region,operation_id,operation_kind,idempotency_key,request_fingerprint,package_id,draft_id,revision,content_hash,etag,locale,accepted_session_epoch,accepted_authorization_version) VALUES($1,$2,$3,$4,'package.create',$5,$6,$7,$8,1,$9,$10,$11,$12,$13) RETURNING created_at`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.OperationID, c.IdempotencyKey, d.RequestFingerprint, m.PackageID, m.DraftID, m.ContentHash, m.ETag, m.Locale, c.SessionEpoch, c.AuthorizationVersion).Scan(&out.Receipt.CreatedAt)
	})
	if out.Receipt.CreatedAt.IsZero() {
		f.t.Fatal("old receipt has no real database creation time")
	}
	return out
}

type revisionUpgradeV20Rows struct{ snapshot, body, receipt []byte }

func readRevisionUpgradeV20Rows(f *draftFixture, id string) revisionUpgradeV20Rows {
	f.t.Helper()
	var rows revisionUpgradeV20Rows
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT to_jsonb(s),to_jsonb(b),to_jsonb(r) FROM dreamecho_content.private_draft_snapshots s JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) JOIN dreamecho_content.package_creation_receipts r ON r.tenant_id=s.tenant_id AND r.principal_id=s.principal_id AND r.region=s.region AND r.operation_id=s.operation_id WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.package_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, id).Scan(&rows.snapshot, &rows.body, &rows.receipt)
	})
	return rows
}
