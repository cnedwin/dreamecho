//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	identity "dreamecho.local/core/internal/identity/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func awaitPlaytestAdvisoryWait(f *playtestIdentityFixture, pid int32) {
	f.t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		var blocked bool
		if e := f.admin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted)`, pid).Scan(&blocked); e != nil {
			f.t.Fatal(e)
		}
		if blocked {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.t.Fatal("request did not block at real pair advisory barrier")
}

func TestPlaytestVerifyRejectsExpiryAfterRealWitnessForShareWait(t *testing.T) {
	f := newPlaytestIdentityFixture(t, true)
	var revision uint64
	f.tx("viewer", func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '700 milliseconds' WHERE membership_id=$1`, f.members["viewer"]); e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT control_revision FROM dreamecho_identity.playtest_participant_witnesses WHERE principal_id=$1`, f.sessions["viewer"].PrincipalID).Scan(&revision)
	})
	locked, release := make(chan struct{}), make(chan struct{})
	holder := make(chan error, 1)
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	go func() {
		_, e := f.manager.Within(context.Background(), f.scope("viewer"), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var id string
			if e := tx.QueryRow(ctx, `SELECT principal_id FROM dreamecho_identity.playtest_participant_witnesses WHERE principal_id=$1 FOR UPDATE`, f.sessions["viewer"].PrincipalID).Scan(&id); e != nil {
				return e
			}
			close(locked)
			<-release
			return nil
		})
		holder <- e
	}()
	select {
	case <-locked:
	case e := <-holder:
		t.Fatal("witness holder", e)
	}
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
			_, e := f.service.VerifyPlaytestParticipant(ctx, f.subjects["viewer"], f.configurationHash)
			return e
		})
		done <- e
	}()
	backend := <-pid
	waiting := false
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if e := f.admin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND locktype='transactionid' AND NOT granted)`, backend).Scan(&waiting); e != nil {
			t.Fatal(e)
		}
		if waiting {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("verify never reached real witness FOR SHARE lock wait")
	}
	time.Sleep(730 * time.Millisecond)
	unblock()
	if e := <-holder; e != nil {
		t.Fatal(e)
	}
	if e := <-done; !errors.Is(e, identity.ErrUnauthorized) {
		t.Fatal("member expiry was checked before a real FOR SHARE wait", e)
	}
	f.tx("viewer", func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var after uint64
		if e := tx.QueryRow(ctx, `SELECT control_revision FROM dreamecho_identity.playtest_participant_witnesses WHERE principal_id=$1`, f.sessions["viewer"].PrincipalID).Scan(&after); e != nil {
			return e
		}
		if after != revision {
			t.Fatal("clock expiry invented a persistent witness event")
		}
		return nil
	})
}

func TestPlaytestConcurrentSessionAndMembershipWritesLockBeforeTuples(t *testing.T) {
	f := newPlaytestIdentityFixture(t, true)
	held, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	second := make(chan error, 1)
	pid := make(chan int32, 1)
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	go func() {
		_, e := f.manager.Within(context.Background(), f.scope("author"), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			if _, e := tx.Exec(ctx, `UPDATE dreamecho_identity.session_controls SET authorization_version=2 WHERE principal_id=$1`, f.sessions["author"].PrincipalID); e != nil {
				return e
			}
			close(held)
			<-release
			return nil
		})
		first <- e
	}()
	select {
	case <-held:
	case e := <-first:
		t.Fatal(e)
	}
	go func() {
		_, e := f.manager.Within(context.Background(), f.scope("author"), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var id int32
			if e := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&id); e != nil {
				return e
			}
			pid <- id
			_, e := tx.Exec(ctx, `UPDATE dreamecho_identity.memberships SET authorization_version=2 WHERE membership_id=$1`, f.members["author"])
			return e
		})
		second <- e
	}()
	awaitPlaytestAdvisoryWait(f, <-pid)
	// A third real connection can still lock the exact membership tuple NOWAIT:
	// the competing UPDATE is blocked by BEFORE STATEMENT, before taking it.
	f.tx("author", func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var id string
		return tx.QueryRow(ctx, `SELECT membership_id FROM dreamecho_identity.memberships WHERE membership_id=$1 FOR UPDATE NOWAIT`, f.members["author"]).Scan(&id)
	})
	unblock()
	if e := <-first; e != nil {
		t.Fatal(e)
	}
	if e := <-second; e != nil {
		t.Fatal(e)
	}
	f.tx("viewer", func(ctx context.Context) error {
		pair, e := f.service.ReadPlaytestPair(ctx, identityPlaytestScope(f, "viewer"))
		if e == nil && (pair.Author.ControlRevision != 3 || pair.Author.AuthorizationVersion == nil || *pair.Author.AuthorizationVersion != 2 || pair.Author.MembershipAuthorizationVersion == nil || *pair.Author.MembershipAuthorizationVersion != 2) {
			t.Fatal("serialized parent writes left an inconsistent witness")
		}
		return e
	})
}

func TestPlaytestPairReadRejectsForeignScopeAndPreservesStorageFailure(t *testing.T) {
	f := newPlaytestIdentityFixture(t, true)
	f.tx("viewer", func(ctx context.Context) error {
		wrong := identityPlaytestScope(f, "author")
		pair, e := f.service.ReadPlaytestPair(ctx, wrong)
		if !errors.Is(e, identity.ErrUnauthorized) || !pair.DatabaseNow.IsZero() || pair.Author.Scope.PrincipalID != "" {
			t.Fatal("metadata escaped the actual transaction scope", e)
		}
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		_, e = f.service.ReadPlaytestPair(cancelled, identityPlaytestScope(f, "viewer"))
		if e == nil || errors.Is(e, identity.ErrUnauthorized) || errors.Is(e, identity.ErrPlaytestUnavailable) {
			t.Fatal("storage failure became a known metadata/permission result", e)
		}
		return nil
	})
}
