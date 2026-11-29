//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func TestPlaytestExistingIdentityReadersLockPairBeforeParentRows(t *testing.T) {
	for _, worker := range []bool{false, true} {
		label := "authenticated_subject"
		if worker {
			label = "accepted_job"
		}
		t.Run(label, func(t *testing.T) {
			f := newPlaytestIdentityFixture(t, true)
			locked, release := make(chan struct{}), make(chan struct{})
			holder := make(chan error, 1)
			go func() {
				_, e := f.manager.Within(context.Background(), f.scope("author"), func(ctx context.Context) error {
					tx, _ := platform.Session(ctx)
					s := f.sessions["author"]
					if _, e := tx.Exec(ctx, `SELECT dreamecho_identity.lock_playtest_witness_scope($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region); e != nil {
						return e
					}
					close(locked)
					<-release
					return nil
				})
				holder <- e
			}()
			<-locked
			defer func() {
				close(release)
				if e := <-holder; e != nil {
					t.Error(e)
				}
			}()
			pid := make(chan int32, 1)
			done := make(chan error, 1)
			go func() {
				_, e := f.manager.Within(context.Background(), f.scope("viewer"), func(ctx context.Context) error {
					tx, _ := platform.Session(ctx)
					var id int32
					if e := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&id); e != nil {
						return e
					}
					pid <- id
					s := f.sessions["viewer"]
					reader := identityDB.NewMembershipReader()
					if worker {
						return reader.AuthorizeAcceptedJob(ctx, domain.AcceptedJobAuthorization{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, SessionEpoch: s.SessionEpoch, AuthorizationVersion: s.AuthorizationVersion})
					}
					return reader.Authorize(ctx, s, domain.Player, time.Now())
				})
				done <- e
			}()
			backend := <-pid
			select {
			case e := <-done:
				t.Fatalf("identity reader bypassed the live pair barrier before parent rows: %v", e)
			case <-time.After(100 * time.Millisecond):
			}
			var waiting, parentLocked bool
			e := f.admin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted),EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND relation='dreamecho_identity.session_controls'::regclass AND mode='RowShareLock')`, backend).Scan(&waiting, &parentLocked)
			if e != nil || !waiting || parentLocked {
				t.Fatal("identity lock order is not pair-before-parent", waiting, parentLocked, e)
			}
			// The deadline is a safeguard: the deferred holder release completes the
			// blocked request; no provider, turn or memory body is involved.
		})
	}
}

func TestPlaytestAnotherLegalCoreWriterRefreshesOwnWitness(t *testing.T) {
	f := newPlaytestIdentityFixture(t, true)
	s := f.sessions["author"]
	var before uint64
	f.tx("author", func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT control_revision FROM dreamecho_identity.playtest_participant_witnesses WHERE principal_id=$1`, s.PrincipalID).Scan(&before)
	})
	k, e := f.alternateManager.Within(context.Background(), f.scope("author"), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `DELETE FROM dreamecho_identity.memberships WHERE membership_id=$1`, f.members["author"])
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("original legal Core-member identity write failed", k, e)
	}
	f.tx("author", func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var revision uint64
		var present bool
		if e := tx.QueryRow(ctx, `SELECT control_revision,membership_present FROM dreamecho_identity.playtest_participant_witnesses WHERE principal_id=$1`, s.PrincipalID).Scan(&revision, &present); e != nil {
			return e
		}
		if revision != before+1 || present {
			t.Fatal("another legal Core writer committed while leaving the old witness active", before, revision, present)
		}
		return nil
	})
	_, e = f.alternateManager.Within(context.Background(), f.scope("author"), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var n int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_identity.playtest_participant_witnesses WHERE principal_id=$1`, f.sessions["viewer"].PrincipalID).Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			return errors.New("alternate login acquired foreign metadata read")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}
