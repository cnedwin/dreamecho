//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"dreamecho.local/core/internal/content/adapters/definition"
	adapter "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"dreamecho.local/core/platform/wire/generated"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type draftFixture struct {
	t           *testing.T
	admin, pool *pgxpool.Pool
	manager     *platform.Manager
	scope       content.Scope
	service     *content.Service
}

func newDraftFixture(t *testing.T) *draftFixture {
	t.Helper()
	admin, e := pgxpool.New(context.Background(), os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(admin.Close)
	db := admin.Config().ConnConfig.Database
	h := sha256.Sum256([]byte(t.Name() + db))
	login := "dreamecho_content_" + hex.EncodeToString(h[:8])
	var passwordBytes [32]byte
	if _, err := rand.Read(passwordBytes[:]); err != nil {
		t.Fatal("fixture password generation failed")
	}
	password := hex.EncodeToString(passwordBytes[:])
	ident := pgx.Identifier{login}.Sanitize()
	if _, e = admin.Exec(context.Background(), "CREATE ROLE "+ident+" LOGIN NOINHERIT NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); e != nil {
		t.Fatal(e)
	}
	if _, e = admin.Exec(context.Background(), "GRANT dreamecho_core TO "+ident); e != nil {
		t.Fatal(e)
	}
	config := admin.Config().Copy()
	config.ConnConfig.User = login
	config.ConnConfig.Password = password
	pool, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, e := admin.Exec(context.Background(), "DROP ROLE "+ident); e != nil {
			t.Error(e)
		}
	})
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	f := &draftFixture{t: t, admin: admin, pool: pool, manager: manager, service: content.NewService(adapter.NewStore(), definition.NewDecoder(v))}
	f.scope = content.Scope{TenantID: f.id("tenant", ""), PrincipalID: f.id("principal", ""), Region: "content-integration"}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region)VALUES($1,$2,$3)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
		return e
	})
	return f
}
func (f *draftFixture) id(kind, label string) string {
	sum := sha256.Sum256([]byte(f.t.Name() + f.admin.Config().ConnConfig.Database + kind + label))
	return "de_" + kind + "_" + hex.EncodeToString(sum[:])[:26]
}
func (f *draftFixture) within(ctx context.Context, fn func(context.Context) error) (platform.CommitKnowledge, error) {
	return f.manager.Within(ctx, platform.Scope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}, fn)
}
func (f *draftFixture) tx(fn func(context.Context) error) {
	f.t.Helper()
	k, e := f.within(context.Background(), fn)
	if e != nil || k != platform.Committed {
		f.t.Fatalf("actual content UOW %s: %v", k, e)
	}
}
func (f *draftFixture) command(label, locale string) content.CreateCommand {
	zero := map[string]uint64{"scopeRevision": 0, "sourceEpoch": 0, "deletionEpoch": 0, "suppressionEpoch": 0, "purposeControlRevision": 0, "permissionRevision": 0}
	raw, _ := json.Marshal(map[string]any{"locale": locale, "definition": map[string]any{"schemaVersion": "1", "title": "Private original DreamEcho", "synopsis": "Private text only.", "characters": []any{}, "scenes": []any{}, "sourceManifest": map[string]any{"sources": []any{}, "governanceRevision": zero, "manifestHash": "sha256:871716d8c8b68f01a05193a4350e58c72d284036dc35b2d707e40213e7235a72"}, "assetManifest": map[string]any{"assets": []any{}, "governanceRevision": zero, "manifestVersion": "sha256:a7a31fa654e2c36d49fd8830ed7f7e15f2a4c41c9b99a0e8236124635dbd455f"}, "compatibilityRequirements": map[string]any{"minReaderProtocol": "1", "presentationSchemaVersion": "1", "requiredCueKinds": []string{"scene"}, "decisionSemantics": "core_validated_idempotent_v1", "approvedFallbackSemanticIdentity": generated.Static2DSemanticIdentity}}})
	return content.CreateCommand{OperationID: f.id("operation", label), PackageID: f.id("package", label), DraftID: f.id("draft", label), IdempotencyKey: "original_content_key_" + label, RequestJSON: raw, SessionEpoch: 0, AuthorizationVersion: 1}
}
func (f *draftFixture) create(c content.CreateCommand) content.Creation {
	f.t.Helper()
	var got content.Creation
	f.tx(func(ctx context.Context) error { var e error; got, e = f.service.Create(ctx, f.scope, c); return e })
	return got
}

func TestPrivateDraftCreateReplayAndOriginalConflict(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("original", "en-US")
	first := f.create(c)
	replay := f.create(c)
	if first.Replayed || !replay.Replayed || first.Receipt != replay.Receipt || !bytes.Equal(first.Snapshot.DefinitionJSON, replay.Snapshot.DefinitionJSON) || first.Snapshot.Metadata.Revision != 1 || first.Snapshot.Availability != "available" {
		t.Fatal("unstable original snapshot", first, replay)
	}
	changed := c
	changed.RequestJSON = bytes.Replace(c.RequestJSON, []byte("en-US"), []byte("ja-JP"), 1)
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := f.service.Create(ctx, f.scope, changed); return e }); !errors.Is(e, content.ErrConflict) || k != platform.KnownNotCommitted {
		t.Fatal("changed original admitted", k, e)
	}
	f.tx(func(ctx context.Context) error {
		d, e := f.service.DecodeCreate(c.RequestJSON)
		if e != nil {
			return e
		}
		got, e := f.service.InspectCreation(ctx, f.scope, c.IdempotencyKey, d.RequestFingerprint)
		if e != nil {
			return e
		}
		if got.Receipt != first.Receipt {
			t.Fatal("readonly recovery changed receipt")
		}
		return nil
	})
}

func TestPrivateDraftConcurrentOriginalCreatesOnce(t *testing.T) {
	f := newDraftFixture(t)
	base := f.command("concurrent", "en-US")
	var wg sync.WaitGroup
	results := make(chan content.Creation, 20)
	errs := make(chan error, 20)
	for n := 0; n < 20; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			c := base
			c.OperationID = f.id("operation", fmt.Sprint(n))
			c.PackageID = f.id("package", fmt.Sprint(n))
			c.DraftID = f.id("draft", fmt.Sprint(n))
			var got content.Creation
			k, e := f.within(context.Background(), func(ctx context.Context) error { var e error; got, e = f.service.Create(ctx, f.scope, c); return e })
			if e == nil && k != platform.Committed {
				e = fmt.Errorf("unknown claim %s", k)
			}
			errs <- e
			results <- got
		}(n)
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var first *content.CreationReceipt
	for got := range results {
		if first == nil {
			r := got.Receipt
			first = &r
		}
		if got.Receipt != *first {
			t.Fatal("duplicate original identity")
		}
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, table := range []string{"packages", "private_definition_bodies", "private_draft_snapshots", "package_creation_receipts"} {
			var n int
			if e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_content."+table+" WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&n); e != nil {
				return e
			}
			if n != 1 {
				t.Fatalf("duplicate %s: %d", table, n)
			}
		}
		return nil
	})
}

func TestPrivateDraftSharedBodyErasurePreservesReceiptsAndSuppressesNewKeys(t *testing.T) {
	f := newDraftFixture(t)
	a := f.create(f.command("first", "en-US"))
	b := f.create(f.command("second", "ja-JP"))
	if a.Receipt.Metadata.ContentHash != b.Receipt.Metadata.ContentHash {
		t.Fatal("locale changed definition hash")
	}
	f.tx(func(ctx context.Context) error {
		_, e := f.service.EraseSnapshot(ctx, f.scope, content.ErasureCommand{PackageID: a.Receipt.Metadata.PackageID, ErasureID: f.id("erasure", "redact")})
		return e
	})
	for _, c := range []content.CreateCommand{f.command("first", "en-US"), f.command("second", "ja-JP")} {
		got := f.create(c)
		if got.Snapshot.Availability != "erased" || len(got.Snapshot.DefinitionJSON) != 0 || got.Snapshot.ErasedAt.IsZero() {
			t.Fatal("erased body resurrected", got)
		}
		want := a.Receipt
		if c.IdempotencyKey != want.IdempotencyKey {
			want = b.Receipt
		}
		if got.Receipt != want {
			t.Fatal("erasure rewrote original receipt")
		}
	}
	if k, e := f.within(context.Background(), func(ctx context.Context) error {
		_, e := f.service.Create(ctx, f.scope, f.command("new_key", "ko-KR"))
		return e
	}); !errors.Is(e, content.ErrSuppressed) || k != platform.KnownNotCommitted {
		t.Fatal("new key resurrected hash", k, e)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var bodies, snapshots int
		var body *string
		if e := tx.QueryRow(ctx, `SELECT count(*),min(definition_json) FROM dreamecho_content.private_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&bodies, &body); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_content.private_draft_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&snapshots); e != nil {
			return e
		}
		if bodies != 1 || snapshots != 2 || body != nil {
			t.Fatalf("erasure did not preserve deduplicated metadata: %d/%d/%v", bodies, snapshots, body)
		}
		return nil
	})
}

func TestPrivateDraftErasureCannotRestoreBodyOrRewriteMetadata(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("erase_once", "en-US")
	original := f.create(c)
	f.tx(func(ctx context.Context) error {
		_, e := f.service.EraseSnapshot(ctx, f.scope, content.ErasureCommand{PackageID: c.PackageID, ErasureID: f.id("erasure", "once")})
		return e
	})
	for _, query := range []string{
		`UPDATE dreamecho_content.private_definition_bodies SET definition_json=$4,body_state='ACTIVE',erased_at=NULL WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`,
		`DELETE FROM dreamecho_content.draft_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND $4::text<>''`,
		`UPDATE dreamecho_content.private_draft_snapshots SET locale='ja-JP' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND $4::text<>''`,
		`UPDATE dreamecho_content.package_creation_receipts SET request_fingerprint='sha256:'||repeat('a',64) WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND $4::text<>''`,
	} {
		k, e := f.within(context.Background(), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, query, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, string(original.Snapshot.DefinitionJSON))
			return e
		})
		if e == nil || k != platform.KnownNotCommitted {
			t.Fatal("erasure/metadata mutation accepted", k, e)
		}
	}
	got := f.create(c)
	if got.Receipt != original.Receipt || got.Snapshot.Availability != "erased" || len(got.Snapshot.DefinitionJSON) != 0 {
		t.Fatal("negative SQL resurrected original proof/body")
	}
}

func TestPrivateDraftMissingOriginalReceiptCannotCommitPartialSnapshot(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("missing_receipt", "en-US")
	d, e := f.service.DecodeCreate(c.RequestJSON)
	if e != nil {
		t.Fatal(e)
	}
	m := domain.Metadata{PackageID: c.PackageID, DraftID: c.DraftID, Revision: 1, ContentHash: d.ContentHash, Locale: d.Locale}
	m.ETag = domain.DraftETag(m)
	k, e := f.within(context.Background(), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_definition_bodies(tenant_id,principal_id,region,content_hash,definition_json)VALUES($1,$2,$3,$4,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, d.ContentHash, string(d.DefinitionJSON)); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.packages(tenant_id,principal_id,region,package_id,revision,content_hash)VALUES($1,$2,$3,$4,1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.PackageID, d.ContentHash); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,package_id,draft_id,operation_id,revision,content_hash,etag,locale)VALUES($1,$2,$3,$4,$5,$6,1,$7,$8,$9)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.PackageID, c.DraftID, c.OperationID, d.ContentHash, m.ETag, d.Locale)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("missing original receipt commit was not rejected", k, e)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, table := range []string{"packages", "private_definition_bodies", "private_draft_snapshots", "package_creation_receipts"} {
			var n int
			if e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_content."+table+" WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&n); e != nil {
				return e
			}
			if n != 0 {
				t.Fatalf("partial snapshot persisted %s=%d", table, n)
			}
		}
		return nil
	})
}

func TestPrivateDraftAccountScopeRLSAndRuntimeDiscoveryHaveNoGrants(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("private_owner", "en-US")
	original := f.create(c)
	other := content.Scope{TenantID: f.scope.TenantID, PrincipalID: f.id("principal", "other"), Region: f.scope.Region}
	for _, scope := range []content.Scope{other, {TenantID: f.id("tenant", "other"), PrincipalID: other.PrincipalID, Region: other.Region}, {TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: "different-region"}} {
		k, e := f.manager.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, func(ctx context.Context) error {
			got, e := f.service.GetSnapshot(ctx, scope, c.PackageID)
			if !errors.Is(e, content.ErrNotFound) || got.Metadata.PackageID != "" {
				t.Fatal("foreign owner body/metadata visible", got, e)
			}
			tx, _ := platform.Session(ctx)
			var n int
			if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_content.private_definition_bodies`).Scan(&n); e != nil {
				return e
			}
			if n != 0 {
				t.Fatal("RLS exposed foreign body")
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatal(k, e)
		}
	}
	for _, role := range []string{"dreamecho_runtime", "dreamecho_job_discovery"} {
		for _, table := range []string{"private_definition_bodies", "private_draft_snapshots", "package_creation_receipts", "draft_suppressions"} {
			var readable bool
			if e := f.admin.QueryRow(context.Background(), `SELECT has_table_privilege($1,$2,'SELECT')`, role, "dreamecho_content."+table).Scan(&readable); e != nil || readable {
				t.Fatal("private content granted to nonCore role", role, table, e)
			}
		}
	}
	f.tx(func(ctx context.Context) error {
		got, e := f.service.GetSnapshot(ctx, f.scope, c.PackageID)
		if e != nil {
			return e
		}
		if !bytes.Equal(got.DefinitionJSON, original.Snapshot.DefinitionJSON) {
			t.Fatal("pool scope reuse changed original")
		}
		return nil
	})
}

func TestPrivateDraftErasureSerializesNewKeyAdmission(t *testing.T) {
	f := newDraftFixture(t)
	original := f.create(f.command("before_erase", "en-US"))
	locked := make(chan struct{})
	release := make(chan struct{})
	eraseDone := make(chan error, 1)
	go func() {
		k, e := f.within(context.Background(), func(ctx context.Context) error {
			_, e := f.service.EraseSnapshot(ctx, f.scope, content.ErasureCommand{PackageID: original.Receipt.Metadata.PackageID, ErasureID: f.id("erasure", "race")})
			if e != nil {
				return e
			}
			close(locked)
			<-release
			return nil
		})
		if e == nil && k != platform.Committed {
			e = fmt.Errorf("erasure %s", k)
		}
		eraseDone <- e
	}()
	<-locked
	pid := make(chan int, 1)
	createDone := make(chan error, 1)
	go func() {
		_, e := f.within(context.Background(), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var p int
			if e := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&p); e != nil {
				return e
			}
			pid <- p
			_, e := f.service.Create(ctx, f.scope, f.command("after_erase", "ja-JP"))
			return e
		})
		createDone <- e
	}()
	backend := <-pid
	deadline := time.Now().Add(time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var found bool
		if e := f.admin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock' AND wait_event='advisory')`, backend).Scan(&found); e != nil {
			t.Fatal(e)
		}
		if found {
			waiting = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	if e := <-eraseDone; e != nil {
		t.Fatal(e)
	}
	if !waiting {
		t.Fatal("new key did not wait on original content erasure barrier")
	}
	if e := <-createDone; !errors.Is(e, content.ErrSuppressed) {
		t.Fatal("late new key resurrected erased body", e)
	}
}

func TestPrivateDraftConcurrentMissingInspectionsDoNotDeadlockCreation(t *testing.T) {
	f := newDraftFixture(t)
	ready := make(chan struct{}, 2)
	release := make(chan struct{})
	done := make(chan error, 2)
	for n := 0; n < 2; n++ {
		go func(n int) {
			c := f.command(fmt.Sprintf("read_then_create_%d", n), "en-US")
			d, e := f.service.DecodeCreate(c.RequestJSON)
			if e != nil {
				done <- e
				return
			}
			k, e := f.within(context.Background(), func(ctx context.Context) error {
				_, e := f.service.InspectCreation(ctx, f.scope, c.IdempotencyKey, d.RequestFingerprint)
				if !errors.Is(e, content.ErrNotFound) {
					return fmt.Errorf("missing inspection: %w", e)
				}
				ready <- struct{}{}
				<-release
				_, e = f.service.Create(ctx, f.scope, c)
				return e
			})
			if e == nil && k != platform.Committed {
				e = fmt.Errorf("creation %s", k)
			}
			done <- e
		}(n)
	}
	<-ready
	<-ready
	close(release)
	for n := 0; n < 2; n++ {
		if e := <-done; e != nil {
			t.Fatal("readonly missing lookup retained a lock that deadlocked creation", e)
		}
	}
}

func TestPrivateDraftSchemaHasProtectedTables(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, name := range []string{"private_definition_bodies", "private_draft_snapshots", "package_creation_receipts", "draft_suppressions"} {
		var protected bool
		err = pool.QueryRow(context.Background(), `SELECT coalesce((SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE oid=to_regclass($1)),false)`, "dreamecho_content."+name).Scan(&protected)
		if err != nil || !protected {
			t.Fatalf("private draft table %s absent or not forced RLS: %v", name, err)
		}
	}
}
