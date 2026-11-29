//go:build integration

package postgres_test

import (
	"context"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
)

// A new child observation must be admitted by the actual V5 TxB, not a copied
// parent observation or a seeded certificate. Local synthetic sender only.
func TestForkV5NewExperienceActualPostgres(t *testing.T) {
	a := newTwoPublicSceneHTTPWithPolicy(t, recentV5Policy, func(c *core.Config) { c.CommittedExperienceCaptureEnabled = true })
	a.launchWorld(t)
	a.seed(t)
	parent := a.scope.BranchID
	path := "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/timeline-branches"
	request := privatePlaytestJSON(t, map[string]any{"fromBranchId": parent, "forkAtEventSequence": 0, "expectedWorldRevision": 0})
	child := privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(request), "fork_v5_new_experience_01"), 201)["branchId"].(string)
	a.scope.BranchID = child
	option := a.template["options"].([]any)[0].(map[string]any)["optionId"]
	turn := twoSceneTurnWithPolicy(t, a, recentV5Policy, map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": option}, 0, "fork_v5_new_observation_01")
	a.run(t, turn)
	var observations, admissions, parentEvents int
	err := a.f.author.pool.QueryRow(context.Background(), `SELECT
 (SELECT count(*) FROM dreamecho_world.committed_experience_observations WHERE instance_id=$1 AND branch_id=$2 AND event_sequence=1),
 (SELECT count(*) FROM dreamecho_memory.recent_session_admissions WHERE instance_id=$1 AND branch_id=$2 AND event_sequence=1),
 (SELECT count(*) FROM dreamecho_world.events WHERE instance_id=$1 AND branch_id=$3)`, a.scope.InstanceID, child, parent).Scan(&observations, &admissions, &parentEvents)
	if err != nil || observations == 0 || admissions == 0 || parentEvents != 0 {
		t.Fatalf("actual child observation/admission missing or parent changed: %d %d %d %v", observations, admissions, parentEvents, err)
	}
	before := branchForkFinancialRows(t, a)
	a.run(t, turn)
	if after := branchForkFinancialRows(t, a); after != before {
		t.Fatal("original child replay created new financial/dispatch/World work", before, after)
	}
	var afterAdmissions, afterObservations int
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT
	 (SELECT count(*) FROM dreamecho_memory.recent_session_admissions WHERE instance_id=$1 AND branch_id=$2),
	 (SELECT count(*) FROM dreamecho_world.committed_experience_observations WHERE instance_id=$1 AND branch_id=$2)`, a.scope.InstanceID, child).Scan(&afterAdmissions, &afterObservations)
	if err != nil || afterAdmissions != admissions || afterObservations != observations {
		t.Fatalf("original replay fabricated learning or observations: %d %d %v", afterAdmissions, afterObservations, err)
	}
}
