//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/url"
	"testing"
	"time"

	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/adapters/composition"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func TestApprovedPublishedPlayerMemoryActualPostgres(t *testing.T) {
	approvedPublishedMemoryFlow(t, nil)
}

func approvedPublishedMemoryFlow(t *testing.T, afterLearning func(*testing.T, *privatePlaytestHTTPFixture, *privatePlaytestHTTPTurn, approvedPlayerTextRun, *core.MemoryLearningWorker, memory.LearningJobLocator, memory.LearningJobCommand)) {
	t.Helper()
	approvedPublicWorldFlow(t, func(t *testing.T, f *privatePlaytestHTTPFixture, entry map[string]any) {
		instance := entry["receipt"].(map[string]any)["instance"].(map[string]any)
		instanceID, branchID := instance["instanceId"].(string), instance["rootBranchId"].(string)
		settingsPath := "/api/dreamecho/v1/timeline-branches/" + branchID + "/memory-learning-settings"
		settings := privatePlaytestHTTPValue(t, f.player.call("GET", settingsPath+"?instanceId="+url.QueryEscape(instanceID), "", ""), 200)
		if settings["learningEnabled"] != true {
			body := map[string]any{"instanceId": instanceID, "learningEnabled": true, "expectedGovernanceRevision": settings["governanceRevision"]}
			privatePlaytestHTTPValue(t, f.player.call("POST", settingsPath, string(privatePlaytestJSON(t, body)), "published_memory_enable_01"), 201)
		}
		turn := prepareApprovedPublishedPlayerText(t, f, entry)
		run := runApprovedRehearsalPlayerText(t, turn)
		scope := turn.location.Scope
		var jobID, state string
		var raw []byte
		err := f.author.pool.QueryRow(context.Background(), `SELECT job_id,state,command FROM dreamecho_memory.learning_jobs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&jobID, &state, &raw)
		if err != nil || state != "PENDING" {
			t.Fatal("actual published learning job missing", state, err)
		}
		var command memory.LearningJobCommand
		if err = json.Unmarshal(raw, &command); err != nil {
			t.Fatal("actual job command", err)
		}
		if len(command.Experiences) == 0 {
			t.Fatal("actual published learning job has no committed-experience certificates")
		}
		for _, cert := range command.Experiences {
			if cert.TurnID != turn.location.Identity.TurnID || cert.RunID != turn.location.Identity.RunID {
				t.Fatal("foreign committed-experience certificate")
			}
		}
		approvedPublishedMemoryOldCertificate(t, f, turn, command.Experiences[0])
		actorID := command.Experiences[0].ObserverID
		learner, err := core.NewMemoryLearningWorker(core.MemoryLearningWorkerConfig{ExecutionWorker: run.worker, Discovery: memoryDB.NewLearningDiscovery(run.discovery), ProjectExperience: func(tx context.Context, v core.Scope, q memory.LearningJob) (int, bool, error) {
			for _, cert := range q.Command.Experiences {
				if cert.TurnID != q.Command.TurnID || cert.RunID != q.Command.RunID {
					return q.NextExperience, false, core.ErrInconsistent
				}
			}
			result, e := f.author.config.Memory.ProjectCommittedExperienceBatch(tx, memory.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}, q.Command.Experiences, q.NextExperience, 4)
			return result.Next, result.CursorComplete, e
		}})
		if err != nil {
			t.Fatal("production memory worker", err)
		}
		locators, err := learner.Discover(context.Background(), 8)
		if err != nil {
			t.Fatal("learning job discovery", err)
		}
		index := -1
		for i := range locators {
			if locators[i].JobID == jobID {
				index = i
				break
			}
		}
		if index < 0 {
			t.Fatal("original published learning job not discovered")
		}
		original := locators[index]
		snapshot := func() string {
			var value string
			err := f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1 AND run_id=$2),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.user_settlements x WHERE instance_id=$3),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE instance_id=$3))::text`, turn.location.Identity.TurnID, turn.location.Identity.RunID, instanceID).Scan(&value)
			if err != nil {
				t.Fatal("financial and dispatch snapshot", err)
			}
			return value
		}
		before, calls := snapshot(), run.providerCalls.Load()
		events := make(chan composition.MemoryLearningSchedulerEvent, 32)
		scheduler, err := composition.NewMemoryLearningScheduler(composition.MemoryLearningSchedulerConfig{Context: context.Background(), Worker: learner, PollInterval: time.Second, Observe: func(e composition.MemoryLearningSchedulerEvent) {
			select {
			case events <- e:
			default:
			}
		}})
		if err != nil {
			t.Fatal("production scheduler", err)
		}
		defer scheduler.Close()
		timer := time.NewTimer(15 * time.Second)
		defer timer.Stop()
		done := false
		for !done {
			select {
			case event := <-events:
				if event.JobID != jobID {
					continue
				}
				if event.FailureCode != "" {
					t.Fatal("published job scheduler failure", event.FailureCode)
				}
				if event.Disposition == "COMPLETE" {
					done = true
				} else if event.Disposition == "SKIPPED" || event.Disposition == "HELD" || event.Disposition == "dead_letter" {
					t.Fatal("published learning did not complete", event.Disposition)
				}
			case <-timer.C:
				t.Fatal("published learning job did not finish")
			}
		}
		scheduler.Close()
		var obsID, memoryID string
		err = f.author.pool.QueryRow(context.Background(), `SELECT observation_id,memory_id FROM dreamecho_memory.committed_experience_memories WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND observer_id=$6 AND purpose='story_generation' ORDER BY observation_id LIMIT 1`, scope.TenantID, scope.PrincipalID, scope.Region, instanceID, branchID, actorID).Scan(&obsID, &memoryID)
		if err != nil {
			t.Fatal("published L3 not projected", err)
		}
		query := url.Values{"instanceId": {instanceID}, "branchId": {branchID}, "observerCharacterId": {actorID}, "limit": {"100"}}
		read := func() bool {
			page := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/memory-records?"+query.Encode(), "", ""), 200)
			for _, item := range page["records"].([]any) {
				record := item.(map[string]any)
				if record["memoryId"] == memoryID && record["layer"] == "l3_episodic" && record["observationId"] == obsID {
					return true
				}
			}
			return false
		}
		if !read() {
			t.Fatal("PLAYER cannot read actual published L3")
		}
		approvedPublishedMemoryAudience(t, f, turn)
		replay, err := learner.Process(context.Background(), original)
		if err != nil || replay.Disposition != "terminal" || replay.Job.State != "COMPLETE" {
			t.Fatal("original job replay not terminal", replay.Disposition, err)
		}
		if !read() || snapshot() != before || run.providerCalls.Load() != calls {
			t.Fatal("terminal replay changed supplier calls or charges")
		}
		if afterLearning != nil {
			afterLearning(t, f, turn, run, learner, original, command)
		}
	})
}

func approvedPublishedMemoryOldCertificate(t *testing.T, f *privatePlaytestHTTPFixture, turn *privatePlaytestHTTPTurn, cert memory.CommittedExperienceCertificate) {
	t.Helper()
	s := turn.location.Scope
	counts := func() [2]int64 {
		var n [2]int64
		err := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.recent_first_acquisitions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_world.committed_experience_observations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&n[0], &n[1])
		if err != nil {
			t.Fatal("actual first-acquisition and observation counts", err)
		}
		return n
	}
	before := counts()
	scoped := platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID, ObserverID: cert.ObserverID}
	k, err := f.bootstrap.Within(context.Background(), scoped, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var login, role string
		if e := tx.QueryRow(ctx, `SELECT session_user,current_user`).Scan(&login, &role); e != nil {
			return e
		}
		if login != f.author.login || role != "dreamecho_core" {
			t.Fatal("expected actual Core login", login, role)
		}
		var current bool
		if e := tx.QueryRow(ctx, `SELECT dreamecho_world.committed_experience_is_current($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, cert.ObservationID, cert.ObserverID, cert.Source.SourceID, cert.Source.SourceRevision, cert.Source.ContentHash).Scan(&current); e != nil {
			return e
		}
		if current {
			t.Fatal("committed certificate was incorrectly current in a later transaction")
		}
		return nil
	})
	if err != nil || k != platform.Committed {
		t.Fatal("later-transaction current check", k, err)
	}
	if after := counts(); after != before {
		t.Fatal("old certificate check created observation or acquisition", before, after)
	}
}

func approvedPublishedMemoryAudience(t *testing.T, f *privatePlaytestHTTPFixture, turn *privatePlaytestHTTPTurn) {
	t.Helper()
	var author map[string]any
	if json.Unmarshal(f.draftBody, &author) != nil {
		t.Fatal("saved source fixture")
	}
	characters := author["definition"].(map[string]any)["characters"].([]any)
	if len(characters) != 2 {
		t.Fatal("expected present and absent fixture cast")
	}
	absent := characters[1].(map[string]any)["characterId"].(string)
	s := turn.location.Scope
	var absentInSnapshot bool
	var projected, outside, absentCount int
	err := f.author.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM dreamecho_world.committed_experience_snapshots snap JOIN dreamecho_world.committed_experience_observations ob USING(tenant_id,principal_id,region,instance_id,branch_id,world_revision) WHERE ob.tenant_id=$1 AND ob.principal_id=$2 AND ob.region=$3 AND ob.instance_id=$4 AND ob.branch_id=$5 AND ob.turn_id=$6 AND ob.run_id=$7 AND $8=ANY(snap.present_character_ids)), (SELECT count(*) FROM dreamecho_memory.committed_experience_memories m JOIN dreamecho_world.committed_experience_observations ob USING(tenant_id,principal_id,region,instance_id,branch_id,observation_id) WHERE ob.tenant_id=$1 AND ob.principal_id=$2 AND ob.region=$3 AND ob.instance_id=$4 AND ob.branch_id=$5 AND ob.turn_id=$6 AND ob.run_id=$7), (SELECT count(*) FROM dreamecho_memory.committed_experience_memories m JOIN dreamecho_world.committed_experience_observations ob USING(tenant_id,principal_id,region,instance_id,branch_id,observation_id) JOIN dreamecho_world.committed_experience_snapshots snap USING(tenant_id,principal_id,region,instance_id,branch_id,world_revision) WHERE ob.tenant_id=$1 AND ob.principal_id=$2 AND ob.region=$3 AND ob.instance_id=$4 AND ob.branch_id=$5 AND ob.turn_id=$6 AND ob.run_id=$7 AND NOT (m.observer_id=ANY(snap.present_character_ids))), (SELECT count(*) FROM dreamecho_memory.committed_experience_memories WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND observer_id=$8)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID, absent).Scan(&absentInSnapshot, &projected, &outside, &absentCount)
	if err != nil || absentInSnapshot || projected == 0 || outside != 0 || absentCount != 0 {
		t.Fatal("published L3 escaped historical present audience", absentInSnapshot, projected, outside, absentCount, err)
	}
}
