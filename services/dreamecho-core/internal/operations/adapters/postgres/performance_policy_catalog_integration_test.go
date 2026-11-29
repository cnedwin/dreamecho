//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These tests exercise storage as the non-owner Core role. No world, turn,
// reservation or mocked database is constructed for tenant policy storage.
type performanceCatalogFixture struct {
	t       *testing.T
	pool    *pgxpool.Pool
	manager *platform.Manager
	scope   platform.Scope
}

func performanceCatalogFixtureFor(t *testing.T, role string) *performanceCatalogFixture {
	t.Helper()
	dsn := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("real disposable PostgreSQL required")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	manager, err := platform.NewManager(pool, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	f := &performanceCatalogFixture{t: t, pool: pool, manager: manager, scope: platform.Scope{TenantID: typed("tenant", t.Name()), PrincipalID: typed("principal", t.Name()), Region: "policy-storage-test"}}
	_, err = f.tx(func(ctx context.Context, tx platform.Executor) error {
		var current string
		if e := tx.QueryRow(ctx, "SELECT current_user").Scan(&current); e != nil {
			return e
		}
		if current != "dreamecho_core" {
			return fmt.Errorf("expected non-owner Core role, got %s", current)
		}
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,11,1,true)", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, "INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,$5,1,$6)", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, typed("membership", t.Name()), role, time.Now().Add(time.Hour))
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *performanceCatalogFixture) tx(fn func(context.Context, platform.Executor) error) (platform.CommitKnowledge, error) {
	return f.manager.Within(context.Background(), f.scope, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		return fn(ctx, tx)
	})
}
func performanceRequireDenial(t *testing.T, err error) {
	t.Helper()
	var pgerr *pgconn.PgError
	if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
		t.Fatalf("expected actual current-authority permission denial, got %v", err)
	}
}
func performanceCanonical(t *testing.T, v any) string {
	t.Helper()
	raw, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil {
		t.Fatal(e)
	}
	return string(raw)
}
func performanceHash(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return "sha256:" + hex.EncodeToString(h[:])
}
func performanceDefinition(t *testing.T, label string) string {
	modes := []any{}
	for _, key := range []string{"quick_chat", "deep_story", "soul_mate"} {
		modes = append(modes, map[string]any{"key": key, "label": map[string]any{"en": label, "zh": "策略 雪 🙂"}, "enabled": false, "defaultTextOfferKey": nil, "defaultTtsOfferKey": nil, "textOfferKeys": []any{}, "ttsOfferKeys": []any{}})
	}
	return performanceCanonical(t, map[string]any{"schemaVersion": "1", "models": []any{}, "routes": []any{}, "offers": []any{}, "modes": modes, "subscriptions": []any{}, "quotaPolicies": []any{}, "quotaCalendar": map[string]any{"timezone": "UTC", "monthKind": "calendar", "counterSettlement": "committed_success"}})
}

type performanceWrite struct {
	policy, operation, key, body, tag, fingerprint, previousTag string
	revision                                                    int
	epoch, authorization                                        int
	omitPrevious                                                bool
}

func performanceWriteFor(f *performanceCatalogFixture, label string, revision int, body, previousTag string) performanceWrite {
	id := typed("policy", f.t.Name())
	kind := "performance_policy.create"
	envelope := map[string]any{"kind": "dreamecho.operations.performance_policy.create.v1", "request": map[string]any{"definition": json.RawMessage(body)}}
	if revision > 1 {
		kind = "performance_policy.update"
		envelope = map[string]any{"ifMatch": previousTag, "kind": "dreamecho.operations.performance_policy.update.v1", "policyId": id, "request": map[string]any{"definition": json.RawMessage(body)}}
	}
	meta := performanceCanonical(f.t, map[string]any{"contentHash": performanceHash(body), "policyId": id, "revision": revision})
	h := sha256.Sum256([]byte(meta))
	_ = kind
	return performanceWrite{policy: id, operation: typed("operation", f.t.Name()+label), key: "performance_policy_key_" + label, body: body, revision: revision, previousTag: previousTag, tag: `"dreamecho-performance-policy-` + hex.EncodeToString(h[:]) + `"`, fingerprint: performanceHash(performanceCanonical(f.t, envelope)), epoch: 11, authorization: 1}
}
func (f *performanceCatalogFixture) write(ctx context.Context, tx platform.Executor, w performanceWrite, parts string) error {
	var at time.Time
	if e := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&at); e != nil {
		return e
	}
	kind := "performance_policy.create"
	var previous any
	var ifMatch any
	if w.revision > 1 {
		kind = "performance_policy.update"
		previous = w.revision - 1
		ifMatch = w.previousTag
	}
	if w.omitPrevious {
		previous = nil
	}
	if strings.Contains(parts, "body") {
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_bodies(tenant_id,region,content_hash,definition_json) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, f.scope.TenantID, f.scope.Region, performanceHash(w.body), w.body); e != nil {
			return e
		}
	}
	if strings.Contains(parts, "revision") {
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_revisions(tenant_id,region,policy_id,revision,content_hash,etag,published_by,published_at,operation_id,operation_kind) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, f.scope.TenantID, f.scope.Region, w.policy, w.revision, performanceHash(w.body), w.tag, f.scope.PrincipalID, at, w.operation, kind); e != nil {
			return e
		}
	}
	if strings.Contains(parts, "command") {
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_commands(tenant_id,region,principal_id,operation_id,operation_kind,idempotency_key,request_fingerprint,policy_id,previous_revision,previous_etag,revision,accepted_session_epoch,accepted_authorization_version,published_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, f.scope.TenantID, f.scope.Region, f.scope.PrincipalID, w.operation, kind, w.key, w.fingerprint, w.policy, previous, ifMatch, w.revision, w.epoch, w.authorization, at); e != nil {
			return e
		}
	}
	if strings.Contains(parts, "head") {
		if w.revision == 1 {
			_, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_heads(tenant_id,region,policy_id,revision,operation_id) VALUES($1,$2,$3,$4,$5)`, f.scope.TenantID, f.scope.Region, w.policy, w.revision, w.operation)
			return e
		}
		tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.performance_policy_heads SET revision=$4,operation_id=$5 WHERE tenant_id=$1 AND region=$2 AND policy_id=$3 AND revision=$6`, f.scope.TenantID, f.scope.Region, w.policy, w.revision, w.operation, w.revision-1)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return errors.New("stale policy CAS")
		}
	}
	return nil
}

const performanceComplete = "body revision command head"

func (f *performanceCatalogFixture) writeResult(w performanceWrite, parts string) (platform.CommitKnowledge, error) {
	return f.tx(func(ctx context.Context, tx platform.Executor) error { return f.write(ctx, tx, w, parts) })
}
func (f *performanceCatalogFixture) mustWrite(w performanceWrite) {
	f.t.Helper()
	k, e := f.writeResult(w, performanceComplete)
	if e != nil || k != platform.Committed {
		f.t.Fatalf("policy transaction %s: %v", k, e)
	}
}
func (f *performanceCatalogFixture) counts() (b, r, h, c int) {
	f.t.Helper()
	_, e := f.tx(func(ctx context.Context, tx platform.Executor) error {
		return tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_operations.performance_policy_bodies),(SELECT count(*) FROM dreamecho_operations.performance_policy_revisions),(SELECT count(*) FROM dreamecho_operations.performance_policy_heads),(SELECT count(*) FROM dreamecho_operations.performance_policy_commands)`).Scan(&b, &r, &h, &c)
	})
	if e != nil {
		f.t.Fatal(e)
	}
	return
}

func TestPerformancePolicyCatalogExactHistoryAndCanonicalIdentities(t *testing.T) {
	f := performanceCatalogFixtureFor(t, "OPERATOR")
	body := performanceDefinition(t, "First literal é é")
	first := performanceWriteFor(f, "first", 1, body, "")
	f.mustWrite(first)
	second := performanceWriteFor(f, "second", 2, performanceDefinition(t, "Second"), first.tag)
	f.mustWrite(second)
	_, e := f.tx(func(ctx context.Context, tx platform.Executor) error {
		var gotBody, tag, fp string
		var rev int
		if e := tx.QueryRow(ctx, `SELECT b.definition_json,r.etag,c.request_fingerprint,h.revision FROM dreamecho_operations.performance_policy_commands c JOIN dreamecho_operations.performance_policy_revisions r USING(tenant_id,region,policy_id,revision,operation_id) JOIN dreamecho_operations.performance_policy_bodies b USING(tenant_id,region,content_hash) JOIN dreamecho_operations.performance_policy_heads h USING(tenant_id,region,policy_id) WHERE c.idempotency_key=$1`, first.key).Scan(&gotBody, &tag, &fp, &rev); e != nil {
			return e
		}
		if gotBody != body || tag != first.tag || fp != first.fingerprint || rev != 2 {
			return errors.New("original policy history changed")
		}
		var sqlTag, sqlFP string
		if e := tx.QueryRow(ctx, `SELECT dreamecho_operations.performance_policy_entity_tag($1,$2,$3),dreamecho_operations.performance_policy_fingerprint($4,$1,$5,$6)`, second.policy, second.revision, performanceHash(second.body), "performance_policy.update", first.tag, second.body).Scan(&sqlTag, &sqlFP); e != nil {
			return e
		}
		if sqlTag != second.tag || sqlFP != second.fingerprint {
			return errors.New("SQL fixed-envelope identity differs from independent JCS math")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}
func TestPerformancePolicyCatalogRejectsPartialAndIncorrectIdentity(t *testing.T) {
	for _, parts := range []string{"body", "body revision", "body revision command", "body revision head", "body command head"} {
		t.Run(strings.ReplaceAll(parts, " ", "_"), func(t *testing.T) {
			f := performanceCatalogFixtureFor(t, "OPERATOR")
			w := performanceWriteFor(f, "partial", 1, performanceDefinition(t, "Partial"), "")
			if _, e := f.writeResult(w, parts); e == nil {
				t.Fatal("partial policy committed")
			}
			b, r, h, c := f.counts()
			if b+r+h+c != 0 {
				t.Fatalf("partial rows survived: %d/%d/%d/%d", b, r, h, c)
			}
		})
	}
	for _, bad := range []string{"tag", "fingerprint", "epoch", "authorization"} {
		t.Run(bad, func(t *testing.T) {
			f := performanceCatalogFixtureFor(t, "OPERATOR")
			w := performanceWriteFor(f, "bad", 1, performanceDefinition(t, "Bad identity"), "")
			switch bad {
			case "tag":
				w.tag = `"dreamecho-performance-policy-` + strings.Repeat("0", 64) + `"`
			case "fingerprint":
				w.fingerprint = "sha256:" + strings.Repeat("0", 64)
			case "epoch":
				w.epoch++
			case "authorization":
				w.authorization++
			}
			if _, e := f.writeResult(w, performanceComplete); e == nil {
				t.Fatal("incorrect identity committed")
			}
			b, r, h, c := f.counts()
			if b+r+h+c != 0 {
				t.Fatal("bad identity left rows")
			}
		})
	}
}
func TestPerformancePolicyCatalogRequiresCompleteUpdatePredecessor(t *testing.T) {
	f := performanceCatalogFixtureFor(t, "OPERATOR")
	first := performanceWriteFor(f, "first", 1, performanceDefinition(t, "First"), "")
	f.mustWrite(first)
	next := performanceWriteFor(f, "next", 2, performanceDefinition(t, "Second"), first.tag)
	next.omitPrevious = true
	if _, e := f.writeResult(next, performanceComplete); e == nil {
		t.Fatal("update omitted immutable predecessor metadata")
	}
	b, r, h, c := f.counts()
	if b != 1 || r != 1 || h != 1 || c != 1 {
		t.Fatal("invalid predecessor left partial rows")
	}
}
func TestPerformancePolicyCatalogConcurrentCASAndOriginalKeyConflict(t *testing.T) {
	f := performanceCatalogFixtureFor(t, "OPERATOR")
	first := performanceWriteFor(f, "original", 1, performanceDefinition(t, "Original"), "")
	f.mustWrite(first)
	var group sync.WaitGroup
	results := make(chan error, 2)
	for _, label := range []string{"left", "right"} {
		w := performanceWriteFor(f, label, 2, performanceDefinition(t, label), first.tag)
		group.Add(1)
		go func() { defer group.Done(); _, e := f.writeResult(w, performanceComplete); results <- e }()
	}
	group.Wait()
	close(results)
	wins := 0
	for e := range results {
		if e == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("concurrent CAS winners %d", wins)
	}
	var currentTag string
	_, e := f.tx(func(ctx context.Context, tx platform.Executor) error {
		return tx.QueryRow(ctx, `SELECT r.etag FROM dreamecho_operations.performance_policy_heads h JOIN dreamecho_operations.performance_policy_revisions r USING(tenant_id,region,policy_id,revision,operation_id)`).Scan(&currentTag)
	})
	if e != nil {
		t.Fatal(e)
	}
	w := performanceWriteFor(f, "changed", 3, performanceDefinition(t, "Changed original body"), currentTag)
	w.key = first.key
	if _, e := f.writeResult(w, performanceComplete); e == nil {
		t.Fatal("same key with different body committed")
	}
	b, r, h, c := f.counts()
	if b != 2 || r != 2 || h != 1 || c != 2 {
		t.Fatalf("CAS/key conflict left partial rows %d/%d/%d/%d", b, r, h, c)
	}
}
func TestPerformancePolicyCatalogCurrentOperatorScopeAndRevocation(t *testing.T) {
	for _, role := range []string{"PLAYER", "AUTHOR"} {
		t.Run(role, func(t *testing.T) {
			f := performanceCatalogFixtureFor(t, role)
			_, e := f.writeResult(performanceWriteFor(f, "denied", 1, performanceDefinition(t, "Denied"), ""), performanceComplete)
			performanceRequireDenial(t, e)
		})
	}
	for _, change := range []string{"expired", "inactive", "auth_version", "region"} {
		t.Run(change, func(t *testing.T) {
			f := performanceCatalogFixtureFor(t, "OPERATOR")
			if change == "expired" {
				_, e := f.pool.Exec(context.Background(), `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()-interval '1 second' WHERE tenant_id=$1`, f.scope.TenantID)
				if e != nil {
					t.Fatal(e)
				}
			}
			if change == "inactive" {
				_, e := f.pool.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1`, f.scope.TenantID)
				if e != nil {
					t.Fatal(e)
				}
			}
			if change == "auth_version" {
				_, e := f.pool.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET authorization_version=2 WHERE tenant_id=$1`, f.scope.TenantID)
				if e != nil {
					t.Fatal(e)
				}
			}
			if change == "region" {
				f.scope.Region = "foreign-region"
			}
			_, e := f.writeResult(performanceWriteFor(f, "denied", 1, performanceDefinition(t, "Denied"), ""), performanceComplete)
			performanceRequireDenial(t, e)
		})
	}
}
func TestPerformancePolicyCatalogTenantReadAndOperatorOwnedOriginals(t *testing.T) {
	f := performanceCatalogFixtureFor(t, "OPERATOR")
	f.mustWrite(performanceWriteFor(f, "owner", 1, performanceDefinition(t, "Private provider catalog"), ""))
	other := f.scope
	other.PrincipalID = typed("principal", t.Name()+"reader")
	_, e := f.manager.Within(context.Background(), other, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)", other.TenantID, other.PrincipalID, other.Region); e != nil {
			return e
		}
		var bodies, commands int
		if e := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_operations.performance_policy_bodies),(SELECT count(*) FROM dreamecho_operations.performance_policy_commands)`).Scan(&bodies, &commands); e != nil {
			return e
		}
		if bodies != 1 || commands != 0 {
			return errors.New("internal tenant read or command owner boundary wrong")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	other.Region = "other-region"
	_, e = f.manager.Within(context.Background(), other, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var count int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_operations.performance_policy_bodies`).Scan(&count); e != nil {
			return e
		}
		if count != 0 {
			return errors.New("foreign region read policy")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.pool.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1`, f.scope.TenantID)
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.tx(func(ctx context.Context, tx platform.Executor) error {
		var count int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_operations.performance_policy_commands`).Scan(&count); e != nil {
			return e
		}
		if count != 0 {
			return errors.New("revoked operator read original commands")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}
func TestPerformancePolicyCatalogImmutableRowsAndRestrictedRoles(t *testing.T) {
	f := performanceCatalogFixtureFor(t, "OPERATOR")
	f.mustWrite(performanceWriteFor(f, "immutable", 1, performanceDefinition(t, "Immutable"), ""))
	for _, table := range []string{"bodies", "revisions", "heads", "commands"} {
		_, e := f.tx(func(ctx context.Context, tx platform.Executor) error {
			_, e := tx.Exec(ctx, "DELETE FROM dreamecho_operations.performance_policy_"+table)
			return e
		})
		if e == nil {
			t.Fatal("policy history deleted: " + table)
		}
	}
	for _, role := range []string{"dreamecho_runtime", "dreamecho_job_discovery"} {
		for _, table := range []string{"bodies", "revisions", "heads", "commands"} {
			var allowed bool
			if e := f.pool.QueryRow(context.Background(), `SELECT has_table_privilege($1,$2,'SELECT,INSERT,UPDATE,DELETE')`, role, "dreamecho_operations.performance_policy_"+table).Scan(&allowed); e != nil {
				t.Fatal(e)
			}
			if allowed {
				t.Fatalf("%s has policy table privileges", role)
			}
		}
	}
	var owner, forced bool
	if e := f.pool.QueryRow(context.Background(), `SELECT pg_get_userbyid(relowner)='dreamecho_core',relrowsecurity AND relforcerowsecurity FROM pg_class WHERE oid='dreamecho_operations.performance_policy_bodies'::regclass`).Scan(&owner, &forced); e != nil {
		t.Fatal(e)
	}
	if owner || !forced {
		t.Fatal("Core ownership or nonforced RLS")
	}
}
func TestPerformancePolicyCatalogBodyBudgetAndRawHashRejectWhole(t *testing.T) {
	for _, bad := range []string{"hash", "oversize", "root"} {
		t.Run(bad, func(t *testing.T) {
			f := performanceCatalogFixtureFor(t, "OPERATOR")
			body := performanceDefinition(t, "Valid")
			hash := performanceHash(body)
			if bad == "hash" {
				hash = "sha256:" + strings.Repeat("0", 64)
			}
			if bad == "oversize" {
				body = `{"s":"` + strings.Repeat("雪", 87382) + `"}`
				hash = performanceHash(body)
			}
			if bad == "root" {
				body = `[]`
				hash = performanceHash(body)
			}
			_, e := f.tx(func(ctx context.Context, tx platform.Executor) error {
				_, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_bodies VALUES($1,$2,$3,$4)`, f.scope.TenantID, f.scope.Region, hash, body)
				return e
			})
			if e == nil {
				t.Fatal("invalid body admitted")
			}
			b, r, h, c := f.counts()
			if b+r+h+c != 0 {
				t.Fatal("invalid body left partial rows")
			}
		})
	}
}
