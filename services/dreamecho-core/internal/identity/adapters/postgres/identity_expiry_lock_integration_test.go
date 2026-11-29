//go:build integration

package postgres_test

import (
	"context"
	identity "dreamecho.local/core/internal/identity/adapters/postgres"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
	"testing"
	"time"
)

func TestIdentityExpiryLockRechecksMembershipAndPlayerTokenAfterUnchangedRowUnlock(t *testing.T) {
	for _, mode := range []string{"player_membership", "accepted_job_membership", "player_token"} {
		t.Run(mode, func(t *testing.T) {
			suffix := map[string]string{"player_membership": "e", "accepted_job_membership": "f", "player_token": "g"}[mode]
			pool, _, session := identityFixture(t, suffix)
			manager, err := platform.NewManager(pool, platform.Options{LockTimeout: 3 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			holder, err := pool.BeginTx(ctx, pgx.TxOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer holder.Rollback(context.Background())
			// This transaction never changes the tuple. Releasing the lock cannot
			// cause PostgreSQL's changed-tuple recheck to refresh an old time predicate.
			if _, err = holder.Exec(ctx, `SELECT 1 FROM dreamecho_identity.session_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 FOR UPDATE`, session.TenantID, session.PrincipalID, session.Region); err != nil {
				t.Fatal(err)
			}
			var deadline time.Time
			if mode == "player_token" {
				err = pool.QueryRow(ctx, `SELECT clock_timestamp()+interval '600 milliseconds'`).Scan(&deadline)
				session.IssuedAt, session.ExpiresAt = deadline.Add(-time.Minute), deadline
			} else {
				err = pool.QueryRow(ctx, `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '600 milliseconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 RETURNING valid_until`, session.TenantID, session.PrincipalID, session.Region).Scan(&deadline)
			}
			if err != nil {
				t.Fatal(err)
			}
			pid := make(chan uint32, 1)
			result := make(chan error, 1)
			go func() {
				_, failure := manager.Within(ctx, platform.Scope{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region}, func(txctx context.Context) error {
					tx, failure := platform.Session(txctx)
					if failure != nil {
						return failure
					}
					var backend uint32
					if failure = tx.QueryRow(txctx, `SELECT pg_backend_pid()`).Scan(&backend); failure != nil {
						return failure
					}
					pid <- backend
					reader := identity.NewMembershipReader()
					if mode == "accepted_job_membership" {
						return reader.AuthorizeAcceptedJob(txctx, domain.AcceptedJobAuthorization{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region, SessionEpoch: session.SessionEpoch, AuthorizationVersion: session.AuthorizationVersion})
					}
					return reader.Authorize(txctx, session, domain.Player, time.Now().UTC())
				})
				result <- failure
			}()
			var backend uint32
			select {
			case backend = <-pid:
			case failure := <-result:
				t.Fatalf("authorization failed before the lock probe: %v", failure)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			for {
				var waiting, stillValid bool
				if err = pool.QueryRow(ctx, `SELECT coalesce(wait_event_type='Lock',false),clock_timestamp()<$2 FROM pg_stat_activity WHERE pid=$1`, backend, deadline).Scan(&waiting, &stillValid); err != nil {
					t.Fatal(err)
				}
				if waiting {
					if !stillValid {
						t.Fatal("test did not observe the authorization lock wait before expiry")
					}
					t.Log("confirmed pg_stat_activity Lock wait before the 600ms authorization deadline")
					break
				}
				select {
				case failure := <-result:
					t.Fatalf("authorization did not wait on the held row lock: %v", failure)
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case <-time.After(5 * time.Millisecond):
				}
			}
			for {
				var expired bool
				if err = pool.QueryRow(ctx, `SELECT clock_timestamp()>=$1`, deadline).Scan(&expired); err != nil {
					t.Fatal(err)
				}
				if expired {
					t.Log("database clock crossed the authorization deadline while the unchanged control row remained locked")
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case <-time.After(5 * time.Millisecond):
				}
			}
			if err = holder.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			select {
			case failure := <-result:
				if !errors.Is(failure, domain.ErrUnauthorized) {
					t.Fatalf("expired %s survived a confirmed lock wait and unchanged-row rollback: %v", mode, failure)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		})
	}
}

func TestIdentityExpiryLockAllowsZeroEpochAndPreservesStorageFailures(t *testing.T) {
	_, manager, base := identityFixture(t, "h")
	session := base.Clone()
	session.TenantID, session.PrincipalID, session.Region = sessionID("tenant", "j"), sessionID("principal", "j"), "identity-zero"
	session.SessionEpoch = 0
	scope := platform.Scope{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region}
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, query := range []string{`INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region)VALUES($1,$2,$3)`, `INSERT INTO dreamecho_identity.session_controls(tenant_id,principal_id,region,session_epoch,authorization_version,active)VALUES($1,$2,$3,0,1,true)`} {
			if _, e := tx.Exec(ctx, query, session.TenantID, session.PrincipalID, session.Region); e != nil {
				return e
			}
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'PLAYER',1,clock_timestamp()+interval '30 minutes')`, session.TenantID, session.PrincipalID, session.Region, sessionID("membership", "j"))
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"player", "accepted_job"} {
		t.Run(mode, func(t *testing.T) {
			check := func(ctx context.Context) error {
				reader := identity.NewMembershipReader()
				if mode == "accepted_job" {
					return reader.AuthorizeAcceptedJob(ctx, domain.AcceptedJobAuthorization{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region, SessionEpoch: 0, AuthorizationVersion: 1})
				}
				return reader.Authorize(ctx, session, domain.Player, time.Now().UTC())
			}
			if _, failure := manager.Within(context.Background(), scope, check); failure != nil {
				t.Fatalf("legitimate zero session epoch was denied: %v", failure)
			}
			_, failure := manager.Within(context.Background(), scope, func(ctx context.Context) error {
				canceled, stop := context.WithCancel(ctx)
				stop()
				failure := check(canceled)
				if failure == nil || errors.Is(failure, domain.ErrUnauthorized) {
					t.Fatalf("storage cancellation became a definitive authorization denial: %v", failure)
				}
				return nil
			})
			if failure != nil {
				t.Fatal(failure)
			}
		})
	}
}
