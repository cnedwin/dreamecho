//go:build integration

package postgres_test

import (
	"context"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"testing"
)

func TestAcceptedJobMembershipUsesOriginalEpochAndAuthorizationWithoutJWT(t *testing.T) {
	pool, manager, session := identityFixture(t, "c")
	service := identity.NewService(nil, identityDB.NewMembershipReader())
	original := identity.AcceptedJobAuthorization{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region, SessionEpoch: session.SessionEpoch, AuthorizationVersion: session.AuthorizationVersion}
	scope := platform.Scope{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region}
	check := func(expected identity.AcceptedJobAuthorization) error {
		_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
			return service.AuthorizeAcceptedJob(ctx, expected)
		})
		return err
	}
	if err := check(original); err != nil {
		t.Fatalf("current accepted job denied without a player JWT: %v", err)
	}
	if _, err := pool.Exec(context.Background(), "UPDATE dreamecho_identity.session_controls SET authorization_version=2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", session.TenantID, session.PrincipalID, session.Region); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(check(original), domain.ErrUnauthorized) {
		t.Fatal("old authorization version survived revocation")
	}
	if _, err := pool.Exec(context.Background(), "UPDATE dreamecho_identity.memberships SET authorization_version=2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", session.TenantID, session.PrincipalID, session.Region); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(check(original), domain.ErrUnauthorized) {
		t.Fatal("regrant resurrected an old accepted job")
	}
	current := original
	current.AuthorizationVersion = 2
	if err := check(current); err != nil {
		t.Fatal("matching current version was rejected", err)
	}
	if _, err := pool.Exec(context.Background(), "UPDATE dreamecho_identity.session_controls SET session_epoch=2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", session.TenantID, session.PrincipalID, session.Region); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(check(current), domain.ErrUnauthorized) {
		t.Fatal("old accepted session survived logout")
	}
}

func TestAcceptedJobMembershipDoesNotTurnStorageCancellationIntoRevocation(t *testing.T) {
	_, manager, session := identityFixture(t, "d")
	service := identity.NewService(nil, identityDB.NewMembershipReader())
	original := identity.AcceptedJobAuthorization{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region, SessionEpoch: session.SessionEpoch, AuthorizationVersion: session.AuthorizationVersion}
	_, err := manager.Within(context.Background(), platform.Scope{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region}, func(ctx context.Context) error {
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		failure := service.AuthorizeAcceptedJob(canceled, original)
		if failure == nil || errors.Is(failure, domain.ErrUnauthorized) {
			t.Fatalf("storage failure became a known authorization denial: %v", failure)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
