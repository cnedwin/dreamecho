//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sync/atomic"
	"testing"

	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
)

func TestMobileApprovedPresentationAfterLearningActualPostgres(t *testing.T) {
	approvedPublicWorldFlow(t, func(t *testing.T, f *privatePlaytestHTTPFixture, entry map[string]any) {
		instance := entry["receipt"].(map[string]any)["instance"].(map[string]any)
		instanceID, branchID := instance["instanceId"].(string), instance["rootBranchId"].(string)
		path := "/api/dreamecho/v1/timeline-branches/" + branchID + "/memory-learning-settings"
		settings := privatePlaytestHTTPValue(t, f.player.call("GET", path+"?instanceId="+url.QueryEscape(instanceID), "", ""), 200)
		if settings["learningEnabled"] != true {
			body := map[string]any{"instanceId": instanceID, "learningEnabled": true, "expectedGovernanceRevision": settings["governanceRevision"]}
			privatePlaytestHTTPValue(t, f.player.call("POST", path, string(privatePlaytestJSON(t, body)), "mobile_presentation_learning_enable_01"), 201)
		}
		turn := prepareApprovedPublishedPlayerText(t, f, entry)
		run := runApprovedRehearsalPlayerText(t, turn)
		scope, id := turn.location.Scope, turn.location.Identity
		var launch map[string]any
		if json.Unmarshal(f.launchBody(t), &launch) != nil {
			t.Fatal("capabilities")
		}
		read := func() (map[string]any, map[string]any, error) {
			w := f.player.call("GET", "/api/dreamecho/v1/runs/"+id.RunID, "", "")
			if w.Code != 200 {
				return nil, nil, fmt.Errorf("run HTTP %d", w.Code)
			}
			var r map[string]any
			if json.Unmarshal(w.Body.Bytes(), &r) != nil {
				return nil, nil, fmt.Errorf("run JSON invalid")
			}
			p := f.player.call("POST", "/api/dreamecho/v1/presentation-read-queries", string(privatePlaytestJSON(t, map[string]any{"runId": id.RunID, "clientCapabilities": launch["clientCapabilities"]})), "")
			if p.Code != 200 {
				return r, nil, fmt.Errorf("presentation HTTP %d", p.Code)
			}
			var v map[string]any
			if json.Unmarshal(p.Body.Bytes(), &v) != nil {
				return r, nil, fmt.Errorf("presentation JSON invalid")
			}
			return r, v, nil
		}
		metadata := func() string {
			var raw string
			err := f.author.pool.QueryRow(context.Background(), `WITH RECURSIVE m AS (SELECT actual_manifest FROM dreamecho_memory.manifests WHERE (tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)=($1,$2,$3,$4,$5,$6,$7) AND sealed), refs AS (SELECT x->>'sourceId' AS id,x->>'sourceRevision' AS rev,x#>>'{governanceRevision,permissionRevision}' AS perm FROM m CROSS JOIN LATERAL jsonb_array_elements(actual_manifest->'sources') x), ancestors(root,id) AS (SELECT id,id FROM refs UNION SELECT a.root,d.parent_source_id::text FROM ancestors a JOIN dreamecho_memory.dependencies d ON d.child_source_id=a.id AND (d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=($1,$2,$3,$4,$5)) SELECT jsonb_build_object('refs',coalesce((SELECT jsonb_agg(jsonb_build_object('sourceId',id,'sourceRevision',rev,'permissionRevision',perm) ORDER BY id) FROM refs),'[]'::jsonb),'permissionChanges',coalesce((SELECT jsonb_agg(jsonb_build_object('sourceId',c.source_id,'sequence',c.sequence) ORDER BY c.source_id,c.sequence) FROM dreamecho_memory.source_changes c WHERE (c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=($1,$2,$3,$4,$5) AND c.change_kind='PERMISSION' AND c.source_id IN(SELECT id FROM ancestors)),'[]'::jsonb))::text`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, id.TurnID, id.RunID).Scan(&raw)
			if err != nil {
				return "metadata read failed: " + err.Error()
			}
			return raw
		}
		beforeMeta := metadata()
		before, initial, err := read()
		if err != nil {
			t.Fatalf("before learning read: %v metadata=%s", err, beforeMeta)
		}
		result, ok := before["result"].(map[string]any)
		if !ok || result["bodyAvailability"] != "available" || initial["kind"] != "ready" {
			t.Fatalf("before learning unavailable metadata=%s", beforeMeta)
		}
		plan, ok := initial["plan"].(map[string]any)
		if !ok || plan["runId"] != id.RunID || plan["turnId"] != id.TurnID || plan["planId"] != result["presentationPlanId"] {
			t.Fatal("initial plan identity mismatch")
		}
		var jobID string
		err = f.author.pool.QueryRow(context.Background(), `SELECT job_id FROM dreamecho_memory.learning_jobs WHERE (tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)=($1,$2,$3,$4,$5,$6,$7) AND state='PENDING'`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, id.TurnID, id.RunID).Scan(&jobID)
		if err != nil {
			t.Fatal("original pending learning job missing", err)
		}
		learner, err := core.NewMemoryLearningWorker(core.MemoryLearningWorkerConfig{ExecutionWorker: run.worker, Discovery: memoryDB.NewLearningDiscovery(run.discovery), ProjectExperience: func(ctx context.Context, v core.Scope, q memory.LearningJob) (int, bool, error) {
			r, e := f.author.config.Memory.ProjectCommittedExperienceBatch(ctx, memory.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}, q.Command.Experiences, q.NextExperience, 4)
			return r.Next, r.CursorComplete, e
		}})
		if err != nil {
			t.Fatal(err)
		}
		locators, err := learner.Discover(context.Background(), 8)
		if err != nil {
			t.Fatal(err)
		}
		var locator memory.LearningJobLocator
		for _, v := range locators {
			if v.JobID == jobID {
				locator = v
				break
			}
		}
		if locator.JobID == "" {
			t.Fatal("original learning job not discovered")
		}
		complete := false
		for n := 0; n < 10; n++ {
			r, e := learner.Process(context.Background(), locator)
			if e != nil {
				t.Fatal("actual learning", e)
			}
			if r.Job.State == "COMPLETE" {
				complete = true
				break
			}
		}
		if !complete {
			t.Fatal("actual learning did not complete")
		}
		after, view, err := read()
		afterMeta := metadata()
		if err != nil {
			t.Fatalf("after learning read: %v before=%s after=%s", err, beforeMeta, afterMeta)
		}
		ar, ok := after["result"].(map[string]any)
		if !ok || ar["bodyAvailability"] != "available" || view["kind"] != "ready" {
			t.Fatalf("after learning unavailable before=%s after=%s", beforeMeta, afterMeta)
		}
		got, ok := view["plan"].(map[string]any)
		if !ok || got["runId"] != id.RunID || got["turnId"] != id.TurnID || got["planId"] != result["presentationPlanId"] || ar["presentationPlanId"] != result["presentationPlanId"] {
			t.Fatalf("after learning original plan identity mismatch before=%s after=%s", beforeMeta, afterMeta)
		}
	})
}

// The persona fixture performs three real 2048-token local-provider turns and
// completes the actual private L4 learning job before invoking this callback.
func TestMobilePersonaPresentationAfterLearningActualPostgres(t *testing.T) {
	privatePersonaLearningFlow(t, 3, func(t *testing.T, a *authoredChoiceHTTP, actor string, inputSources []string, snapshot func() string, calls *atomic.Int64) {
		if len(inputSources) != 3 {
			t.Fatal("three actual input origins required")
		}
		s := a.scope
		var turnID, runID, privateSource string
		err := a.f.author.pool.QueryRow(context.Background(), `SELECT p.turn_id,p.run_id,p.source_id FROM dreamecho_memory.private_persona_stages p JOIN dreamecho_world.committed_experience_observations o USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,observer_id) WHERE (p.tenant_id,p.principal_id,p.region,p.instance_id,p.branch_id,p.observer_id)=($1,$2,$3,$4,$5,$6) AND p.state='COMMITTED' AND o.source_id=$7 AND o.experience_kind='player_input'`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, actor, inputSources[2]).Scan(&turnID, &runID, &privateSource)
		if err != nil || privateSource == "" {
			t.Fatal("latest actual persona stage identity", err)
		}
		before := snapshot()
		callCount := calls.Load()
		run := a.f.player.call("GET", "/api/dreamecho/v1/runs/"+runID, "", "")
		if run.Code != 200 {
			t.Fatalf("persona original run HTTP %d turn=%s run=%s source=%s", run.Code, turnID, runID, privateSource)
		}
		var state map[string]any
		if json.Unmarshal(run.Body.Bytes(), &state) != nil {
			t.Fatal("persona run invalid JSON")
		}
		result, ok := state["result"].(map[string]any)
		if !ok || state["businessOutcome"] != "committed" || result["bodyAvailability"] != "available" {
			t.Fatalf("persona original body unavailable status=%v availability=%v turn=%s run=%s source=%s", state["status"], result["bodyAvailability"], turnID, runID, privateSource)
		}
		w := a.f.player.call("POST", "/api/dreamecho/v1/presentation-read-queries", string(privatePlaytestJSON(t, map[string]any{"runId": runID, "clientCapabilities": a.request["clientCapabilities"]})), "")
		if w.Code != 200 {
			t.Fatalf("persona presentation HTTP %d run=%s", w.Code, runID)
		}
		var view map[string]any
		if json.Unmarshal(w.Body.Bytes(), &view) != nil {
			t.Fatal("persona presentation invalid JSON")
		}
		plan, ok := view["plan"].(map[string]any)
		if view["kind"] != "ready" || !ok || plan["runId"] != runID || plan["turnId"] != turnID || plan["planId"] != result["presentationPlanId"] {
			t.Fatalf("persona original presentation unavailable kind=%v reason=%v turn=%s run=%s source=%s", view["kind"], view["reason"], turnID, runID, privateSource)
		}
		if snapshot() != before || calls.Load() != callCount {
			t.Fatal("persona presentation read changed ledger or supplier calls")
		}
	})
}
