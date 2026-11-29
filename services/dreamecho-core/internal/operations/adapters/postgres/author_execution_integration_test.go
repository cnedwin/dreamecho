//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type authorExecutionFixture struct {
	t                           *testing.T
	admin, execution, discovery *pgxpool.Pool
	manager                     *platform.Manager
	scope                       domain.Scope
	store                       *adapter.AuthorExecutionStore
	registration                domain.AuthorExecutionServiceRegistration
}

// fixtureLoginPassword is hexadecimal so it can be safely embedded as a SQL literal.
func fixtureLoginPassword(t *testing.T) string {
	t.Helper()
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		t.Fatal("fixture password generation failed")
	}
	return hex.EncodeToString(secret[:])
}

func newAuthorExecutionFixture(t *testing.T) *authorExecutionFixture {
	t.Helper()
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(admin.Close)
	name := strings.TrimPrefix(digest(t.Name()+admin.Config().ConnConfig.Database), "sha256:")[:14]
	execLogin, discoverLogin := "de_ae_"+name, "de_ad_"+name
	create := func(login, group string) *pgxpool.Pool {
		ident := pgx.Identifier{login}.Sanitize()
		password := fixtureLoginPassword(t)
		if _, e := admin.Exec(ctx, "CREATE ROLE "+ident+" LOGIN NOINHERIT NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); e != nil {
			t.Fatal("failed to create fixture login")
		}
		t.Cleanup(func() {
			if _, e := admin.Exec(ctx, "DROP ROLE "+ident); e != nil {
				t.Error(e)
			}
		})
		if _, e := admin.Exec(ctx, "GRANT "+group+" TO "+ident); e != nil {
			t.Fatal(e)
		}
		cfg := admin.Config().Copy()
		cfg.ConnConfig.User = login
		cfg.ConnConfig.Password = password
		p, e := pgxpool.NewWithConfig(ctx, cfg)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(p.Close)
		return p
	}
	f := &authorExecutionFixture{t: t, admin: admin, execution: create(execLogin, "dreamecho_core"), discovery: create(discoverLogin, "dreamecho_job_discovery"), store: adapter.NewAuthorExecutionStore(), scope: domain.Scope{TenantID: typed("tenant", t.Name()+name), PrincipalID: typed("principal", t.Name()+name), Region: "author-execution-test"}}
	f.manager, e = platform.NewManager(f.execution, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	configuration := performanceCanonical(t, map[string]any{"schemaVersion": "1", "kind": "dreamecho.author.execution.local_configuration.v1", "sourcePolicy": map[string]any{}, "handler": map[string]any{}, "offers": []any{}})
	f.registration = domain.AuthorExecutionServiceRegistration{ServiceKey: "local_author_test_" + name, Region: f.scope.Region, ExecutionLogin: execLogin, DiscoveryLogin: discoverLogin, WorkerID: typed("worker", name), WriterID: typed("writer", name), AuthorityIdentityHash: digest("independent fixture authority"), Version: 1, AuthorizationVersion: 1, IsCurrent: true, Active: true, ExecutionKind: "synthetic_fixture", HandlerKey: "local_author_echo_v1", HandlerVersion: digest("handler"), RecipeVersion: digest("recipe"), ConfigurationHash: performanceHash(configuration), CanonicalConfigurationJSON: []byte(configuration), Capabilities: []string{"ugc_text", "ugc_tags"}, OfferKeys: []string{"text_offer", "tag_offer"}}
	return f
}
func (f *authorExecutionFixture) within(fn func(context.Context) error) (platform.CommitKnowledge, error) {
	return f.manager.Within(context.Background(), platform.Scope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}, fn)
}
func (f *authorExecutionFixture) register() {
	f.t.Helper()
	k, e := f.within(func(ctx context.Context) error {
		return f.store.InitializeDevelopmentAuthorExecutionService(ctx, f.registration, true)
	})
	if e != nil || k != platform.Committed {
		var databaseError *pgconn.PgError
		if errors.As(e, &databaseError) {
			f.t.Logf("author execution fixture registration SQL context: %s", databaseError.Where)
		}
		f.t.Fatal(k, e)
	}
}

func TestAuthorExecutionFourConcreteTablesAreForcedRLSAndNoBodyDiscovery(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	for _, name := range []string{"author_execution_services", "author_execution_tasks", "author_execution_events", "author_execution_exclusions"} {
		table := "dreamecho_operations." + name
		var protected, runtime bool
		if e := f.admin.QueryRow(context.Background(), `SELECT relrowsecurity AND relforcerowsecurity,has_table_privilege('dreamecho_runtime',oid,'SELECT,INSERT,UPDATE,DELETE')FROM pg_class WHERE oid=$1::regclass`, table).Scan(&protected, &runtime); e != nil || !protected || runtime {
			t.Fatal("unprotected new table", table, e)
		}
	}
	for _, column := range []string{"configuration_json", "context_recipe_json", "context_hash", "writer_evidence_hash"} {
		var allowed bool
		if e := f.admin.QueryRow(context.Background(), `SELECT has_column_privilege('dreamecho_job_discovery','dreamecho_operations.author_execution_tasks',$1,'SELECT')`, column).Scan(&allowed); e != nil || allowed {
			t.Fatal("discovery leaked private execution metadata", column, e)
		}
	}
	var allowed bool
	if e := f.admin.QueryRow(context.Background(), `SELECT has_column_privilege('dreamecho_job_discovery','dreamecho_operations.author_execution_services','configuration_json','SELECT')`).Scan(&allowed); e != nil || allowed {
		t.Fatal("private physical configuration leaked", e)
	}
}
func TestAuthorExecutionRegistryRequiresActualIndependentLoginsAndExplicitDevelopment(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	k, e := f.within(func(ctx context.Context) error {
		return f.store.InitializeDevelopmentAuthorExecutionService(ctx, f.registration, false)
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, domain.ErrAuthorExecutionInvalid) {
		t.Fatal("implicit fixture enabled", k, e)
	}
	wrong := f.registration
	wrong.ExecutionLogin = f.admin.Config().ConnConfig.User
	k, e = f.within(func(ctx context.Context) error {
		return f.store.InitializeDevelopmentAuthorExecutionService(ctx, wrong, true)
	})
	var pe *pgconn.PgError
	if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "42501" {
		t.Fatal("forged actual execution login registered", k, e)
	}
	f.register()
	discovery := adapter.NewAuthorExecutionDiscovery(f.discovery)
	w, e := discovery.DiscoveryWitness(context.Background())
	if e != nil || w.ExecutionLogin != f.registration.ExecutionLogin || w.DiscoveryLogin != f.registration.DiscoveryLogin {
		t.Fatal("actual discovery witness", w, e)
	}
	if _, e = adapter.NewAuthorExecutionDiscovery(f.execution).DiscoveryWitness(context.Background()); e == nil {
		t.Fatal("execution login obtained discovery permission")
	}
}
func TestAuthorExecutionRegistryHistoryAndPrivateReadRemainExact(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	f.register()
	first := f.registration
	k, e := f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_services SET is_current=false WHERE region=$1 AND service_key=$2 AND service_version=1`, f.scope.Region, first.ServiceKey)
		return e
	})
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	f.registration.Version = 2
	f.registration.ConfigurationHash = first.ConfigurationHash
	f.register()
	k, e = f.within(func(ctx context.Context) error {
		old, e := f.store.ReadService(ctx, first.ServiceKey, first.Region, 1)
		if e != nil {
			return e
		}
		current, e := f.store.ReadService(ctx, first.ServiceKey, first.Region, 0)
		if e != nil {
			return e
		}
		if old.Version != 1 || old.IsCurrent || current.Version != 2 || !current.IsCurrent || !old.Active || string(old.CanonicalConfigurationJSON) != string(first.CanonicalConfigurationJSON) {
			t.Fatal("history changed", old, current)
		}
		tx, _ := platform.Session(ctx)
		_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_services SET handler_version=$3 WHERE region=$1 AND service_key=$2`, first.Region, first.ServiceKey, digest("silently replaced old handler"))
		return e
	})
	var pe *pgconn.PgError
	if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
		t.Fatal("historical physical configuration mutated", k, e)
	}
}
func TestAuthorExecutionDiscoveryRejectsReachableCorePrivilege(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	f.register()
	login := pgx.Identifier{f.registration.DiscoveryLogin}.Sanitize()
	if _, e := f.admin.Exec(context.Background(), "GRANT dreamecho_core TO "+login); e != nil {
		t.Fatal(e)
	}
	if _, e := adapter.NewAuthorExecutionDiscovery(f.discovery).DiscoveryWitness(context.Background()); e == nil {
		t.Fatal("discovery acquired Core authority through membership")
	}
	k, e := f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_services SET active=false,authorization_version=authorization_version+1 WHERE region=$1 AND service_key=$2`, f.scope.Region, f.registration.ServiceKey)
		return e
	})
	var pe *pgconn.PgError
	if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "42501" {
		t.Fatal("unsafe reachable privilege was ignored", k, e)
	}
}
