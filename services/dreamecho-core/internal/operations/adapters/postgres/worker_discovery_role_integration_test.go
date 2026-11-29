//go:build integration

package postgres_test

import (
	"context"
	"testing"

	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	"github.com/jackc/pgx/v5"
)

func discoveryRoleGroup(t *testing.T, f *fixture, label, attribute string) string {
	t.Helper()
	name := "dreamecho_qg_" + digest(t.Name() + f.pool.Config().ConnConfig.Database + label)[7:31]
	identifier := pgx.Identifier{name}.Sanitize()
	if _, err := f.pool.Exec(context.Background(), "CREATE ROLE "+identifier+" NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.pool.Exec(context.Background(), "DROP ROLE "+identifier); err != nil {
			t.Errorf("drop only this test's group: %v", err)
		}
	})
	if attribute != "" {
		switch attribute {
		case "SUPERUSER", "BYPASSRLS", "CREATEDB", "CREATEROLE", "REPLICATION":
		default:
			t.Fatal("unsupported test role attribute")
		}
		if _, err := f.pool.Exec(context.Background(), "ALTER ROLE "+identifier+" "+attribute); err != nil {
			t.Fatal(err)
		}
	}
	return name
}

func grantDiscoveryRole(t *testing.T, f *fixture, parent, member string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), "GRANT "+pgx.Identifier{parent}.Sanitize()+" TO "+pgx.Identifier{member}.Sanitize()); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerDiscoveryRoleRejectsReachablePrivilegedGroups(t *testing.T) {
	for _, attribute := range []string{"SUPERUSER", "BYPASSRLS", "CREATEDB", "CREATEROLE", "REPLICATION"} {
		for _, depth := range []string{"direct", "nested"} {
			t.Run(attribute+"/"+depth, func(t *testing.T) {
				f := newFixture(t, false)
				command := f.command("privileged-role-discovery")
				f.accept(command)
				_, login := routeWorkerJob(t, f, command)
				discovery := adapter.NewWorkerDiscovery(workerLoginPool(t, f, login))
				if _, err := discovery.DiscoveryWitness(context.Background()); err != nil {
					t.Fatal("normal discovery login was not admitted before the misgrant", err)
				}
				privileged := discoveryRoleGroup(t, f, "privileged", attribute)
				member := login
				if depth == "nested" {
					member = discoveryRoleGroup(t, f, "bridge", "")
					grantDiscoveryRole(t, f, member, login)
				}
				grantDiscoveryRole(t, f, privileged, member)
				var inherited, directAttributesSafe bool
				if err := f.pool.QueryRow(context.Background(), `SELECT pg_has_role($1,$2,'MEMBER'),NOT (rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole OR rolreplication) FROM pg_catalog.pg_roles WHERE rolname=$1`, login, privileged).Scan(&inherited, &directAttributesSafe); err != nil || !inherited || !directAttributesSafe {
					t.Fatalf("expected a low-attribute login with a real reachable privileged group: inherited=%t safe=%t error=%v", inherited, directAttributesSafe, err)
				}
				if _, err := discovery.DiscoveryWitness(context.Background()); err == nil {
					t.Error("reachable privileged group was accepted as a restricted discovery witness")
				}
				if _, err := discovery.Discover(context.Background(), 32); err == nil {
					t.Error("discovery bypassed the reachable-role privilege check")
				}
			})
		}
	}
}

func TestWorkerDiscoveryRoleAllowsOrdinaryNestedGroups(t *testing.T) {
	f := newFixture(t, false)
	command := f.command("ordinary-role-discovery")
	f.accept(command)
	_, login := routeWorkerJob(t, f, command)
	pool := workerLoginPool(t, f, login)
	outer := discoveryRoleGroup(t, f, "outer", "")
	inner := discoveryRoleGroup(t, f, "inner", "")
	grantDiscoveryRole(t, f, outer, inner)
	grantDiscoveryRole(t, f, inner, login)
	discovery := adapter.NewWorkerDiscovery(pool)
	witness, err := discovery.DiscoveryWitness(context.Background())
	if err != nil || witness.ServiceLogin != login || witness.Region != f.scope.Region {
		t.Fatalf("ordinary nested membership was not admitted: %+v %v", witness, err)
	}
	jobs, err := discovery.Discover(context.Background(), 32)
	if err != nil || len(jobs) != 1 || jobs[0].JobID != command.JobID || jobs[0].Scope != f.scope {
		t.Fatalf("ordinary discovery lost its original assigned metadata: %+v %v", jobs, err)
	}
}
