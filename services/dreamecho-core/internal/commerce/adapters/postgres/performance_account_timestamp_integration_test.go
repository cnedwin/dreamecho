//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
)

func TestPerformanceAccountStorageTimestampNanosecondsRemainDistinct(t *testing.T) {
	admin := performanceStorageAdmin(t)
	for _, tc := range []struct{ value, expected string }{
		{"1970-01-01T00:00:00Z", "0"},
		{"1970-01-01T00:00:00.0000004Z", "400"},
		{"1970-01-01T00:00:00.0000006Z", "600"},
		{"1970-01-01T00:00:00.999999999Z", "999999999"},
		{"1970-01-01T00:00:01Z", "1000000000"},
		{"1969-12-31T23:59:59.999999999Z", "-1"},
		{"2024-02-29T12:34:56.123456789Z", "1709210096123456789"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			var exact string
			if e := admin.QueryRow(context.Background(), `SELECT dreamecho_commerce.performance_account_timestamp_ns($1)::text`, tc.value).Scan(&exact); e != nil || exact != tc.expected {
				t.Fatalf("exact nanosecond conversion %q: %q, %v", tc.value, exact, e)
			}
		})
	}
	var before, after, last bool
	e := admin.QueryRow(context.Background(), `SELECT
	 dreamecho_commerce.performance_account_timestamp_ns('1970-01-01T00:00:00.0000004Z')>0,
	 dreamecho_commerce.performance_account_timestamp_ns('1970-01-01T00:00:00.0000006Z')<1000,
	 dreamecho_commerce.performance_account_timestamp_ns('1970-01-01T00:00:00.999999999Z')<1000000000`).Scan(&before, &after, &last)
	if e != nil || !before || !after || !last {
		t.Fatalf("fractional grant boundary rounded across fixed instants: %v/%v/%v %v", before, after, last, e)
	}
	for _, invalid := range []string{"2026-02-30T00:00:00Z", "2026-10-31T00:00:60Z", "2026-10-31T00:00:00.1234567890Z", "2026-10-31T00:00:00+00:00"} {
		if _, e := admin.Exec(context.Background(), `SELECT dreamecho_commerce.performance_account_timestamp_ns($1)`, invalid); e == nil {
			t.Fatalf("invalid bounded UTC timestamp accepted: %q", invalid)
		}
	}
}

func TestPerformanceAccountStorageScheduledGrantPreservesNineDigitTimestamp(t *testing.T) {
	f := newPerformanceAccountFixture(t, false)
	f.seedPolicy()
	var result domain.AccountEntitlementWrite
	var from, until string
	f.commit(f.issuer, func(ctx context.Context) error {
		now, e := f.store.ReadClock(ctx)
		if e != nil {
			return e
		}
		from = now.Add(time.Hour).Format("2006-01-02T15:04:05") + ".123456789Z"
		until = now.Add(2*time.Hour).Format("2006-01-02T15:04:05") + ".987654321Z"
		scope, _ := performanceScope(f.issuer, f.issuer.PrincipalID)
		req := domain.GrantAccountEntitlementRequest{TargetPrincipalID: f.player.PrincipalID, SubscriptionOfferKey: f.approved.Benefits.Subscription.Key, ValidFrom: from, ValidUntil: until, Origin: "operations_grant", IssuerScopeHash: scope}
		command, e := f.service.DecodeGrant(performanceTestCanonical(t, req), "performance_exact_fraction_01", f.approved.PolicyETag)
		if e != nil {
			return e
		}
		result, e = f.service.Grant(ctx, f.issuer, command, f.approved)
		return e
	})
	if result.Event.ValidFrom != from || result.Event.ValidUntil != until {
		t.Fatal("grant response rewrote the original exact instants")
	}
	f.commit(f.player, func(ctx context.Context) error {
		inputs, e := f.service.ReadOwnInputs(ctx, f.player)
		if e != nil {
			return e
		}
		if len(inputs.Periods) != 1 || inputs.Periods[0].ValidFrom != from || inputs.Periods[0].ValidUntil != until || inputs.NextTransitionAt == nil || !inputs.NextTransitionAt.Equal(mustPerformanceTimestamp(t, from)) || len(inputs.GrantedModeKeys) != 0 {
			t.Fatalf("stored scheduled period lost precision or became active: %#v", inputs)
		}
		return nil
	})
}

func mustPerformanceTimestamp(t *testing.T, value string) time.Time {
	t.Helper()
	at, e := domain.ParsePerformanceTimestamp(value)
	if e != nil {
		t.Fatal(e)
	}
	return at
}
