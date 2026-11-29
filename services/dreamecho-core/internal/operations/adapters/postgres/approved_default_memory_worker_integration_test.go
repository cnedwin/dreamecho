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
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
)

// Exercises the same committed-experience worker and scheduler installation as
// cmd/api, against real scoped HTTP admission and one local synthetic provider.
func TestApprovedDefaultMemoryWorkerActualPostgres(t *testing.T) {
	f := newPrivatePlaytestHTTPWithPublicConfig(t, func(c *core.Config) {
		c.CommittedExperienceCaptureEnabled = true
		c.PresentationCompiler = presentation.NewCompiler(loadHTTPValidator(t), presentation.Config{DevelopmentFixture: true, ContentVersion: digest("forbidden-global-starter-version"), TextPolicy: textFixtureApproval{}})
	}, func(c *core.PublicCoreConfig) { configurePlayerRetailTurnHTTP(t, c) })
	var author map[string]any
	if json.Unmarshal(f.draftBody, &author) != nil {
		t.Fatal("V5 source fixture")
	}
	definition := author["definition"].(map[string]any)
	actors := definition["characters"].([]any)
	actorID := actors[0].(map[string]any)["characterId"].(string)
	definition["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{actorID}
	definition["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "A public place.", "playerIdentity": "A visitor.", "rules": "Do not infer real account facts.", "opening": map[string]any{"narration": "At the beginning.", "lines": []any{}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	f.draftBody = privatePlaytestJSON(t, author)
	draft := f.draft(t)
	grant := f.grant(t, draft, "approved_memory_grant_01")
	var request map[string]any
	if json.Unmarshal(f.launchBody(t), &request) != nil {
		t.Fatal("V5 client capabilities")
	}
	caps := request["clientCapabilities"].(map[string]any)
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy, recentV5Policy}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	a := &authoredChoiceHTTP{f: f, draft: draft, grant: grant, request: request}
	a.launchWorld(t)
	a.seed(t)
	settingsPath := "/api/dreamecho/v1/timeline-branches/" + a.scope.BranchID + "/memory-learning-settings"
	settings := privatePlaytestHTTPValue(t, f.player.call("GET", settingsPath+"?instanceId="+url.QueryEscape(a.scope.InstanceID), "", ""), 200)
	if settings["learningEnabled"] != true {
		body := map[string]any{"instanceId": a.scope.InstanceID, "learningEnabled": true, "expectedGovernanceRevision": settings["governanceRevision"]}
		privatePlaytestHTTPValue(t, f.player.call("POST", settingsPath, string(privatePlaytestJSON(t, body)), "approved_memory_enable_01"), 201)
	}
	turn := prepareApprovedRehearsalPlayerText(t, a)
	run := runApprovedRehearsalPlayerText(t, turn)
	var state, jobID string
	err := f.author.pool.QueryRow(context.Background(), `SELECT job_id,state FROM dreamecho_memory.learning_jobs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&jobID, &state)
	if err != nil || state != "PENDING" {
		t.Fatal("actual committed learning job missing", state, err)
	}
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
	if err != nil || len(locators) != 1 || locators[0].JobID != jobID {
		t.Fatal("actual eligible learning job discovery", len(locators), err)
	}
	snapshots := func() string {
		t.Helper()
		var value string
		err := f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1 AND run_id=$2),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.user_settlements x WHERE instance_id=$3),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE instance_id=$3))::text`, turn.location.Identity.TurnID, turn.location.Identity.RunID, a.scope.InstanceID).Scan(&value)
		if err != nil {
			t.Fatal("resource snapshot", err)
		}
		return value
	}
	before, calls := snapshots(), run.providerCalls.Load()
	events := make(chan composition.MemoryLearningSchedulerEvent, 32)
	scheduler, err := composition.NewMemoryLearningScheduler(composition.MemoryLearningSchedulerConfig{Context: context.Background(), Worker: learner, PollInterval: time.Second, Observe: func(e composition.MemoryLearningSchedulerEvent) {
		select {
		case events <- e:
		default:
		}
	}})
	if err != nil {
		t.Fatal("production memory scheduler", err)
	}
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	done := false
	for !done {
		select {
		case event := <-events:
			if event.FailureCode != "" {
				scheduler.Close()
				t.Fatalf("learning scheduler failure %s", event.FailureCode)
			}
			if event.JobID == jobID && (event.Disposition == "COMPLETE" || event.Disposition == "SKIPPED" || event.Disposition == "HELD" || event.Disposition == "dead_letter") {
				if event.Disposition != "COMPLETE" {
					scheduler.Close()
					t.Fatal("learning did not complete", event.Disposition)
				}
				done = true
			}
		case <-deadline.C:
			scheduler.Close()
			t.Fatal("learning scheduler did not finish original job")
		}
	}
	scheduler.Close()
	var obsID, memoryID string
	err = f.author.pool.QueryRow(context.Background(), `SELECT observation_id,memory_id FROM dreamecho_memory.committed_experience_memories WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND observer_id=$6 AND purpose='story_generation' ORDER BY observation_id LIMIT 1`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, actorID).Scan(&obsID, &memoryID)
	if err != nil {
		t.Fatal("worker did not project actual L3 experience", err)
	}
	query := url.Values{"instanceId": {a.scope.InstanceID}, "branchId": {a.scope.BranchID}, "observerCharacterId": {actorID}, "limit": {"100"}}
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
		t.Fatal("actual PLAYER HTTP does not expose projected L3")
	}
	replay, err := learner.Process(context.Background(), locators[0])
	if err != nil || replay.Disposition != "terminal" || replay.Job.State != "COMPLETE" {
		t.Fatal("original job replay was not terminal", replay.Disposition, err)
	}
	if !read() || snapshots() != before || run.providerCalls.Load() != calls {
		t.Fatal("learning/read replay changed model calls or financial state")
	}
}
