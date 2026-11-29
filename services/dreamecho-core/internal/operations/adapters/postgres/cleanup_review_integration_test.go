//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// This deliberately exercises the database cleanup boundary against a genuine
// adopted World/Ingress transaction held after its real admission and immediate
// constraint closure. It does not replace HTTP authentication or forge a lease.
// Passive expiry makes cleanup eligible without inventing a revocation marker.
func TestCleanupReviewOrphanLocatorMustRecheckEntryCommittedDuringGrantWait(t *testing.T) {
	c := newCleanupFixture(t, false, false)
	f := c.f
	var expires time.Time
	if err := f.author.pool.QueryRow(context.Background(), `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '2 seconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 RETURNING valid_until`, c.scope.TenantID, f.author.scope.PrincipalID, c.scope.Region).Scan(&expires); err != nil {
		t.Fatal(err)
	}
	// Issue after the real membership change, so the grant binds its actual new
	// witness revision rather than merely invalidating an older grant.
	g := f.grant(t, f.draft(t), "private_cleanup_review_short_membership")
	c.grant = privatePlaytestGrantID(g)
	if err := f.author.pool.QueryRow(context.Background(), `SELECT job_id FROM dreamecho_operations.playtest_cleanup_jobs WHERE grant_id=$1`, c.grant).Scan(&c.job); err != nil {
		t.Fatal(err)
	}
	lease := c.claim(t)
	var binding content.PlaytestViewerBinding
	if err := f.author.pool.QueryRow(context.Background(), `SELECT p.tenant_id,p.region,p.author_principal_id,p.viewer_principal_id,p.configuration_hash,p.core_login,p.author_membership_id,p.viewer_membership_id,a.control_revision,a.session_epoch,a.authorization_version,a.authority_generation,v.control_revision,v.session_epoch,v.authorization_version,v.authority_generation FROM dreamecho_identity.playtest_pair_assignments p JOIN dreamecho_identity.playtest_participant_witnesses a ON a.tenant_id=p.tenant_id AND a.region=p.region AND a.principal_id=p.author_principal_id JOIN dreamecho_identity.playtest_participant_witnesses v ON v.tenant_id=p.tenant_id AND v.region=p.region AND v.principal_id=p.viewer_principal_id WHERE p.tenant_id=$1 AND p.region=$2 AND p.viewer_principal_id=$3`, c.scope.TenantID, c.scope.Region, c.scope.PrincipalID).Scan(&binding.Pairing.TenantID, &binding.Pairing.Region, &binding.Pairing.IssuerPrincipalID, &binding.Pairing.ViewerPrincipalID, &binding.Pairing.PairingConfigurationHash, &binding.Pairing.CoreLogin, &binding.Pairing.IssuerMembershipID, &binding.Pairing.ViewerMembershipID, &binding.Issuer.ControlRevision, &binding.Issuer.SessionEpoch, &binding.Issuer.AuthorizationVersion, &binding.Issuer.AuthorityGeneration, &binding.Viewer.ControlRevision, &binding.Viewer.SessionEpoch, &binding.Viewer.AuthorizationVersion, &binding.Viewer.AuthorityGeneration); err != nil {
		t.Fatal(err)
	}
	scope := c.scope
	scope.InstanceID = f.author.id("instance", "cleanup-review-race")
	scope.BranchID = f.author.id("branch", "cleanup-review-race")
	source := f.author.id("source", "cleanup-review-race")
	request := f.launchBody(t)
	fp, err := world.PlaytestCreationFingerprint(c.grant, request)
	if err != nil {
		t.Fatal(err)
	}
	var req struct{ ClientCapabilities json.RawMessage }
	if err = json.Unmarshal(request, &req); err != nil {
		t.Fatal(err)
	}
	origin := privatePlaytestJSON(t, map[string]any{"kind": "private_playtest_content", "contentOwner": map[string]any{"tenantId": c.scope.TenantID, "principalId": f.author.scope.PrincipalID, "region": c.scope.Region}, "grantId": c.grant, "issuedGrantRevision": 1, "version": g["receipt"].(map[string]any)["grant"].(map[string]any)["version"]})
	ready, release := make(chan int, 1), make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	type writeResult struct {
		k   platform.CommitKnowledge
		err error
	}
	written := make(chan writeResult, 1)
	go func() {
		k, e := c.manager.Within(context.Background(), scope, func(ctx context.Context) error {
			owner := content.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}
			a, e := f.content.AdmitPrivatePlaytest(ctx, owner, c.grant, binding)
			if e != nil {
				return e
			}
			p, e := f.content.ReadPrivatePlaytestProjection(ctx, owner, a)
			if e != nil {
				return e
			}
			compat, e := presentation.NewAdmitter(f.validator, time.Now).Admit(req.ClientCapabilities, p.Projection.CompatibilityJSON)
			if e != nil {
				return e
			}
			r, e := f.author.config.World.CreatePlaytestWorld(ctx, world.OwnerScope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, world.PlaytestWorldCommand{OperationID: f.author.id("operation", "cleanup-review-race"), GrantID: c.grant, IdempotencyKey: "private_cleanup_review_race_launch", RequestFingerprint: fp, InstanceID: scope.InstanceID, RootBranchID: scope.BranchID, IngressSourceID: source, OriginJSON: origin, ProjectionJSON: p.Projection.JSON, RequestJSON: request, CompatibilityJSON: compat})
			if e != nil {
				return e
			}
			ms := memory.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}
			if e = f.author.config.Memory.InitializeGovernance(ctx, ms); e != nil {
				return e
			}
			if _, e = f.author.config.Memory.CreatePlaytestIngress(ctx, ms, memory.PlaytestIngressCommand{SourceID: source, OperationID: r.OperationID, OriginJSON: origin, ProjectionJSON: p.Projection.JSON, ExpiresAt: p.Grant.Metadata.ExpiresAt}); e != nil {
				return e
			}
			if e = f.content.CheckPrivatePlaytestAdmission(ctx, owner, a); e != nil {
				return e
			}
			tx, _ := platform.Session(ctx)
			if _, e = tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); e != nil {
				return e
			}
			var pid int
			if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
				return e
			}
			ready <- pid
			select {
			case <-release:
				return nil
			case <-time.After(4 * time.Second):
				return context.DeadlineExceeded
			}
		})
		written <- writeResult{k, e}
	}()
	var writerPID int
	select {
	case writerPID = <-ready:
	case r := <-written:
		t.Fatal("actual admitted writer failed before barrier", r)
	case <-time.After(3 * time.Second):
		t.Fatal("actual admitted writer never reached final constraint barrier")
	}
	var expired bool
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
		if err = f.author.pool.QueryRow(context.Background(), `SELECT clock_timestamp()>$1::timestamptz`, expires).Scan(&expired); err != nil {
			t.Fatal(err)
		}
		if expired {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !expired {
		t.Fatal("actual author membership never passively expired")
	}
	type cleanupResult struct {
		r   core.CleanupCompleteResult
		err error
	}
	done := make(chan cleanupResult, 1)
	go func() { r, e := c.service.Complete(context.Background(), lease); done <- cleanupResult{r, e} }()
	var blocked bool
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		if err = f.author.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_stat_activity a WHERE a.datname=current_database() AND a.usename=$1 AND $2=ANY(pg_blocking_pids(a.pid)) AND a.wait_event_type='Lock')`, f.author.login, writerPID).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !blocked {
		t.Fatal("cleanup did not actually derive orphan scope and then wait on admitted writer's grant lock")
	}
	close(release)
	if r := <-written; r.err != nil || r.k != platform.Committed {
		t.Fatal("actual admitted writer failed COMMIT", r)
	}
	first := <-done
	var pgerr *pgconn.PgError
	if !errors.As(first.err, &pgerr) || pgerr.Code != "40001" || pgerr.ConstraintName != "cleanup_scope_changed" || first.r.Knowledge != core.KnownNotCommitted || first.r.Receipt != nil {
		t.Fatalf("orphan locator did not return exact scope-change rollback: result=%+v error=%v pg=%+v", first.r, first.err, pgerr)
	}
	var receipts, bodies int
	var state string
	var released bool
	if err = f.author.pool.QueryRow(context.Background(), `SELECT j.state,(SELECT count(*) FROM dreamecho_operations.playtest_cleanup_receipts WHERE job_id=j.job_id),(SELECT count(*) FROM dreamecho_memory.source_bodies WHERE source_id=$2),dreamecho_content.playtest_cleanup_completed(j.tenant_id,j.author_principal_id,j.region,j.grant_id) FROM dreamecho_operations.playtest_cleanup_jobs j WHERE job_id=$1`, c.job, source).Scan(&state, &receipts, &bodies, &released); err != nil || state != "LEASED" || receipts != 0 || bodies != 1 || released {
		t.Fatal("scope-change rollback fabricated completion or erased outside its scope", state, receipts, bodies, released, err)
	}
	second, err := c.service.Complete(context.Background(), lease)
	if err != nil || second.Knowledge != core.Committed || second.Receipt == nil || second.Receipt.InstanceID != scope.InstanceID || second.Receipt.IngressSourceID != source || second.Receipt.SourceCount != 1 || second.Receipt.BodyRowsDeleted != 1 {
		t.Fatal("explicit known-rollback retry failed to derive the new actual entry scope", second, err)
	}
	if err = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.source_bodies WHERE source_id=$1),dreamecho_content.playtest_cleanup_completed(j.tenant_id,j.author_principal_id,j.region,j.grant_id) FROM dreamecho_operations.playtest_cleanup_jobs j WHERE job_id=$2`, source, c.job).Scan(&bodies, &released); err != nil || bodies != 0 || !released {
		t.Fatal("actual committed ingress survived completed cleanup or receipt failed to release quota", bodies, released, err)
	}
	t.Log("Actual orphan locator waited on an admitted uncommitted grant SHARE, saw the new entry after COMMIT, rolled back without receipt/quota release, then exact-lease retry cleaned the DB-derived actual root.")
}

func TestCleanupReviewCompletedOrphanCannotBeLaunchedLater(t *testing.T) {
	c := newCleanupFixture(t, false)
	r, err := c.service.Complete(context.Background(), c.claim(t))
	if err != nil || r.Knowledge != core.Committed || r.Receipt == nil || r.Receipt.SourceCount != 0 {
		t.Fatal("actual orphan cleanup", r, err)
	}
	f := c.f
	w := f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+c.grant+"/world-instances", string(f.launchBody(t)), "private_cleanup_review_after_complete")
	if w.Code != 409 {
		t.Fatal("completed terminal grant unexpectedly launched", w.Code, w.Body.String())
	}
	var bindings, ingress, creations int
	if err = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_world.instance_entry_bindings WHERE grant_id=$1),(SELECT count(*) FROM dreamecho_memory.content_ingress_origins WHERE grant_id=$1),(SELECT count(*) FROM dreamecho_world.creation_receipts WHERE target_grant_id=$1)`, c.grant).Scan(&bindings, &ingress, &creations); err != nil || bindings != 0 || ingress != 0 || creations != 0 {
		t.Fatal("cleanup-first launch rejection left a partial actual world", bindings, ingress, creations, err)
	}
}
