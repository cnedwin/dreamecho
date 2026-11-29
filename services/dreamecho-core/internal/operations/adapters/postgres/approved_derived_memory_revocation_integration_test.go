//go:build integration

package postgres_test

import (
	"context"
	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"net/url"
	"testing"
)

func TestApprovedDerivedMemoryRevocationActualPostgres(t *testing.T) {
	var f *privatePlaytestHTTPFixture
	var turn *privatePlaytestHTTPTurn
	var learner *core.MemoryLearningWorker
	var original memory.LearningJobLocator
	var certs map[string]memory.CommittedExperienceCertificate
	var ids map[string]string
	var calls func() int64
	var snapshot func() string
	var before string
	var n int64
	approvedPublishedMemoryFlow(t, func(t *testing.T, fixture *privatePlaytestHTTPFixture, actualTurn *privatePlaytestHTTPTurn, run approvedPlayerTextRun, actualLearner *core.MemoryLearningWorker, locator memory.LearningJobLocator, command memory.LearningJobCommand) {
		f, turn, learner, original = fixture, actualTurn, actualLearner, locator
		calls = func() int64 { return run.providerCalls.Load() }
		s := turn.location.Scope
		certs = map[string]memory.CommittedExperienceCertificate{}
		for _, c := range command.Experiences {
			if c.TurnID != turn.location.Identity.TurnID || c.RunID != turn.location.Identity.RunID {
				t.Fatal("foreign certificate")
			}
			certs[c.Kind] = c
		}
		if certs["approved_delivery"].Source.SourceID == "" || certs["player_input"].Source.SourceID == "" || certs["approved_delivery"].Source.SourceID == certs["player_input"].Source.SourceID {
			t.Fatal("distinct actual source certificates missing")
		}
		ids = map[string]string{}
		for kind, c := range certs {
			var id string
			err := f.author.pool.QueryRow(context.Background(), `SELECT memory_id FROM dreamecho_memory.committed_experience_memories WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND observation_id=$6 AND observer_id=$7 AND purpose='story_generation'`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, c.ObservationID, c.ObserverID).Scan(&id)
			if err != nil {
				t.Fatal("projected memory", kind, err)
			}
			ids[kind] = id
		}
		snapshot = func() string {
			var v string
			err := f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT revision FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_interaction.commit_receipts x WHERE turn_id=$6 AND run_id=$7),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.dispatch_authorizations x WHERE turn_id=$6 AND run_id=$7),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.user_settlements x WHERE instance_id=$4),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE instance_id=$4),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3))::text`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&v)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		if calls() != 1 {
			t.Fatal("expected one synthetic sender call")
		}
		approvedRevocationCheckReads(t, f, turn, certs, ids, true)
		before, n = snapshot(), calls()
	})
	approvedRevocationCheckReads(t, f, turn, certs, ids, false)
	replay, err := learner.Process(context.Background(), original)
	if err != nil || replay.Disposition != "terminal" || replay.Job.State != "COMPLETE" {
		t.Fatal("old job replay", replay.Disposition, err)
	}
	approvedRevocationCheckReads(t, f, turn, certs, ids, false)
	if snapshot() != before || calls() != n || n != 1 {
		t.Fatal("replay changed original turn, ledgers or sender calls")
	}
}

func approvedRevocationCheckReads(t *testing.T, f *privatePlaytestHTTPFixture, turn *privatePlaytestHTTPTurn, certs map[string]memory.CommittedExperienceCertificate, ids map[string]string, live bool) {
	t.Helper()
	s := turn.location.Scope
	for _, kind := range []string{"approved_delivery", "player_input"} {
		c := certs[kind]
		scope := platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID, ObserverID: c.ObserverID}
		ms := memory.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
		readable := false
		k, err := f.bootstrap.Within(context.Background(), scope, func(ctx context.Context) error {
			_, e := f.author.config.Memory.ReadSourceBody(ctx, ms, c.Source.SourceID)
			readable = e == nil
			if e != nil && !errors.Is(e, memory.ErrNotFound) {
				return e
			}
			return nil
		})
		if err != nil || k != platform.Committed || readable != (live || kind == "player_input") {
			t.Fatal("source readability", kind, readable, err)
		}
		query := url.Values{"instanceId": {s.InstanceID}, "branchId": {s.BranchID}, "observerCharacterId": {c.ObserverID}, "limit": {"100"}}
		page := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/memory-records?"+query.Encode(), "", ""), 200)
		found := false
		for _, item := range page["records"].([]any) {
			r := item.(map[string]any)
			if r["memoryId"] == ids[kind] && r["observationId"] == c.ObservationID && r["layer"] == "l3_episodic" {
				found = true
			}
		}
		if found != (live || kind == "player_input") {
			t.Fatal("L3 list visibility", kind, found)
		}
	}
}

func TestApprovedPendingLearningRevocationActualPostgres(t *testing.T) {
	var f *privatePlaytestHTTPFixture
	var turn *privatePlaytestHTTPTurn
	var learner *core.MemoryLearningWorker
	var original memory.LearningJobLocator
	var calls func() int64
	var snapshot func() string
	var before string
	approvedPublishedMemoryFlow(t, func(t *testing.T, fixture *privatePlaytestHTTPFixture, first *privatePlaytestHTTPTurn, firstRun approvedPlayerTextRun, _ *core.MemoryLearningWorker, _ memory.LearningJobLocator, _ memory.LearningJobCommand) {
		f = fixture
		turn = prepareApprovedPublishedPlayerTextWithRevision(t, f, first.launch, 1, "revocation_pending")
		secondRun := runApprovedRehearsalPlayerText(t, turn)
		calls = func() int64 { return firstRun.providerCalls.Load() + secondRun.providerCalls.Load() }
		if firstRun.providerCalls.Load() != 1 || secondRun.providerCalls.Load() != 1 {
			t.Fatal("expected one synthetic sender call for each original")
		}
		s := turn.location.Scope
		var jobID, state string
		var experiences int
		err := f.author.pool.QueryRow(context.Background(), `SELECT job_id,state,jsonb_array_length(command->'experiences') FROM dreamecho_memory.learning_jobs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&jobID, &state, &experiences)
		if err != nil || state != "PENDING" || experiences == 0 {
			t.Fatal("second actual pending learning job", state, experiences, err)
		}
		learner, err = core.NewMemoryLearningWorker(core.MemoryLearningWorkerConfig{ExecutionWorker: secondRun.worker, Discovery: memoryDB.NewLearningDiscovery(secondRun.discovery), ProjectExperience: func(ctx context.Context, v core.Scope, q memory.LearningJob) (int, bool, error) {
			result, e := f.author.config.Memory.ProjectCommittedExperienceBatch(ctx, memory.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}, q.Command.Experiences, q.NextExperience, 4)
			return result.Next, result.CursorComplete, e
		}})
		if err != nil {
			t.Fatal(err)
		}
		locators, err := learner.Discover(context.Background(), 8)
		if err != nil {
			t.Fatal(err)
		}
		for _, locator := range locators {
			if locator.JobID == jobID {
				original = locator
			}
		}
		if original.JobID == "" || original.TurnID != turn.location.Identity.TurnID || original.RunID != turn.location.Identity.RunID {
			t.Fatal("second original job not discovered")
		}
		snapshot = func() string {
			var v string
			err := f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT revision FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_interaction.commit_receipts x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.dispatch_authorizations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.user_settlements x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3))::text`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&v)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		if approvedPendingMemoryCount(t, f, turn) != 0 {
			t.Fatal("pending job already projected L3")
		}
		before = snapshot()
	})
	result, err := learner.Process(context.Background(), original)
	if err != nil || result.Disposition != "HELD" || result.Job.State != "HELD" || result.Job.Reason != "source_unavailable" {
		t.Fatal("revoked pending job did not hold", result.Disposition, result.Job.State, result.Job.Reason, err)
	}
	if approvedPendingMemoryCount(t, f, turn) != 0 {
		t.Fatal("revoked pending job projected L3")
	}
	replay, err := learner.Process(context.Background(), original)
	if err != nil || replay.Disposition != "terminal" || replay.Job.State != "HELD" || replay.Job.Reason != "source_unavailable" {
		t.Fatal("held job replay", replay.Disposition, replay.Job.State, replay.Job.Reason, err)
	}
	if approvedPendingMemoryCount(t, f, turn) != 0 || snapshot() != before || calls() != 2 {
		t.Fatal("held job replay changed L3, originals, ledger or sender calls")
	}
}

func approvedPendingMemoryCount(t *testing.T, f *privatePlaytestHTTPFixture, turn *privatePlaytestHTTPTurn) int64 {
	t.Helper()
	s := turn.location.Scope
	var count int64
	err := f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.committed_experience_memories m JOIN dreamecho_world.committed_experience_observations o USING(tenant_id,principal_id,region,instance_id,branch_id,observation_id) WHERE o.tenant_id=$1 AND o.principal_id=$2 AND o.region=$3 AND o.instance_id=$4 AND o.branch_id=$5 AND o.turn_id=$6 AND o.run_id=$7`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&count)
	if err != nil {
		t.Fatal("second turn memory count", err)
	}
	return count
}
