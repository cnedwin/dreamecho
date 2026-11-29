//go:build integration

package postgres_test

import (
	"context"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
)

func relationshipForgetControl(t *testing.T, a *authoredChoiceHTTP, actor string, _ []string, learner *core.MemoryLearningWorker, locator memory.LearningJobLocator, memoryID, sourceID string, snapshot func() string, readMemory func(string) bool, readSource func(string) bool) {
	t.Helper()
	q := url.Values{"instanceId": {a.scope.InstanceID}, "branchId": {a.scope.BranchID}, "observerCharacterId": {actor}, "limit": {"100"}}
	page := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/memory-records?"+q.Encode(), "", ""), 200)
	var revision any
	for _, v := range page["records"].([]any) {
		item := v.(map[string]any)
		if item["memoryId"] == memoryID {
			revision = item["revision"]
		}
	}
	if revision == nil || !readSource(actor) || !readMemory(actor) {
		t.Fatal("learned conclusion missing before forget")
	}
	var purpose string
	err := a.f.author.pool.QueryRow(context.Background(), `SELECT purpose FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND memory_id=$6 AND disposition='accepted'`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, memoryID).Scan(&purpose)
	if err != nil {
		t.Fatal("accepted conclusion purpose", err)
	}
	base := "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/memories/" + memoryID + "/controls"
	request := map[string]any{"schemaVersion": "1", "observerCharacterId": actor, "purpose": purpose, "kind": "forget", "expectedRevision": revision, "erasure": map[string]any{"selection": map[string]any{"kind": "sources", "sourceIds": []string{sourceID}}, "includeDerivedAssets": true}}
	receipt := privatePlaytestHTTPValue(t, a.f.player.call("POST", base, string(privatePlaytestJSON(t, request)), "relationship_forget_control_01"), 201)
	if receipt["erasedSourceId"] != sourceID {
		t.Fatal("wrong forgotten source", receipt)
	}
	var suppressions, barriers int
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.profile_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND observer_id=$6 AND source_id=$7 AND active`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, actor, sourceID).Scan(&suppressions)
	if err == nil {
		err = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.profile_conclusion_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND observer_id=$6 AND layer='L5'`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, actor).Scan(&barriers)
	}
	if err != nil || suppressions == 0 || barriers == 0 || readSource(actor) || readMemory(actor) {
		t.Fatal("forget did not suppress L5 source and conclusion", suppressions, err)
	}
	before := snapshot()
	replay, err := learner.Process(context.Background(), locator)
	if err != nil || replay.Disposition != "terminal" || replay.Job.State != "COMPLETE" || readSource(actor) || readMemory(actor) || snapshot() != before {
		t.Fatal("completed replay after forget", replay.Disposition, err)
	}
}

func relationshipLearningOffControl(t *testing.T, a *authoredChoiceHTTP, _ string, inputSources []string, learner *core.MemoryLearningWorker, _ memory.LearningJobLocator, _, _ string, snapshot func() string, _ func(string) bool, _ func(string) bool) {
	t.Helper()
	if len(inputSources) == 0 {
		t.Fatal("missing committed evidence for the pending candidate")
	}
	// This control case needs a real pending candidate, not all accumulated
	// history. Context compilation may exclude whole older evidence groups.
	sources := append([]string(nil), inputSources[len(inputSources)-1:]...)
	options := approvedPlayerTextOptions{MaxOutputTokens: 2048, RelationshipLearningPolicy: "dreamecho.relationship_learning.public_evidence.v1", QuotaLimit: 4, Revision: 3, Label: "relationship_learning_off_turn_3", VendorFactory: func(t *testing.T) (*httptest.Server, *atomic.Int64) { return relationshipVendor(t, sources) }}
	turn := prepareApprovedRehearsalPlayerTextWithOptions(t, a, options)
	run := runApprovedRehearsalPlayerTextWithOptions(t, turn, options)
	if run.providerCalls.Load() != 1 {
		t.Fatal("fourth turn did not execute exactly once")
	}
	var jobID, state string
	err := a.f.author.pool.QueryRow(context.Background(), `SELECT job_id,state FROM dreamecho_memory.learning_jobs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&jobID, &state)
	if err != nil || state != "PENDING" {
		t.Fatal("fourth original job not pending", state, err)
	}
	locators, err := learner.Discover(context.Background(), 8)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range locators {
		if v.JobID == jobID {
			t.Fatal("third-turn service discovered the fourth-turn service's job")
		}
	}
	// Each original turn has its own synthetic service assignment. Use the
	// fourth turn's actual authenticated discovery/worker, never widen ACLs.
	learner, err = core.NewMemoryLearningWorker(core.MemoryLearningWorkerConfig{ExecutionWorker: run.worker, Discovery: memoryDB.NewLearningDiscovery(run.discovery)})
	if err != nil {
		t.Fatal("fourth original learning worker", err)
	}
	locators, err = learner.Discover(context.Background(), 8)
	if err != nil {
		t.Fatal(err)
	}
	var locator memory.LearningJobLocator
	for _, v := range locators {
		if v.JobID == jobID {
			locator = v
		}
	}
	if locator.JobID == "" {
		t.Fatal("pending original job not discovered")
	}
	path := "/api/dreamecho/v1/timeline-branches/" + a.scope.BranchID + "/memory-learning-settings"
	settings := privatePlaytestHTTPValue(t, a.f.player.call("GET", path+"?instanceId="+url.QueryEscape(a.scope.InstanceID), "", ""), 200)
	if settings["learningEnabled"] != true {
		t.Fatal("learning not enabled before control")
	}
	body := map[string]any{"instanceId": a.scope.InstanceID, "learningEnabled": false, "expectedGovernanceRevision": settings["governanceRevision"]}
	privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(privatePlaytestJSON(t, body)), "relationship_learning_disable_01"), 201)
	before := snapshot()
	result, err := learner.Process(context.Background(), locator)
	if err != nil || result.Job.State != "SKIPPED" || result.Job.Reason != "learning_disabled" {
		t.Fatal("disabled pending job", result.Disposition, result.Job.State, result.Job.Reason, err)
	}
	replay, err := learner.Process(context.Background(), locator)
	if err != nil || replay.Disposition != "terminal" || replay.Job.State != "SKIPPED" || snapshot() != before || run.providerCalls.Load() != 1 {
		t.Fatal("disabled replay altered originals", replay.Disposition, err)
	}
	// A later opt-in applies to future turns. It must not rewind this original
	// terminal job or make its old candidate learnable again.
	settings = privatePlaytestHTTPValue(t, a.f.player.call("GET", path+"?instanceId="+url.QueryEscape(a.scope.InstanceID), "", ""), 200)
	if settings["learningEnabled"] != false {
		t.Fatal("learning disable did not persist")
	}
	body = map[string]any{"instanceId": a.scope.InstanceID, "learningEnabled": true, "expectedGovernanceRevision": settings["governanceRevision"]}
	privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(privatePlaytestJSON(t, body)), "relationship_learning_enable_02"), 201)
	replay, err = learner.Process(context.Background(), locator)
	if err != nil || replay.Disposition != "terminal" || replay.Job.State != "SKIPPED" || replay.Job.Reason != "learning_disabled" || snapshot() != before || run.providerCalls.Load() != 1 {
		t.Fatal("re-enable revived an original skipped job", replay.Disposition, err)
	}
}

func TestRelationshipLearningForgetActualPostgres(t *testing.T) {
	approvedRelationshipLearningFlow(t, 3, relationshipForgetControl)
}

func TestRelationshipLearningOffActualPostgres(t *testing.T) {
	approvedRelationshipLearningFlow(t, 4, relationshipLearningOffControl)
}

func TestRelationshipLearningControlsActualPostgres(t *testing.T) {
	t.Run("forget", TestRelationshipLearningForgetActualPostgres)
	t.Run("learning_off", TestRelationshipLearningOffActualPostgres)
}
