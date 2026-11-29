//go:build integration

package postgres_test

import (
	"context"
	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

func privatePersonaLearningOffControl(t *testing.T, a *authoredChoiceHTTP, actor string, inputSources []string, snapshot func() string, firstCalls *atomic.Int64) {
	t.Helper()
	if len(inputSources) != 3 || firstCalls.Load() != 3 {
		t.Fatal("missing original evidence or calls")
	}
	latest := []string{inputSources[len(inputSources)-1]}
	options := approvedPlayerTextOptions{MaxOutputTokens: 2048, PersonaLearningPolicy: "dreamecho.persona_learning.public_evidence_private_output.v1", QuotaLimit: 4, Revision: 3, Label: "private_persona_learning_off_turn_3", VendorFactory: func(t *testing.T) (*httptest.Server, *atomic.Int64) {
		return privatePersonaVendor(t, func() []string { return latest })
	}}
	turn := prepareApprovedRehearsalPlayerTextWithOptions(t, a, options)
	run := runApprovedRehearsalPlayerTextWithOptions(t, turn, options)
	if run.providerCalls.Load() != 1 || firstCalls.Load() != 3 {
		t.Fatal("fourth original must dispatch once")
	}
	var sourceID, stageState, jobID, jobState string
	err := a.f.author.pool.QueryRow(context.Background(), `SELECT s.source_id,s.state,j.job_id,j.state FROM dreamecho_memory.private_persona_stages s JOIN dreamecho_memory.learning_jobs j ON j.tenant_id=s.tenant_id AND j.principal_id=s.principal_id AND j.region=s.region AND j.instance_id=s.instance_id AND j.branch_id=s.branch_id AND j.turn_id=s.turn_id AND j.run_id=s.run_id WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.turn_id=$6 AND s.run_id=$7 AND s.observer_id=$8`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID, actor).Scan(&sourceID, &stageState, &jobID, &jobState)
	if err != nil || sourceID == "" || stageState != "COMMITTED" || jobID == "" || jobState != "PENDING" {
		t.Fatal("fourth stage and pending job", stageState, jobState, err)
	}
	learner, err := core.NewMemoryLearningWorker(core.MemoryLearningWorkerConfig{ExecutionWorker: run.worker, Discovery: memoryDB.NewLearningDiscovery(run.discovery), ProjectExperience: func(ctx context.Context, v core.Scope, q memory.LearningJob) (int, bool, error) {
		result, e := a.f.author.config.Memory.ProjectCommittedExperienceBatch(ctx, memory.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}, q.Command.Experiences, q.NextExperience, 4)
		return result.Next, result.CursorComplete, e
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
		}
	}
	if locator.JobID == "" || locator.TurnID != turn.location.Identity.TurnID || locator.RunID != turn.location.Identity.RunID {
		t.Fatal("fourth worker did not discover original job")
	}
	var originalReceipts int
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, locator.TurnID, locator.RunID).Scan(&originalReceipts)
	if err != nil || originalReceipts != 0 {
		t.Fatal("pending job already learned", originalReceipts, err)
	}
	path := "/api/dreamecho/v1/timeline-branches/" + a.scope.BranchID + "/memory-learning-settings"
	settings := privatePlaytestHTTPValue(t, a.f.player.call("GET", path+"?instanceId="+url.QueryEscape(a.scope.InstanceID), "", ""), 200)
	if settings["learningEnabled"] != true {
		t.Fatal("learning not enabled")
	}
	before := snapshot()
	body := map[string]any{"instanceId": a.scope.InstanceID, "learningEnabled": false, "expectedGovernanceRevision": settings["governanceRevision"]}
	privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(privatePlaytestJSON(t, body)), "private_persona_learning_disable_01"), 201)
	result, err := learner.Process(context.Background(), locator)
	if err != nil || result.Job.State != "SKIPPED" || result.Job.Reason != "learning_disabled" {
		t.Fatal("disabled job", result.Disposition, result.Job.State, result.Job.Reason, err)
	}
	replay, err := learner.Process(context.Background(), locator)
	if err != nil || replay.Disposition != "terminal" || replay.Job.State != "SKIPPED" || replay.Job.Reason != "learning_disabled" || snapshot() != before || firstCalls.Load() != 3 || run.providerCalls.Load() != 1 {
		t.Fatal("disabled replay changed original", replay.Disposition, err)
	}
	settings = privatePlaytestHTTPValue(t, a.f.player.call("GET", path+"?instanceId="+url.QueryEscape(a.scope.InstanceID), "", ""), 200)
	if settings["learningEnabled"] != false {
		t.Fatal("disable not persisted")
	}
	body = map[string]any{"instanceId": a.scope.InstanceID, "learningEnabled": true, "expectedGovernanceRevision": settings["governanceRevision"]}
	privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(privatePlaytestJSON(t, body)), "private_persona_learning_reenable_01"), 201)
	replay, err = learner.Process(context.Background(), locator)
	if err != nil || replay.Disposition != "terminal" || replay.Job.State != "SKIPPED" || replay.Job.Reason != "learning_disabled" || snapshot() != before || firstCalls.Load() != 3 || run.providerCalls.Load() != 1 {
		t.Fatal("re-enable revived skipped job", replay.Disposition, err)
	}
	var receipts, l4, l5, account int
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7),(SELECT count(*) FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L4'),(SELECT count(*) FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L5'),(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, locator.TurnID, locator.RunID).Scan(&receipts, &l4, &l5, &account)
	if err != nil || receipts != 0 || l4 != 1 || l5 != 0 || account != 0 {
		t.Fatal("skipped job learned or changed records", receipts, l4, l5, account, err)
	}
}
func TestPrivatePersonaLearningOffActualPostgres(t *testing.T) {
	privatePersonaLearningFlow(t, 4, privatePersonaLearningOffControl)
}
func TestPrivatePersonaAcceptanceActualPostgres(t *testing.T) {
	t.Run("forget", TestPrivatePersonaLearningActualPostgres)
	t.Run("learning_off", TestPrivatePersonaLearningOffActualPostgres)
}
