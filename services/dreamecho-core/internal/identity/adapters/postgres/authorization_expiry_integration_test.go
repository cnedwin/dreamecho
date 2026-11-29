//go:build integration

package postgres_test

import (
	"context"
	identity "dreamecho.local/core/internal/identity/adapters/postgres"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
	"testing"
	"time"
)

func TestCurrentMembershipExpiryBoundsRetainedBodyAuthorization(t *testing.T) {
	pool, manager, subject := identityFixture(t, "q")
	until := time.Now().UTC().Add(2 * time.Minute).Truncate(time.Microsecond)
	if _, err := pool.Exec(context.Background(), `UPDATE dreamecho_identity.memberships SET valid_until=$4 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, subject.TenantID, subject.PrincipalID, subject.Region, until); err != nil {
		t.Fatal(err)
	}
	_, err := manager.Within(context.Background(), platform.Scope{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region}, func(ctx context.Context) error {
		actual, err := identity.NewMembershipReader().ReadAuthorizedUntil(ctx, subject, domain.Player, time.Now().UTC())
		if err != nil {
			return err
		}
		if !actual.Equal(until) || !actual.Before(subject.ExpiresAt) {
			t.Fatalf("body lease outlives current membership: %s vs %s", actual, until)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
