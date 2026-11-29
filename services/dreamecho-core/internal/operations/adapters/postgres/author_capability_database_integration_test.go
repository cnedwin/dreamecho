//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestAuthorCapabilityDatabaseFoundation exercises the installed V2 foundation;
// it does not establish quote, supplier, billing, or product acceptance.
func TestAuthorCapabilityDatabaseFoundation(t *testing.T) {
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal("test database configuration unavailable")
	}
	t.Cleanup(admin.Close)
	if err = admin.Ping(ctx); err != nil {
		t.Fatal("test database unavailable")
	}
	cases, err := os.ReadFile("testdata/author_capability_procurement_cases.sql")
	if err != nil {
		t.Fatal("procurement contract cases unavailable")
	}
	// These execute the actual installed SQL function, including malformed
	// nested objects and RFC 3339 calendar/offset boundary controls.
	if _, err = admin.Exec(ctx, string(cases)); err != nil {
		t.Fatal("procurement SQL contract controls failed", err)
	}

	tables := []string{
		"dreamecho_operations.image_video_execution_backends",
		"dreamecho_operations.capability_execution_quotes",
		"dreamecho_operations.image_video_execution_jobs",
		"dreamecho_operations.capability_execution_health",
		"dreamecho_operations.capability_execution_dispatches",
		"dreamecho_operations.capability_execution_observations",
		"dreamecho_operations.capability_execution_provider_jobs",
		"dreamecho_operations.image_video_execution_stages",
		"dreamecho_operations.capability_execution_health_events",
		"dreamecho_operations.image_video_execution_assets",
		"dreamecho_operations.image_video_execution_erasure_acks",
		"dreamecho_operations.image_video_result_exclusions",
		"dreamecho_content.image_video_adoptions",
		"dreamecho_content.image_video_adoption_heads",
		"dreamecho_operations.capability_resolution_authorities",
		"dreamecho_operations.capability_execution_resolutions",
		"dreamecho_operations.capability_resolution_health_events",
		"dreamecho_operations.author_capability_backends",
		"dreamecho_operations.author_capability_attempt_lineage",
		"dreamecho_operations.author_capability_observations",
		"dreamecho_operations.author_capability_completions",
		"dreamecho_operations.author_capability_health_events",
	}
	for _, table := range tables {
		var protected, runtimeWrite, discoveryWrite bool
		err := admin.QueryRow(ctx, `SELECT c.relrowsecurity AND c.relforcerowsecurity,
            has_table_privilege('dreamecho_runtime', c.oid, 'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER'),
            has_table_privilege('dreamecho_job_discovery', c.oid, 'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
            FROM pg_class c WHERE c.oid=to_regclass($1) AND c.relkind='r'`, table).Scan(&protected, &runtimeWrite, &discoveryWrite)
		if err != nil || !protected || runtimeWrite || discoveryWrite {
			t.Fatalf("V2 table missing or unsafe: %s", table)
		}
	}
	var bytes [32]byte
	if _, err = rand.Read(bytes[:]); err != nil {
		t.Fatal("fixture randomness unavailable")
	}
	password := hex.EncodeToString(bytes[:])
	if _, err = rand.Read(bytes[:]); err != nil {
		t.Fatal("fixture randomness unavailable")
	}
	role := "de_v2_noncore_" + hex.EncodeToString(bytes[:8])
	quoted := pgx.Identifier{role}.Sanitize()
	// Password is generated as hex only and cannot contain SQL literal syntax.
	if _, err = admin.Exec(ctx, "CREATE ROLE "+quoted+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); err != nil {
		t.Fatal("fixture login creation failed")
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP ROLE "+quoted); err != nil {
			t.Error("fixture login cleanup failed")
		}
	})
	cfg := admin.Config().Copy()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = role, password
	outsider, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("fixture login configuration failed")
	}
	t.Cleanup(outsider.Close)
	var actual string
	if err := outsider.QueryRow(ctx, "SELECT session_user").Scan(&actual); err != nil || actual != role {
		t.Fatal("fixture login authentication or identity failed")
	}
	const routePredicate = "dreamecho_operations.author_capability_initial_route_allowed(dreamecho_commerce.performance_admissions,jsonb)"
	for _, login := range []string{"dreamecho_core", "dreamecho_runtime", "dreamecho_job_discovery", role} {
		var allowed bool
		if err := admin.QueryRow(ctx, `SELECT has_function_privilege($1,$2,'EXECUTE')`, login, routePredicate).Scan(&allowed); err != nil || allowed != (login == "dreamecho_core") {
			t.Fatal("initial-route predicate privilege boundary mismatch")
		}
	}
	for _, table := range tables {
		schema, name, _ := strings.Cut(table, ".")
		quotedTable := pgx.Identifier{schema, name}.Sanitize()
		for _, query := range []string{"SELECT 1 FROM " + quotedTable + " LIMIT 1", "INSERT INTO " + quotedTable + " DEFAULT VALUES"} {
			_, err := outsider.Exec(ctx, query)
			var pgerr *pgconn.PgError
			if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
				t.Fatalf("non-Core access did not return permission denial for %s", table)
			}
		}
	}
	var expr string
	err = admin.QueryRow(ctx, `SELECT pg_get_expr(c.conbin,c.conrelid) FROM pg_constraint c
        WHERE c.conrelid='dreamecho_operations.image_video_execution_jobs'::regclass AND c.contype='c'
        AND (SELECT array_agg(a.attname::text ORDER BY a.attname::text) FROM unnest(c.conkey) k
             JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=k)
            = ARRAY['claim_id','deadline_at','lease_epoch','lease_until']::text[]`).Scan(&expr)
	if err != nil {
		t.Fatal("lease constraint missing or ambiguous")
	}
	eval := fmt.Sprintf(`SELECT coalesce((%s),true) FROM (SELECT $1::bigint AS lease_epoch,$2::text AS claim_id,$3::timestamptz AS lease_until,$4::timestamptz AS deadline_at) synthetic`, expr)
	now := time.Now().UTC()
	claim := "synthetic-claim"
	for _, tc := range []struct {
		epoch int64
		claim *string
		until *time.Time
		want  bool
	}{
		{0, nil, nil, true}, {1, &claim, nil, false}, {1, &claim, &now, true},
	} {
		var accepted bool
		if err := admin.QueryRow(ctx, eval, tc.epoch, tc.claim, tc.until, now.Add(time.Hour)).Scan(&accepted); err != nil || accepted != tc.want {
			t.Fatal("lease CHECK does not reject a null active lease or failed control")
		}
	}
}
