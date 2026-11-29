//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// a14InstallMountPhaseProfile is for one owned disposable fixture only, after
// the caller has validated its profile output path. Logged phases contain no
// identifiers, SQL arguments, source text, or row payloads.
func a14InstallMountPhaseProfile(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if os.Getenv("DREAMECHO_A14_PROFILE") != "1" {
		return
	}
	ctx := context.Background()
	const signature = "dreamecho_memory.mount_branch_fork(text,text,text,text,text,text,bigint,timestamp with time zone,jsonb)"
	read := func() (string, error) {
		var definition string
		e := pool.QueryRow(ctx, `SELECT pg_catalog.pg_get_functiondef($1::pg_catalog.regprocedure)`, signature).Scan(&definition)
		return definition, e
	}
	original, err := read()
	if err != nil {
		t.Fatalf("A14 phase read definition: %v", err)
	}
	modified := original
	replace := func(anchor, replacement string) {
		t.Helper()
		if n := strings.Count(modified, anchor); n != 1 {
			t.Fatalf("A14 phase anchor count=%d", n)
		}
		modified = strings.Replace(modified, anchor, replacement, 1)
	}
	replace("DECLARE command ", "DECLARE a14_phase_stamp timestamptz=clock_timestamp(); command ")
	log := func(phase string) string {
		return fmt.Sprintf(" RAISE LOG 'A14_PHASE %s elapsed_ms=%%',extract(epoch from clock_timestamp()-a14_phase_stamp)*1000; a14_phase_stamp=clock_timestamp();\n", phase)
	}
	replace(" payload=expected;", " payload=expected;\n"+log("export"))
	replace(" -- All original links are inserted before any child source, as before.", log("links")+" -- All original links are inserted before any child source, as before.")
	replace(" FOREACH n IN ARRAY ARRAY['source_bodies','dependencies','source_grants','disclosure_grants']LOOP", log("sources")+" FOREACH n IN ARRAY ARRAY['source_bodies','dependencies','source_grants','disclosure_grants']LOOP")
	replace("   END CASE;", "   END CASE;\n   RAISE LOG 'A14_PHASE copy.% elapsed_ms=%',n,extract(epoch from clock_timestamp()-a14_phase_stamp)*1000; a14_phase_stamp=clock_timestamp();")
	replace(" -- These records preserve original acquisitions without creating observations,", log("copies")+" -- These records preserve original acquisitions without creating observations,")
	replace(" PERFORM set_config('dreamecho.observer_id',prior_observer,true);", log("aliases")+" PERFORM set_config('dreamecho.observer_id',prior_observer,true);")
	apply := func(definition string) error {
		tx, e := pool.Begin(ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(ctx)
		if _, e = tx.Exec(ctx, `SET LOCAL ROLE dreamecho_migration_owner`); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, definition); e != nil {
			return e
		}
		return tx.Commit(ctx)
	}
	if err = apply(modified); err != nil {
		t.Fatalf("A14 phase install: %v", err)
	}
	// Install cleanup immediately after successful mutation, even if readback fails.
	t.Cleanup(func() {
		if e := apply(original); e != nil {
			t.Errorf("A14 phase restore: %v", e)
			return
		}
		actual, e := read()
		if e != nil {
			t.Errorf("A14 phase restore readback: %v", e)
			return
		}
		wantHash := sha256.Sum256([]byte(original))
		actualHash := sha256.Sum256([]byte(actual))
		if actualHash != wantHash {
			t.Errorf("A14 phase restore hash mismatch: wanted %s got %s", hex.EncodeToString(wantHash[:]), hex.EncodeToString(actualHash[:]))
		}
	})
	actual, err := read()
	if err != nil {
		t.Fatalf("A14 phase install readback: %v", err)
	}
	wantHash := sha256.Sum256([]byte(modified))
	actualHash := sha256.Sum256([]byte(actual))
	if wantHash != actualHash {
		t.Fatal("A14 phase install readback mismatch")
	}
}
