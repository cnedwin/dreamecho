//go:build integration

package postgres_test

import (
	"context"
	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"testing"
	"time"
)

type cleanupFixture struct {
	f                                                        *privatePlaytestHTTPFixture
	pool                                                     *pgxpool.Pool
	manager                                                  *platform.Manager
	service                                                  *core.PlaytestCleanupService
	uow                                                      *composition.PlaytestCleanupUnitOfWork
	job, grant, instance, branch, root, independent, derived string
	scope                                                    platform.Scope
	memory                                                   *memory.Service
}

func (c *cleanupFixture) revoke(t *testing.T) {
	t.Helper()
	var tag string
	if e := c.f.author.pool.QueryRow(context.Background(), `SELECT grant_etag FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1`, c.grant).Scan(&tag); e != nil {
		t.Fatal(e)
	}
	privatePlaytestHTTPValue(t, contentRevisionCall(c.f.author, "POST", "/api/dreamecho/v1/private-playtest-grants/"+c.grant+"/revocations", []byte(`{"reason":"owner_requested"}`), "private_cleanup_revoke_original", tag), 200)
}

func TestCleanupReservedDescendantsAndTextProjectionsStayErasedWithoutTouchingTurn(t *testing.T) {
	c := newCleanupFixture(t, true, false)
	turn, run, commit := c.f.author.id("turn", "cleanup-open"), c.f.author.id("run", "cleanup-open"), c.f.author.id("commit", "cleanup-open")
	candidate, delivery := c.f.author.id("source", "reserved-candidate"), c.f.author.id("source", "reserved-delivery")
	group, record := c.f.author.id("evidencegroup", "cleanup"), c.f.author.id("memory", "cleanup")
	manifest, view := c.f.author.id("manifest", "cleanup"), c.f.author.id("view", "cleanup")
	c.tx(t, c.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region, c.instance, c.branch, turn, run, digest("cleanup original open input"), commit); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)VALUES($1,$2,$3,$4,$5,$6,$7)`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region, c.instance, c.branch, turn, run); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.turn_controls(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)VALUES($1,$2,$3,$4,$5,$6,$7)`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region, c.instance, c.branch, turn, run); e != nil {
			return e
		}
		ref, e := c.memory.ReadSource(ctx, c.ms(), c.root)
		if e != nil {
			return e
		}
		if _, e = c.memory.ReserveLineage(ctx, c.ms(), memory.LineagePlan{Identity: memory.LineagePlanIdentity{TurnID: turn, RunID: run, CommitKey: commit, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1}, CandidateSourceID: candidate, DeliverySourceID: delivery, ContextBindingHash: digest("cleanup exact context"), Sources: []memory.SourceRef{ref}}); e != nil {
			return e
		}
		if _, e = c.memory.CreateInputSource(ctx, c.ms(), memory.InputSource{SourceID: candidate, Kind: "context", BodyHash: digest("reserved candidate body"), Text: "reserved candidate body"}); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.records(tenant_id,principal_id,region,instance_id,branch_id,memory_id,layer,subject_kind,subject_id,source_id,source_revision,evidence_status,projection,event_time,valid_from)VALUES($1,$2,$3,$4,$5,$6,'L1','STORY_PERSONA',$2,$7,1,'claimed','{"schemaVersion":"1","body":{"secret":"derived record text"}}',clock_timestamp(),clock_timestamp())`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region, c.instance, c.branch, record, c.derived); e != nil {
			return e
		}
		derived, e := c.memory.ReadSource(ctx, c.ms(), c.derived)
		if e != nil {
			return e
		}
		if e = c.memory.PutEvidenceGroup(ctx, c.ms(), memory.EvidenceGroup{GroupID: group, SceneID: c.f.author.id("scene", "cleanup"), Public: true, Purpose: "story_generation", ValidFrom: time.Now().Add(-time.Minute), Components: memory.EvidenceComponents{Claim: memory.EvidenceComponent{Source: derived, Role: "claim", Text: "derived evidence body"}, SubjectBinding: memory.EvidenceComponent{Source: derived, Role: "subject_binding", Text: "derived subject text"}}}); e != nil {
			return e
		}
		derived, e = c.memory.ReadSource(ctx, c.ms(), c.derived)
		if e != nil {
			return e
		}
		if _, e = c.memory.SealManifest(ctx, c.ms(), memory.ManifestCommand{ManifestID: manifest, TurnID: turn, RunID: run, ContextHash: digest("cleanup projection manifest"), Sources: []memory.SourceRef{derived}}); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.profile_views(tenant_id,principal_id,region,instance_id,branch_id,view_id,view_kind,purpose,manifest_id,profile_revision,source_watermark,deletion_epoch,suppression_epoch,projection)VALUES($1,$2,$3,$4,$5,$6,'STORY_PERSONA','story_generation',$7,1,0,0,0,'{"schemaVersion":"1","body":{"secret":"derived profile body"}}')`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region, c.instance, c.branch, view, manifest)
		return e
	})
	actorScope := c.scope
	actorScope.ObserverID = c.f.author.id("character", "cleanup-private-observer")
	privateSource := c.f.author.id("source", "cleanup-private-observer")
	c.tx(t, actorScope, func(ctx context.Context) error {
		if _, e := c.memory.CreateInputSource(ctx, c.ms(), memory.InputSource{SourceID: privateSource, Kind: "memory", ObserverID: actorScope.ObserverID, BodyHash: digest("private observer derived body"), Text: "private observer derived body"}); e != nil {
			return e
		}
		return c.memory.AddDependency(ctx, c.ms(), c.root, privateSource)
	})
	var beforePlan, beforeControl string
	var journal int
	if e := c.f.author.pool.QueryRow(context.Background(), `SELECT to_jsonb(p)::text,to_jsonb(t)::text,(SELECT count(*) FROM dreamecho_memory.source_changes WHERE instance_id=$1) FROM dreamecho_memory.lineage_plans p JOIN dreamecho_interaction.turn_controls t USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) WHERE p.instance_id=$1`, c.instance).Scan(&beforePlan, &beforeControl, &journal); e != nil {
		t.Fatal(e)
	}
	c.revoke(t)
	c.tx(t, c.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var readable bool
		var edges int
		e := tx.QueryRow(ctx, `SELECT dreamecho_memory.source_readable($1,$2,$3,$4,$5,$6),(SELECT count(*) FROM dreamecho_memory.dependencies WHERE child_source_id=$6)`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region, c.instance, c.branch, candidate).Scan(&readable, &edges)
		if e == nil && (readable || edges != 0) {
			t.Fatal("reserved-only descendant lost its external ancestor gate", readable, edges)
		}
		return e
	})
	r, e := c.service.Complete(context.Background(), c.claim(t))
	if e != nil || r.Knowledge != core.Committed || r.Receipt == nil || r.Receipt.SourceCount != 5 || r.Receipt.BodyRowsDeleted != 4 || r.Receipt.RecordRowsCleared != 1 || r.Receipt.EvidenceRowsCleared != 1 || r.Receipt.ViewRowsCleared != 1 {
		t.Fatal("reserved/body projection cleanup", r, e)
	}
	var afterPlan, afterControl string
	var afterJournal int
	var emptyRecord, emptyEvidence bool
	if e := c.f.author.pool.QueryRow(context.Background(), `SELECT to_jsonb(p)::text,to_jsonb(t)::text,(SELECT count(*) FROM dreamecho_memory.source_changes WHERE instance_id=$1),(SELECT projection->'body'='{}'::jsonb FROM dreamecho_memory.records WHERE memory_id=$2),(SELECT components='{}'::jsonb FROM dreamecho_memory.evidence_groups WHERE group_id=$3) FROM dreamecho_memory.lineage_plans p JOIN dreamecho_interaction.turn_controls t USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) WHERE p.instance_id=$1`, c.instance, record, group).Scan(&afterPlan, &afterControl, &afterJournal, &emptyRecord, &emptyEvidence); e != nil || beforePlan != afterPlan || beforeControl != afterControl || journal != afterJournal || !emptyRecord || !emptyEvidence {
		t.Fatal("cleanup rewrote unknown/open operation metadata, emitted false correction, or left text", e)
	}
	k, e := c.manager.Within(context.Background(), c.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,body)VALUES($1,$2,$3,$4,$5,$6,1,'reserved candidate body')`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region, c.instance, c.branch, candidate)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("completed reserved descendant body resurrected", k, e)
	}
}

type cleanupCompletionAckFault struct{ inner ports.CleanupUnitOfWork }

func (f cleanupCompletionAckFault) WithinCleanup(ctx context.Context, w domain.CleanupWork, fn func(context.Context) error) (domain.Knowledge, error) {
	k, e := f.inner.WithinCleanup(ctx, w, fn)
	if e == nil && k == domain.Committed {
		return domain.Reconciling, errors.New("actual cleanup COMMIT acknowledgement hidden")
	}
	return k, e
}
func TestCleanupCommitUnknownWithholdsResultAndOnlyOriginalReceiptRecovers(t *testing.T) {
	c := newCleanupFixture(t, true)
	s := core.NewPlaytestCleanupService(adapter.NewPlaytestCleanupStore(c.pool), cleanupCompletionAckFault{c.uow})
	claim, e := s.Claim(context.Background(), c.job)
	if e != nil || claim.Lease == nil {
		t.Fatal(claim, e)
	}
	r, e := s.Complete(context.Background(), claim.Lease)
	if e == nil || r.Knowledge != core.Reconciling || r.Receipt != nil {
		t.Fatal("unknown cleanup released prepared completion", r, e)
	}
	status, e := s.Inspect(context.Background(), c.job)
	if e != nil || status.State != "COMPLETE" || status.Receipt == nil || status.Receipt.BodyRowsDeleted != 2 {
		t.Fatal("actual unknown COMMIT original not located", status, e)
	}
	again, e := s.Inspect(context.Background(), c.job)
	if e != nil || *again.Receipt != *status.Receipt {
		t.Fatal("cleanup original unstable", again, e)
	}
	if _, e = s.Complete(context.Background(), claim.Lease); !errors.Is(e, core.ErrCleanupLease) {
		t.Fatal("unknown completion was automatically reexecuted", e)
	}
}

func TestCleanupKnownActiveAnchorCannotManufactureTerminalOrReleaseQuota(t *testing.T) {
	c := newCleanupFixture(t, true, false)
	claim := c.claim(t)
	r, e := c.service.Complete(context.Background(), claim)
	if !errors.Is(e, core.ErrCleanupNotEligible) || r.Knowledge != core.KnownNotCommitted || r.Receipt != nil {
		t.Fatal("active anchor fabricated completion", r, e)
	}
	var receipts int
	var projected bool
	if e = c.f.author.pool.QueryRow(context.Background(), `SELECT projection_json IS NOT NULL,(SELECT count(*) FROM dreamecho_operations.playtest_cleanup_receipts WHERE job_id=$2) FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1`, c.grant, c.job).Scan(&projected, &receipts); e != nil || !projected || receipts != 0 {
		t.Fatal("ineligible cleanup changed bodies/receipt", projected, receipts, e)
	}
}

func cleanupExistingWorld(t *testing.T, f *privatePlaytestHTTPFixture, grant string) *cleanupFixture {
	t.Helper()
	c := &cleanupFixture{f: f, grant: grant, memory: memory.NewService(memoryDB.NewRepository(loadHTTPValidator(t)))}
	if e := f.author.pool.QueryRow(context.Background(), `SELECT j.job_id,j.tenant_id,j.viewer_principal_id,j.region,e.instance_id,e.branch_id,e.ingress_source_id FROM dreamecho_operations.playtest_cleanup_jobs j JOIN dreamecho_world.instance_entry_bindings e ON e.grant_id=j.grant_id AND e.tenant_id=j.tenant_id AND e.principal_id=j.viewer_principal_id AND e.region=j.region WHERE j.grant_id=$1`, grant).Scan(&c.job, &c.scope.TenantID, &c.scope.PrincipalID, &c.scope.Region, &c.instance, &c.branch, &c.root); e != nil {
		t.Fatal(e)
	}
	c.scope.InstanceID, c.scope.BranchID = c.instance, c.branch
	if f.author.loginPool == nil {
		t.Fatal("actual cleanup application login pool required")
	}
	cfg := f.author.loginPool.Config().Copy()
	if cfg.ConnConfig.User != f.author.login {
		t.Fatal("cleanup login must match original grant service identity")
	}
	var e error
	c.pool, e = pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.pool.Close)
	c.manager, e = platform.NewManager(c.pool, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 5 * time.Second, TransactionTimeout: 6 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	c.uow, e = composition.NewPlaytestCleanupUnitOfWork(context.Background(), c.pool)
	if e != nil {
		t.Fatal(e)
	}
	c.service = core.NewPlaytestCleanupService(adapter.NewPlaytestCleanupStore(c.pool), c.uow)
	return c
}

func TestCleanupRetirementSurvivesRealAbortOfReservedOriginal(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	c := cleanupExistingWorld(t, p.fixture, privatePlaytestGrantID(p.grant))
	candidate, delivery := c.f.author.id("source", "retire-after-close-candidate"), c.f.author.id("source", "retire-after-close-delivery")
	c.tx(t, c.scope, func(ctx context.Context) error {
		ref, e := c.memory.ReadSource(ctx, c.ms(), c.root)
		if e != nil {
			return e
		}
		if _, e = c.memory.ReserveLineage(ctx, c.ms(), memory.LineagePlan{Identity: memory.LineagePlanIdentity{TurnID: p.location.Identity.TurnID, RunID: p.location.Identity.RunID, CommitKey: p.location.Identity.CommitKey, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1}, CandidateSourceID: candidate, DeliverySourceID: delivery, ContextBindingHash: digest("actual original reserved context"), Sources: []memory.SourceRef{ref}}); e != nil {
			return e
		}
		_, e = c.memory.CreateInputSource(ctx, c.ms(), memory.InputSource{SourceID: candidate, Kind: "context", BodyHash: digest("retired candidate body"), Text: "retired candidate body"})
		return e
	})
	p.revoke(t)
	r, e := c.service.Complete(context.Background(), c.claim(t))
	if e != nil || r.Knowledge != core.Committed {
		t.Fatal("actual original retirement", r, e)
	}
	result, e := p.engine(t, realPythonRuntime(t, p.fixture.validator)).Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e == nil || result.Knowledge != core.Committed || result.Snapshot.BusinessOutcome != "ABORTED" || result.Snapshot.AbortReceipt == nil || result.Snapshot.ReleasedUnits != 1 {
		t.Fatal("actual known-uncommitted original did not close independently after cleanup", result, e)
	}
	var state string
	if e = c.f.author.pool.QueryRow(context.Background(), `SELECT state FROM dreamecho_memory.lineage_plans WHERE turn_id=$1`, p.location.Identity.TurnID).Scan(&state); e != nil || state != "ABORTED" {
		t.Fatal("plan was not closed by the real original operation", state, e)
	}
	c.tx(t, c.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var readable bool
		e := tx.QueryRow(ctx, `SELECT dreamecho_memory.source_readable($1,$2,$3,$4,$5,$6)`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region, c.instance, c.branch, candidate).Scan(&readable)
		if e == nil && readable {
			t.Fatal("closed reserved plan revived a retired body identity")
		}
		return e
	})
	for _, id := range []string{candidate, delivery} {
		k, e := c.manager.Within(context.Background(), c.scope, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			if id == candidate {
				_, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,body)VALUES($1,$2,$3,$4,$5,$6,1,'retired candidate body')`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region, c.instance, c.branch, id)
				return e
			}
			_, e := c.memory.CreateInputSource(ctx, c.ms(), memory.InputSource{SourceID: id, Kind: "delivery", BodyHash: digest("future delivery"), Text: "future delivery"})
			return e
		})
		if e == nil || k != platform.KnownNotCommitted {
			t.Fatal("retired materialized/reserved ID resurrected after actual plan closure", id, k, e)
		}
	}
}

func TestCleanupAfterActualRuntimeCommitPreservesAllProcurementAndSettlement(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	runtime := realPythonRuntime(t, p.fixture.validator)
	result, e := p.engine(t, runtime).Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || result.Knowledge != core.Committed || result.Snapshot.Receipt == nil {
		t.Fatal(result, e)
	}
	c := cleanupExistingWorld(t, p.fixture, privatePlaytestGrantID(p.grant))
	snapshot := func() string {
		var value string
		if e := c.f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_object('controls',(SELECT jsonb_agg(to_jsonb(x) ORDER BY turn_id) FROM dreamecho_interaction.turn_controls x WHERE instance_id=$1),'prepared',(SELECT jsonb_agg(to_jsonb(x) ORDER BY commit_attempt_id) FROM dreamecho_interaction.prepared_commits x WHERE instance_id=$1),'dispatch',(SELECT jsonb_agg(to_jsonb(x) ORDER BY dispatch_id) FROM dreamecho_operations.dispatch_authorizations x WHERE instance_id=$1),'outcomes',(SELECT jsonb_agg(to_jsonb(x) ORDER BY dispatch_id) FROM dreamecho_operations.dispatch_outcomes x WHERE instance_id=$1),'settlements',(SELECT jsonb_agg(to_jsonb(x) ORDER BY turn_id) FROM dreamecho_commerce.user_settlements x WHERE instance_id=$1),'receipts',(SELECT jsonb_agg(to_jsonb(x) ORDER BY turn_id) FROM dreamecho_interaction.commit_receipts x WHERE instance_id=$1),'ledger',(SELECT jsonb_agg(to_jsonb(x) ORDER BY account_id,entry_id) FROM dreamecho_commerce.ledger_entries x WHERE principal_id=$2))::text`, c.instance, c.scope.PrincipalID).Scan(&value); e != nil {
			t.Fatal(e)
		}
		return value
	}
	before := snapshot()
	p.revoke(t)
	r, e := c.service.Complete(context.Background(), c.claim(t))
	if e != nil || r.Knowledge != core.Committed || r.Receipt == nil {
		t.Fatal("post-commit cleanup", r, e)
	}
	if after := snapshot(); after != before {
		t.Fatal("cleanup altered real dispatch, supplier outcome, commit, settlement or ledger metadata")
	}
	var inputs int
	if e = c.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.source_bodies b JOIN dreamecho_memory.sources s USING(tenant_id,principal_id,region,instance_id,branch_id,source_id) WHERE s.instance_id=$1 AND s.source_kind='message'`, c.instance).Scan(&inputs); e != nil || inputs != 1 {
		t.Fatal("actual player's independent accepted input was deleted", inputs, e)
	}
}

func TestCleanupRealIssuerInvalidationNeedsNoActiveSubjectAndNullsAuthorProjection(t *testing.T) {
	c := newCleanupFixture(t, true, false)
	if _, e := c.f.author.pool.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, c.scope.TenantID, c.scope.PrincipalID, c.scope.Region); e != nil {
		t.Fatal(e)
	}
	r, e := c.service.Complete(context.Background(), c.claim(t))
	if e != nil || r.Knowledge != core.Committed || r.Receipt == nil || r.Receipt.CauseKind != "issuer_invalidated" {
		t.Fatal("expired/revoked player identity blocked the independent real cleanup", r, e)
	}
	var body *string
	if e = c.f.author.pool.QueryRow(context.Background(), `SELECT projection_json FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1`, c.grant).Scan(&body); e != nil || body != nil {
		t.Fatal("identity invalidation left author copy body", e)
	}
}

func TestCleanupActualLeaseCannotExpandDAGToIndependentInput(t *testing.T) {
	c := newCleanupFixture(t, true)
	claim := c.claim(t)
	status, e := c.service.Inspect(context.Background(), c.job)
	if e != nil {
		t.Fatal(e)
	}
	k, e := c.manager.Within(context.Background(), c.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `SELECT set_config('dreamecho.cleanup_job_id',$1,true),set_config('dreamecho.cleanup_lease_id',$2,true),set_config('dreamecho.cleanup_fence',$3,true)`, c.job, status.LeaseID, fmt.Sprint(status.Fence)); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `UPDATE dreamecho_operations.playtest_cleanup_jobs SET instance_id=$2,branch_id=$3,ingress_source_id=$4,source_ids=ARRAY[$4,$5] WHERE job_id=$1`, c.job, c.instance, c.branch, c.root, c.independent)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("real lease expanded its actual source set", k, e)
	}
	r, e := c.service.Complete(context.Background(), claim)
	if e != nil || r.Knowledge != core.Committed {
		t.Fatal("failed expansion corrupted real lease", r, e)
	}
}

func newCleanupFixture(t *testing.T, launch bool, revoke ...bool) *cleanupFixture {
	t.Helper()
	f := newPrivatePlaytestHTTP(t)
	d := f.draft(t)
	g := f.grant(t, d, "private_cleanup_grant_original")
	gid := privatePlaytestGrantID(g)
	c := &cleanupFixture{f: f, grant: gid, memory: memory.NewService(memoryDB.NewRepository(loadHTTPValidator(t)))}
	if e := f.author.pool.QueryRow(context.Background(), `SELECT job_id,tenant_id,viewer_principal_id,region FROM dreamecho_operations.playtest_cleanup_jobs WHERE grant_id=$1`, gid).Scan(&c.job, &c.scope.TenantID, &c.scope.PrincipalID, &c.scope.Region); e != nil {
		t.Fatal(e)
	}
	if f.author.loginPool == nil {
		t.Fatal("actual cleanup application login pool required")
	}
	cfg := f.author.loginPool.Config().Copy()
	if cfg.ConnConfig.User != f.author.login {
		t.Fatal("cleanup login must match original grant service identity")
	}
	var e error
	c.pool, e = pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.pool.Close)
	c.manager, e = platform.NewManager(c.pool, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 5 * time.Second, TransactionTimeout: 6 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	c.uow, e = composition.NewPlaytestCleanupUnitOfWork(context.Background(), c.pool)
	if e != nil {
		t.Fatal(e)
	}
	c.service = core.NewPlaytestCleanupService(adapter.NewPlaytestCleanupStore(c.pool), c.uow)
	if launch {
		l := f.launch(t, gid, "private_cleanup_launch_original")
		r := l["receipt"].(map[string]any)
		c.instance = r["instance"].(map[string]any)["instanceId"].(string)
		if e := f.author.pool.QueryRow(context.Background(), `SELECT branch_id,ingress_source_id FROM dreamecho_world.instance_entry_bindings WHERE grant_id=$1`, gid).Scan(&c.branch, &c.root); e != nil {
			t.Fatal(e)
		}
		c.scope.InstanceID = c.instance
		c.scope.BranchID = c.branch
		c.independent = f.author.id("source", "cleanup-independent")
		c.derived = f.author.id("source", "cleanup-derived")
		c.tx(t, c.scope, func(ctx context.Context) error {
			s := c.ms()
			if _, e := c.memory.CreateInputSource(ctx, s, memory.InputSource{SourceID: c.independent, Kind: "message", BodyHash: digest("independent player input"), Text: "independent player input"}); e != nil {
				return e
			}
			if _, e := c.memory.CreateInputSource(ctx, s, memory.InputSource{SourceID: c.derived, Kind: "memory", BodyHash: digest("private derived body"), Text: "private derived body"}); e != nil {
				return e
			}
			return c.memory.AddDependency(ctx, s, c.root, c.derived)
		})
	}
	if len(revoke) == 0 || revoke[0] {
		privatePlaytestHTTPValue(t, contentRevisionCall(f.author, "POST", "/api/dreamecho/v1/private-playtest-grants/"+gid+"/revocations", []byte(`{"reason":"owner_requested"}`), "private_cleanup_revoke_original", g["receipt"].(map[string]any)["etag"].(string)), 200)
	}
	return c
}
func (c *cleanupFixture) ms() memory.Scope {
	return memory.Scope{TenantID: c.scope.TenantID, PrincipalID: c.scope.PrincipalID, Region: c.scope.Region, InstanceID: c.scope.InstanceID, BranchID: c.scope.BranchID}
}
func (c *cleanupFixture) tx(t *testing.T, s platform.Scope, fn func(context.Context) error) {
	t.Helper()
	k, e := c.manager.Within(context.Background(), s, fn)
	if e != nil || k != platform.Committed {
		t.Fatal("actual cleanup fixture UOW", k, e)
	}
}
func (c *cleanupFixture) claim(t *testing.T) *core.PlaytestCleanupLease {
	t.Helper()
	r, e := c.service.Claim(context.Background(), c.job)
	if e != nil || r.Knowledge != core.Committed || r.Lease == nil {
		t.Fatal("actual cleanup claim", r, e)
	}
	return r.Lease
}
func TestCleanupActualLeasedDAGDeletesBodyWithoutReadingAndKeepsInput(t *testing.T) {
	c := newCleanupFixture(t, true)
	var before int
	if e := c.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.source_bodies WHERE instance_id=$1`, c.instance).Scan(&before); e != nil || before != 3 {
		t.Fatal(before, e)
	}
	c.tx(t, c.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var n int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.source_bodies WHERE source_id=$1 OR source_id=$2`, c.root, c.derived).Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			t.Fatal("cleanup-paused body visible")
		}
		tag, e := tx.Exec(ctx, `DELETE FROM dreamecho_memory.source_bodies`)
		if e == nil && tag.RowsAffected() != 0 {
			t.Fatal("ordinary Core without lease deleted private-world bodies")
		}
		return e
	})
	lease := c.claim(t)
	statusBefore, e := c.service.Inspect(context.Background(), c.job)
	if e != nil {
		t.Fatal(e)
	}
	c.tx(t, c.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `SELECT set_config('dreamecho.cleanup_job_id',$1,true),set_config('dreamecho.cleanup_lease_id',$2,true),set_config('dreamecho.cleanup_fence',$3,true)`, c.job, statusBefore.LeaseID, fmt.Sprint(statusBefore.Fence)); e != nil {
			return e
		}
		var n int
		e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.source_bodies WHERE source_id=$1`, c.independent).Scan(&n)
		if e == nil && n != 0 {
			t.Fatal("cleanup's real lease broadened readable independent player text")
		}
		return e
	})
	r, e := c.service.Complete(context.Background(), lease)
	if e != nil || r.Knowledge != core.Committed || r.Receipt == nil || r.Receipt.SourceCount != 2 || r.Receipt.BodyRowsDeleted != 2 {
		t.Fatal("actual leased cleanup", r, e)
	}
	var n int
	if e = c.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.source_bodies WHERE instance_id=$1 AND source_id=$2 AND body='independent player input'`, c.instance, c.independent).Scan(&n); e != nil || n != 1 {
		t.Fatal("independent input was removed", n, e)
	}
	status, e := c.service.Inspect(context.Background(), c.job)
	if e != nil || status.Receipt == nil || *status.Receipt != *r.Receipt {
		t.Fatal("cleanup original changed", status, e)
	}
	if _, e = c.service.Complete(context.Background(), lease); !errors.Is(e, core.ErrCleanupLease) {
		t.Fatal("same opaque lease consumed twice", e)
	}
	c.tx(t, c.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var ok bool
		e := tx.QueryRow(ctx, `SELECT dreamecho_content.playtest_cleanup_completed($1,$2,$3,$4)`, c.scope.TenantID, c.f.author.scope.PrincipalID, c.scope.Region, c.grant).Scan(&ok)
		if e == nil && !ok {
			t.Fatal("real completion did not release quota")
		}
		return e
	})
}
func TestCleanupOrphanGrantStillNeedsRealReceiptAndClearedProjection(t *testing.T) {
	c := newCleanupFixture(t, false)
	r, e := c.service.Complete(context.Background(), c.claim(t))
	if e != nil || r.Knowledge != core.Committed || r.Receipt == nil || r.Receipt.SourceCount != 0 || r.Receipt.InstanceID != "" {
		t.Fatal("orphan completion", r, e)
	}
	var body *string
	if e = c.f.author.pool.QueryRow(context.Background(), `SELECT projection_json FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1`, c.grant).Scan(&body); e != nil || body != nil {
		t.Fatal("orphan projection survived", e)
	}
}
func TestCleanupForgedForeignAndExpiredLeaseCannotDelete(t *testing.T) {
	c := newCleanupFixture(t, true)
	for _, bad := range []string{"forged", "wrong-root", "foreign-principal"} {
		s := c.scope
		if bad == "wrong-root" {
			s.BranchID = c.f.author.id("branch", "wrong-cleanup-root")
		}
		if bad == "foreign-principal" {
			s.PrincipalID = c.f.author.id("principal", "wrong-cleanup-principal")
		}
		c.tx(t, s, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			if _, e := tx.Exec(ctx, `SELECT set_config('dreamecho.cleanup_job_id',$1,true),set_config('dreamecho.cleanup_lease_id',$2,true),set_config('dreamecho.cleanup_fence','1',true)`, c.job, c.f.author.id("cleanuplease", "forged")); e != nil {
				return e
			}
			tag, e := tx.Exec(ctx, `DELETE FROM dreamecho_memory.source_bodies`)
			if e == nil && tag.RowsAffected() != 0 {
				t.Fatal("fake lease deleted bodies", bad)
			}
			return e
		})
	}
	lease := c.claim(t)
	if _, e := c.f.author.pool.Exec(context.Background(), `UPDATE dreamecho_operations.playtest_cleanup_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE job_id=$1`, c.job); e == nil {
		t.Fatal("admin direct lease tamper should still hit immutable lease guard")
	}
	// Real lease expiration is passive. It must not manufacture a completion.
	if _, e := c.service.Complete(context.Background(), &core.PlaytestCleanupLease{}); !errors.Is(e, core.ErrCleanupLease) {
		t.Fatal("zero fabricated capability accepted", e)
	}
	var remaining float64
	if e := c.f.author.pool.QueryRow(context.Background(), `SELECT greatest(extract(epoch from lease_until-clock_timestamp()),0)::float8 FROM dreamecho_operations.playtest_cleanup_jobs WHERE job_id=$1`, c.job).Scan(&remaining); e != nil {
		t.Fatal(e)
	}
	time.Sleep(time.Duration(remaining*float64(time.Second)) + 30*time.Millisecond)
	r, e := c.service.Complete(context.Background(), lease)
	if !errors.Is(e, core.ErrCleanupLease) || r.Knowledge != core.KnownNotCommitted {
		t.Fatal("passively expired real DB lease mutated bodies", r, e)
	}
	var n int
	if e = c.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.source_bodies WHERE instance_id=$1`, c.instance).Scan(&n); e != nil || n != 3 {
		t.Fatal("expired lease deleted bodies", n, e)
	}
}
