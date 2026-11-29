//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type a14FunctionStat struct {
	Schema   string  `json:"schema"`
	Function string  `json:"function"`
	Calls    int64   `json:"calls"`
	TotalMS  float64 `json:"total_ms"`
	SelfMS   float64 `json:"self_ms"`
}

// a14StartFunctionProfile is opt-in and operates only on the disposable fixture database.
func a14StartFunctionProfile(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if os.Getenv("DREAMECHO_A14_PROFILE") != "1" {
		return
	}
	output := os.Getenv("DREAMECHO_A14_PROFILE_OUTPUT")
	_, source, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(output) {
		t.Fatal("A14 profile requires an absolute owned work output path")
	}
	root := filepath.Dir(source)
	for n := 0; n < 6; n++ {
		root = filepath.Dir(root)
	}
	work := filepath.Join(root, "work")
	parent := filepath.Clean(filepath.Dir(output))
	if !strings.EqualFold(filepath.Dir(parent), work) || !regexp.MustCompile(`^author-v2-owned-pg-[0-9a-f]{32}$`).MatchString(filepath.Base(parent)) || filepath.Base(output) != "a14-functions.json" {
		t.Fatal("A14 profile output must be inside the owned work directory")
	}
	// Probe the two runner-owned leaves directly: walking user-profile ancestors
	// requires unrelated Windows ACLs. Neither writable leaf may be a link.
	for _, leaf := range []string{work, parent} {
		info, e := os.Lstat(leaf)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatal("A14 profile requires plain owned directories")
		}
	}
	output = filepath.Join(parent, filepath.Base(output))
	a14InstallMountPhaseProfile(t, pool)
	flushIdle := func(ctx context.Context) error {
		connections := pool.AcquireAllIdle(ctx)
		defer func() {
			for _, c := range connections {
				c.Release()
			}
		}()
		for _, c := range connections {
			if _, err := c.Exec(ctx, "SELECT pg_stat_force_next_flush(), pg_stat_clear_snapshot()"); err != nil {
				return err
			}
		}
		return nil
	}
	if err := flushIdle(context.Background()); err != nil {
		t.Fatalf("A14 pre-reset flush: %v", err)
	}
	if _, err := pool.Exec(context.Background(), "SELECT pg_stat_reset()"); err != nil {
		t.Fatalf("A14 profile reset: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		var stats []a14FunctionStat
		for {
			if err := flushIdle(ctx); err != nil {
				t.Errorf("A14 backend flush: %v", err)
				return
			}
			if _, err := pool.Exec(ctx, "SELECT pg_stat_force_next_flush(), pg_stat_clear_snapshot()"); err != nil {
				t.Errorf("A14 profile flush: %v", err)
				return
			}
			rows, err := pool.Query(ctx, `SELECT schemaname, funcname, calls, total_time, self_time FROM pg_stat_user_functions WHERE calls > 0 ORDER BY total_time DESC, schemaname, funcname`)
			if err != nil {
				t.Errorf("A14 profile query: %v", err)
				return
			}
			stats = nil
			for rows.Next() {
				var s a14FunctionStat
				if err := rows.Scan(&s.Schema, &s.Function, &s.Calls, &s.TotalMS, &s.SelfMS); err != nil {
					rows.Close()
					t.Errorf("A14 profile scan: %v", err)
					return
				}
				stats = append(stats, s)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				t.Errorf("A14 profile rows: %v", err)
				return
			}
			if len(stats) > 0 {
				break
			}
			select {
			case <-ctx.Done():
				t.Error("A14 profile contains no function statistics after bounded retry")
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
		data, err := json.MarshalIndent(struct {
			Functions []a14FunctionStat `json:"functions"`
			Queries   any               `json:"childQueries"`
		}{stats, a14QueryTraceSnapshot()}, "", "  ")
		if err != nil {
			t.Errorf("A14 profile encode: %v", err)
			return
		}
		f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Errorf("A14 profile create: %v", err)
			return
		}
		_, writeErr := f.Write(append(data, '\n'))
		closeErr := f.Close()
		if writeErr != nil || closeErr != nil {
			t.Errorf("A14 profile write: %v", fmt.Errorf("write: %v; close: %v", writeErr, closeErr))
		}
	})
}
