//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func quoteAuthorFixture(t *testing.T) (*performanceAccountFixture, domain.PerformanceChargeActor) {
	t.Helper()
	f := newPerformanceAccountFixture(t, false)
	a := domain.PerformanceChargeActor{TenantID: f.player.TenantID, PrincipalID: performanceTestID(t, "principal"), Region: f.player.Region, RequiredRole: "AUTHOR", SessionEpoch: 1, AuthorizationVersion: 1, Intent: "account_view"}
	ctx := context.Background()
	until := time.Now().UTC().Add(time.Hour)
	if _, e := f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, a.TenantID, a.PrincipalID, a.Region); e != nil {
		t.Fatal(e)
	}
	if _, e := f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,1,1,true)`, a.TenantID, a.PrincipalID, a.Region); e != nil {
		t.Fatal(e)
	}
	if _, e := f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'AUTHOR',1,$5)`, a.TenantID, a.PrincipalID, a.Region, performanceTestID(t, "membership"), until); e != nil {
		t.Fatal(e)
	}
	if _, e := f.admin.Exec(ctx, `INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,proof_hash,proof_expires_at,history_scope_hash,dispatch_budget_scope_hash,old_writer_fenced,ready)SELECT $1,$2,$3,1,'quote-storage-fixture',(SELECT oid::text FROM pg_database WHERE datname=current_database()),pg_postmaster_start_time()::text,'SAME_AUTHORITY_CONTINUOUS',$4,$5,$4,$4,true,true`, a.TenantID, a.PrincipalID, a.Region, "sha256:"+strings.Repeat("a", 64), until); e != nil {
		t.Fatal(e)
	}
	return f, a
}
func quoteWithin(f *performanceAccountFixture, a domain.PerformanceChargeActor, fn func(context.Context) error) (platform.CommitKnowledge, error) {
	return f.manager.Within(context.Background(), platform.Scope{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region, InstanceID: a.InstanceID, BranchID: a.BranchID}, fn)
}
func quoteCommit(t *testing.T, f *performanceAccountFixture, a domain.PerformanceChargeActor, fn func(context.Context) error) {
	t.Helper()
	k, e := quoteWithin(f, a, fn)
	if e != nil || k != platform.Committed {
		t.Fatalf("actual quote read transaction %s: %v", k, e)
	}
}
func quoteWindows(now time.Time, key string) []domain.PerformanceQuotaWindowKey {
	u := now.UTC()
	day := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
	return []domain.PerformanceQuotaWindowKey{{LogicalKey: key, Kind: "day", StartsAt: day, EndsAt: day.AddDate(0, 0, 1)}, {LogicalKey: key, Kind: "month", StartsAt: month, EndsAt: month.AddDate(0, 1, 0)}}
}
func TestPerformanceQuoteStorageActualAuthorAndWorldPlayerKeepTrustedContext(t *testing.T) {
	f, author := quoteAuthorFixture(t)
	s := NewPerformanceQuoteStore()
	quoteCommit(t, f, author, func(ctx context.Context) error {
		rows, e := s.ReadFundingInputs(ctx, author)
		if e != nil {
			return e
		}
		if rows.Control.Exists || rows.TargetPrincipalID != author.PrincipalID || len(rows.Periods) != 0 {
			t.Fatal("AUTHOR read seeded or substituted account")
		}
		tx, _ := platform.Session(ctx)
		var object bool
		e = tx.QueryRow(ctx, `SELECT nullif(current_setting('dreamecho.instance_id',true),'') IS NULL AND nullif(current_setting('dreamecho.branch_id',true),'') IS NULL`).Scan(&object)
		if !object {
			t.Fatal("AUTHOR context manufactured world")
		}
		return e
	})
	player := domain.PerformanceChargeActor{TenantID: f.player.TenantID, PrincipalID: f.player.PrincipalID, Region: f.player.Region, RequiredRole: "PLAYER", SessionEpoch: 1, AuthorizationVersion: 1, Intent: "quote_create", PurposeKind: "world_turn", InstanceID: performanceTestID(t, "instance"), BranchID: performanceTestID(t, "branch")}
	quoteCommit(t, f, player, func(ctx context.Context) error {
		tx, err := platform.Session(ctx)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id)VALUES($1,$2,$3,$4)`, player.TenantID, player.PrincipalID, player.Region, player.InstanceID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id)VALUES($1,$2,$3,$4,$5)`, player.TenantID, player.PrincipalID, player.Region, player.InstanceID, player.BranchID)
		return err
	})
	quoteCommit(t, f, player, func(ctx context.Context) error {
		if _, e := s.ReadFundingInputs(ctx, player); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		var same bool
		e := tx.QueryRow(ctx, `SELECT current_setting('dreamecho.instance_id')=$1 AND current_setting('dreamecho.branch_id')=$2`, player.InstanceID, player.BranchID).Scan(&same)
		if !same {
			t.Fatal("PLAYER actual world context was cleared")
		}
		return e
	})
	var controls, turns int
	if e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_interaction.turns WHERE tenant_id=$1)`, author.TenantID).Scan(&controls, &turns); e != nil || controls != 0 || turns != 0 {
		t.Fatalf("read created rights or fake turns %d/%d %v", controls, turns, e)
	}
}
func TestPerformanceQuoteStorageQuotaReaderInstalledAbsentZeroAndMissingBackendFails(t *testing.T) {
	performanceIsolateSchemaMutation(t)
	f, a := quoteAuthorFixture(t)
	s := NewPerformanceQuoteStore()
	var now time.Time
	quoteCommit(t, f, a, func(ctx context.Context) error { var e error; now, e = s.ReadPerformanceQuoteClock(ctx); return e })
	keys := quoteWindows(now, "shared_limit")
	if _, e := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end,hard_used,hard_reserved,free_used,free_reserved)VALUES($1,$2,$3,$4,'day',$5::date,$6::date,7,2,3,1)`, a.TenantID, a.PrincipalID, a.Region, keys[0].LogicalKey, keys[0].StartsAt.Format("2006-01-02"), keys[0].EndsAt.Format("2006-01-02")); e != nil {
		t.Fatal(e)
	}
	quoteCommit(t, f, a, func(ctx context.Context) error {
		usage, e := s.ReadPerformanceQuotaUsage(ctx, a, keys)
		if e != nil {
			return e
		}
		if len(usage) != 2 || usage[0].HardUsed != 7 || usage[0].HardReserved != 2 || usage[0].FreeUsed != 3 || usage[0].FreeReserved != 1 || usage[1].HardUsed != 0 || usage[1].FreeUsed != 0 {
			t.Fatalf("actual counters/absent virtual0 mismatch %+v", usage)
		}
		_, e = s.ReadPerformanceQuotaUsage(ctx, a, []domain.PerformanceQuotaWindowKey{})
		return e
	})
	if _, e := f.admin.Exec(context.Background(), `ALTER TABLE dreamecho_commerce.performance_quota_buckets RENAME TO performance_quota_buckets_probe_missing`); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, e := f.admin.Exec(context.Background(), `ALTER TABLE dreamecho_commerce.performance_quota_buckets_probe_missing RENAME TO performance_quota_buckets`); e != nil {
			t.Error(e)
		}
	}()
	for _, wanted := range [][]domain.PerformanceQuotaWindowKey{keys, {}} {
		k, e := quoteWithin(f, a, func(ctx context.Context) error { _, e := s.ReadPerformanceQuotaUsage(ctx, a, wanted); return e })
		var pe *pgconn.PgError
		if k != platform.KnownNotCommitted || !errors.Is(e, domain.ErrPerformanceQuoteUnavailable) || !errors.As(e, &pe) || pe.Code != "42P01" {
			t.Fatalf("missing actual namespace became zero or lost semantic error: %s %v", k, e)
		}
	}
}
func TestPerformanceQuoteStorageUnauthorizedReaderCannotReceiveHiddenZero(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	s := NewPerformanceQuoteStore()
	keys := quoteWindows(time.Now().UTC(), "shared_limit")
	for _, which := range []string{"wrong-role", "foreign-owner", "old-auth-version", "inactive"} {
		t.Run(which, func(t *testing.T) {
			bad := a
			switch which {
			case "wrong-role":
				bad.RequiredRole = "PLAYER"
			case "foreign-owner":
				bad.PrincipalID = f.player.PrincipalID
			case "old-auth-version":
				bad.AuthorizationVersion = 2
			case "inactive":
				if _, e := f.admin.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, a.TenantID, a.PrincipalID, a.Region); e != nil {
					t.Fatal(e)
				}
			}
			k, e := quoteWithin(f, a, func(ctx context.Context) error { _, e := s.ReadPerformanceQuotaUsage(ctx, bad, keys); return e })
			if e == nil || k != platform.KnownNotCommitted {
				t.Fatalf("denied actor read hidden rows as zero: %s %v", k, e)
			}
		})
	}
}

func TestPerformanceQuoteStorageRawCommandRoleCannotBeBorrowed(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	var insertError error
	rollback := errors.New("raw command probe rollback")
	entered := false
	knowledge, transactionError := quoteWithin(f, a, func(ctx context.Context) error {
		entered = true
		tx, _ := platform.Session(ctx)
		_, insertError = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_retail_quote_commands(tenant_id,principal_id,region,operation_id,operation_type,target_id,idempotency_key,request_fingerprint,quote_id,request_json,response_json,response_hash)VALUES($1,$2,$3,$4,'performance_quote.create','performance-quotes','quote_wrong_role_key_01',dreamecho_commerce.performance_quote_fingerprint('performance_quote.create','{}'),$5,'{}','{}',dreamecho_commerce.performance_account_raw_hash('{}'))`, a.TenantID, a.PrincipalID, a.Region, performanceTestID(t, "operation"), performanceTestID(t, "perfquote"))
		if insertError != nil {
			return insertError
		}
		return rollback
	})
	if !entered {
		t.Fatalf("raw command probe did not enter transaction callback: %s %v", knowledge, transactionError)
	}
	var pe *pgconn.PgError
	if !errors.As(insertError, &pe) || pe.Code != "42501" {
		t.Fatalf("AUTHOR command was not immediately rejected with 42501: insert %v; transaction %s %v", insertError, knowledge, transactionError)
	}
}

func TestPerformanceQuoteStorageQuotaReaderBoundedSafeAndNoCounterWriter(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	installedWriter := performanceQuotaWriterInstalled(t, f.admin)
	s := NewPerformanceQuoteStore()
	keys := []domain.PerformanceQuotaWindowKey{}
	for i := 0; i < 256; i++ {
		keys = append(keys, quoteWindows(time.Now().UTC(), fmt.Sprintf("bounded_%03d", i))...)
	}
	quoteCommit(t, f, a, func(ctx context.Context) error {
		rows, e := s.ReadPerformanceQuotaUsage(ctx, a, keys)
		if e == nil && len(rows) != 512 {
			t.Fatal("inclusive 256-key/512-window reader truncated")
		}
		return e
	})
	for _, kind := range []string{"overflow", "duplicate", "missing-pair", "historic-window"} {
		t.Run(kind, func(t *testing.T) {
			wanted := append([]domain.PerformanceQuotaWindowKey{}, keys...)
			switch kind {
			case "overflow":
				wanted = append(wanted, quoteWindows(time.Now().UTC(), "over_256")...)
			case "duplicate":
				wanted[1] = wanted[0]
			case "missing-pair":
				wanted = wanted[:1]
			case "historic-window":
				wanted = quoteWindows(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), "historic")
			}
			k, e := quoteWithin(f, a, func(ctx context.Context) error { _, e := s.ReadPerformanceQuotaUsage(ctx, a, wanted); return e })
			if e == nil || k != platform.KnownNotCommitted {
				t.Fatalf("invalid/unsupported complete window set accepted: %s %v", k, e)
			}
		})
	}
	// An actual row is needed in D1: UPDATE of an empty namespace would exercise
	// no row trigger and cannot prove direct counter mutation is forbidden.
	if installedWriter {
		if _, e := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end)VALUES($1,$2,$3,'raw_core_guard_fixture','day',current_date,current_date+1)`, a.TenantID, a.PrincipalID, a.Region); e != nil {
			t.Fatal(e)
		}
	}
	for index, mutation := range []string{
		`INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end)VALUES($1,$2,$3,'forbidden','day',current_date,current_date+1)`,
		`UPDATE dreamecho_commerce.performance_quota_buckets SET hard_used=hard_used+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`,
		`DELETE FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`,
	} {
		k, e := quoteWithin(f, a, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, mutation, a.TenantID, a.PrincipalID, a.Region)
			return e
		})
		var pe *pgconn.PgError
		expectedCode := "42501"
		if installedWriter && index < 2 {
			expectedCode = "23514"
		}
		if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != expectedCode {
			t.Fatalf("direct counter mutation bypassed installed phase guard: %s expected%s %v", k, expectedCode, e)
		}
	}
}

func TestPerformanceQuoteStorageQuotaReadFailureNeverReturnsVirtualZero(t *testing.T) {
	for _, kind := range []string{"permission", "sum-overflow", "free-used-exceeds-hard", "free-reserved-exceeds-hard"} {
		t.Run(kind, func(t *testing.T) {
			if kind == "permission" {
				performanceIsolateSchemaMutation(t)
			}
			f, a := quoteAuthorFixture(t)
			s := NewPerformanceQuoteStore()
			keys := quoteWindows(time.Now().UTC(), "unsafe_counter")
			if kind == "permission" {
				if _, e := f.admin.Exec(context.Background(), `REVOKE SELECT ON dreamecho_commerce.performance_quota_buckets FROM dreamecho_core`); e != nil {
					t.Fatal(e)
				}
				defer func() {
					if _, e := f.admin.Exec(context.Background(), `GRANT SELECT ON dreamecho_commerce.performance_quota_buckets TO dreamecho_core`); e != nil {
						t.Error(e)
					}
				}()
			} else {
				hu, hr, fu, fr := uint64(1), uint64(1), uint64(0), uint64(0)
				switch kind {
				case "sum-overflow":
					hu = domain.MaxPerformanceAccountCounter
				case "free-used-exceeds-hard":
					fu = 2
				case "free-reserved-exceeds-hard":
					fr = 2
				}
				if _, e := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end,hard_used,hard_reserved,free_used,free_reserved)VALUES($1,$2,$3,$4,'day',$5::date,$6::date,$7,$8,$9,$10)`, a.TenantID, a.PrincipalID, a.Region, keys[0].LogicalKey, keys[0].StartsAt.Format("2006-01-02"), keys[0].EndsAt.Format("2006-01-02"), hu, hr, fu, fr); e != nil {
					t.Fatal(e)
				}
			}
			k, e := quoteWithin(f, a, func(ctx context.Context) error { _, e := s.ReadPerformanceQuotaUsage(ctx, a, keys); return e })
			if k != platform.KnownNotCommitted || !errors.Is(e, domain.ErrPerformanceQuoteUnavailable) {
				t.Fatalf("unavailable or corrupt quota read became successful zero: %s %v", k, e)
			}
			if kind == "permission" {
				var pe *pgconn.PgError
				if !errors.As(e, &pe) || pe.Code != "42501" {
					t.Fatalf("semantic unavailable lost actual permission evidence: %v", e)
				}
			}
		})
	}
}
