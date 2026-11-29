//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func identityPlaytestScope(f *playtestIdentityFixture, who string) identity.PlaytestScope {
	s := f.sessions[who]
	return identity.PlaytestScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
}

func TestPlaytestParticipantInitializationAndResumeUseOriginalRealPair(t *testing.T) {
	f := newPlaytestIdentityFixture(t, false)
	for _, who := range []string{"author", "viewer"} {
		f.tx(who, func(ctx context.Context) error {
			w, e := f.service.InitializePlaytestParticipant(ctx, f.subjects[who], f.configurationHash)
			if e == nil && (w.ControlRevision != 1 || w.Scope.PrincipalID != f.sessions[who].PrincipalID || w.SessionEpoch == nil || *w.SessionEpoch != 0 || w.MembershipID == nil || *w.MembershipID != f.members[who] || w.ClusterIdentity == nil) {
				t.Fatal("bootstrap invented or misbound participant metadata")
			}
			return e
		})
		f.tx(who, func(ctx context.Context) error {
			w, e := f.service.VerifyPlaytestParticipant(ctx, f.subjects[who], f.configurationHash)
			if e == nil && w.ControlRevision != 1 {
				t.Fatal("resume changed real witness")
			}
			return e
		})
	}
	f.tx("viewer", func(ctx context.Context) error {
		pair, e := f.service.ReadPlaytestPair(ctx, identityPlaytestScope(f, "viewer"))
		if e == nil && (pair.Author.Scope.PrincipalID != f.sessions["author"].PrincipalID || pair.Viewer.Scope.PrincipalID != f.sessions["viewer"].PrincipalID || pair.DatabaseNow.IsZero() || pair.Assignment.ConfigurationHash != f.configurationHash) {
			t.Fatal("pair read fabricated or swapped metadata")
		}
		return e
	})
}

func TestPlaytestResumeNeverCreatesMissingWitnessOrRepairsChangedConfiguration(t *testing.T) {
	f := newPlaytestIdentityFixture(t, false)
	_, e := f.manager.Within(context.Background(), f.scope("author"), func(ctx context.Context) error {
		_, e := f.service.VerifyPlaytestParticipant(ctx, f.subjects["author"], f.configurationHash)
		return e
	})
	if !errors.Is(e, identity.ErrPlaytestUnavailable) {
		t.Fatal("missing resume became initialized", e)
	}
	var n int
	if e := f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_identity.playtest_participant_witnesses`).Scan(&n); e != nil || n != 0 {
		t.Fatal("resume wrote missing metadata", n, e)
	}
	f.tx("author", func(ctx context.Context) error {
		_, e := f.service.InitializePlaytestParticipant(ctx, f.subjects["author"], f.configurationHash)
		return e
	})
	_, e = f.manager.Within(context.Background(), f.scope("author"), func(ctx context.Context) error {
		_, e := f.service.VerifyPlaytestParticipant(ctx, f.subjects["author"], "sha256:"+strings.Repeat("e", 64))
		return e
	})
	if !errors.Is(e, identity.ErrPlaytestUnavailable) {
		t.Fatal("resume accepted changed configuration", e)
	}
	_, e = f.manager.Within(context.Background(), f.scope("author"), func(ctx context.Context) error {
		_, e := f.service.InitializePlaytestParticipant(ctx, f.subjects["author"], f.configurationHash)
		return e
	})
	if !errors.Is(e, identity.ErrPlaytestConflict) {
		t.Fatal("initializer repaired or reset an existing row", e)
	}
	f.tx("author", func(ctx context.Context) error {
		w, e := f.service.VerifyPlaytestParticipant(ctx, f.subjects["author"], f.configurationHash)
		if e == nil && (w.ControlRevision != 1 || w.ConfigurationHash != f.configurationHash) {
			t.Fatal("failed resume/init changed original witness")
		}
		return e
	})
}

func TestPlaytestInitializationRejectsForgedSubjectScopeConfigurationAndService(t *testing.T) {
	f := newPlaytestIdentityFixture(t, false)
	for _, which := range []string{"forged", "mutated", "scope", "configuration", "service"} {
		t.Run(which, func(t *testing.T) {
			v := f.subjects["author"]
			who := "author"
			service := f.service
			hash := f.configurationHash
			switch which {
			case "forged":
				v = identity.Subject{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, Roles: []string{"AUTHOR"}, AuthorizationVersion: 1, ExpiresAt: v.ExpiresAt}
			case "mutated":
				v.AuthorizationVersion++
			case "scope":
				who = "viewer"
			case "configuration":
				hash = "sha256:" + strings.Repeat("a", 64)
			case "service":
				service = identity.NewService(nil, identityDB.NewMembershipReader())
			}
			k, e := f.manager.Within(context.Background(), f.scope(who), func(ctx context.Context) error { _, e := service.InitializePlaytestParticipant(ctx, v, hash); return e })
			if k != platform.KnownNotCommitted || e == nil {
				t.Fatal("invalid initializer acquired a witness", k, e)
			}
		})
	}
	var n int
	if e := f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_identity.playtest_participant_witnesses`).Scan(&n); e != nil || n != 0 {
		t.Fatal("failed initializer left metadata", n, e)
	}
}

func TestPlaytestConfiguredViewerReadsWitnessButCannotReadIssuerRawParents(t *testing.T) {
	f := newPlaytestIdentityFixture(t, true)
	f.tx("viewer", func(ctx context.Context) error {
		if _, e := f.service.ReadPlaytestPair(ctx, identityPlaytestScope(f, "viewer")); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		for _, table := range []string{"dreamecho_identity.session_controls", "dreamecho_identity.memberships", "dreamecho_operations.authority_continuity"} {
			var n int
			if e := tx.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE principal_id=$1", f.sessions["author"].PrincipalID).Scan(&n); e != nil {
				return e
			}
			if n != 0 {
				t.Fatal("paired metadata widened original parent RLS", table)
			}
		}
		return nil
	})
}

func TestPlaytestSameVersionMembershipRegrantCannotReuseOldWitness(t *testing.T) {
	f := newPlaytestIdentityFixture(t, true)
	var before identity.PlaytestPairWitness
	f.tx("viewer", func(ctx context.Context) error {
		var e error
		before, e = f.service.ReadPlaytestPair(ctx, identityPlaytestScope(f, "viewer"))
		return e
	})
	f.tx("author", func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `DELETE FROM dreamecho_identity.memberships WHERE membership_id=$1`, f.members["author"]); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,'AUTHOR',1,clock_timestamp()+interval '30 minutes')`, f.sessions["author"].TenantID, f.sessions["author"].PrincipalID, f.sessions["author"].Region, f.members["author"])
		return e
	})
	f.tx("viewer", func(ctx context.Context) error {
		after, e := f.service.ReadPlaytestPair(ctx, identityPlaytestScope(f, "viewer"))
		if e == nil && (after.Author.ControlRevision != before.Author.ControlRevision+2 || *after.Author.SessionEpoch != *before.Author.SessionEpoch || *after.Author.AuthorizationVersion != *before.Author.AuthorizationVersion) {
			t.Fatal("same-version regrant revived old control revision")
		}
		return e
	})
}

func TestPlaytestClusterIdentityChangeAdvancesRealWitness(t *testing.T) {
	f := newPlaytestIdentityFixture(t, true)
	var before identity.PlaytestPairWitness
	f.tx("author", func(ctx context.Context) error {
		var e error
		before, e = f.service.ReadPlaytestPair(ctx, identityPlaytestScope(f, "author"))
		return e
	})
	f.tx("author", func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_operations.authority_continuity SET cluster_identity='different-owned-fixture-cluster' WHERE principal_id=$1`, f.sessions["author"].PrincipalID)
		return e
	})
	f.tx("viewer", func(ctx context.Context) error {
		after, e := f.service.ReadPlaytestPair(ctx, identityPlaytestScope(f, "viewer"))
		if e == nil && (after.Author.ClusterIdentity == nil || *after.Author.ClusterIdentity != "different-owned-fixture-cluster" || after.Author.ControlRevision != before.Author.ControlRevision+1) {
			t.Fatal("cluster identity change was not in the real snapshot")
		}
		return e
	})
}

func TestPlaytestPairPreservesNullAuthorityMetadataAfterDeletion(t *testing.T) {
	f := newPlaytestIdentityFixture(t, true)
	f.tx("author", func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `DELETE FROM dreamecho_operations.authority_continuity WHERE principal_id=$1`, f.sessions["author"].PrincipalID)
		return e
	})
	f.tx("viewer", func(ctx context.Context) error {
		pair, e := f.service.ReadPlaytestPair(ctx, identityPlaytestScope(f, "viewer"))
		if e == nil && (pair.Author.AuthorityPresent || pair.Author.AuthorityGeneration != nil || pair.Author.ClusterIdentity != nil || pair.Author.ProofExpiresAt != nil) {
			t.Fatal("missing actual authority was replaced by invented metadata")
		}
		return e
	})
	_, e := f.manager.Within(context.Background(), f.scope("author"), func(ctx context.Context) error {
		_, e := f.service.VerifyPlaytestParticipant(ctx, f.subjects["author"], f.configurationHash)
		return e
	})
	if !errors.Is(e, identity.ErrPlaytestUnavailable) {
		t.Fatal("resume repaired missing authority", e)
	}
}

func TestPlaytestPairedMembershipAndAuthorityCannotMoveToAnotherScope(t *testing.T) {
	for _, table := range []string{"membership", "authority"} {
		t.Run(table, func(t *testing.T) {
			f := newPlaytestIdentityFixture(t, true)
			if table == "authority" {
				f.tx("author", func(ctx context.Context) error {
					tx, _ := platform.Session(ctx)
					_, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.authority_continuity SELECT tenant_id,principal_id,region,2,cluster_identity,database_identity,writer_identity,continuity_class,proof_hash,proof_expires_at,history_scope_hash,dispatch_budget_scope_hash,old_writer_fenced,ready FROM dreamecho_operations.authority_continuity WHERE principal_id=$1 AND generation=1`, f.sessions["author"].PrincipalID)
					return e
				})
			}
			query := `UPDATE dreamecho_identity.memberships SET principal_id=$1 WHERE membership_id=$2`
			second := f.members["author"]
			if table == "authority" {
				query = `UPDATE dreamecho_operations.authority_continuity SET principal_id=$1 WHERE principal_id=$2 AND generation=2`
				second = f.sessions["author"].PrincipalID
			}
			_, e := f.admin.Exec(context.Background(), query, f.sessions["viewer"].PrincipalID, second)
			var failure *pgconn.PgError
			if !errors.As(e, &failure) || failure.Code != "23514" {
				t.Fatal("paired original scope moved without an invalidating event", e)
			}
			f.tx("viewer", func(ctx context.Context) error {
				pair, e := f.service.ReadPlaytestPair(ctx, identityPlaytestScope(f, "viewer"))
				if e == nil && (!pair.Author.MembershipPresent || !pair.Author.AuthorityPresent) {
					t.Fatal("rejected scope mutation changed the real source witness")
				}
				return e
			})
		})
	}
}

func TestPlaytestVerifyRejectsExpiryAfterRealPairLockWait(t *testing.T) {
	f := newPlaytestIdentityFixture(t, true)
	f.tx("viewer", func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '350 milliseconds' WHERE membership_id=$1`, f.members["viewer"])
		return e
	})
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
	done := make(chan error, 1)
	go func() {
		_, e := f.manager.Within(context.Background(), f.scope("viewer"), func(ctx context.Context) error {
			_, e := f.service.VerifyPlaytestParticipant(ctx, f.subjects["viewer"], f.configurationHash)
			return e
		})
		done <- e
	}()
	select {
	case e := <-done:
		close(release)
		<-holder
		t.Fatalf("verify did not wait for pair authority: %v", e)
	case <-time.After(450 * time.Millisecond):
	}
	close(release)
	if e := <-holder; e != nil {
		t.Fatal(e)
	}
	if e := <-done; !errors.Is(e, identity.ErrUnauthorized) {
		t.Fatal("expired membership survived the actual pair wait", e)
	}
}
