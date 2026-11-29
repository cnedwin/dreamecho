//go:build integration

package postgres_test

import (
	"context"
	memorydb "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// The fixture first commits a real governed World turn through the existing
// local test Runtime. Only the inference threshold is explicitly reduced for
// this fixture; production DefaultLearningPolicy is unchanged. No fake World
// certificate, turn, run, receipt, source commitment or TOLD row is inserted.
func storyCommandLearnedTarget(t *testing.T, layer string, paused ...bool) (*authoredChoiceHTTP, *memory.Service, map[string]any) {
	t.Helper()
	a := newRecentV5HTTP(t)
	service := memory.NewService(memorydb.NewRepository(a.f.validator))
	_, e := a.f.bootstrap.Within(context.Background(), recentScoped(a, ""), func(ctx context.Context) error {
		setting, e := service.ReadLearningSettings(ctx, recentMemoryScope(a))
		if e != nil {
			return e
		}
		fp, e := wire.CanonicalHash([]byte(`"enable automatic learning for fixture"`))
		if e != nil {
			return e
		}
		_, e = service.SetLearningSettings(ctx, recentMemoryScope(a), memory.LearningSettingsCommand{OperationID: a.f.author.id("operation", "story-command-enable"), IdempotencyKey: "story_command_enable_fixture_01", RequestFingerprint: fp, LearningEnabled: true, ExpectedGovernanceRevision: setting.GovernanceRevision})
		return e
	})
	if e != nil {
		t.Fatal("explicit learning consent", e)
	}
	turn := recentV5Turn(t, a)
	plan := a.run(t, turn)
	cert := recentCertificate(t, a)
	if cert.TurnID != turn.location.Identity.TurnID || cert.RunID != turn.location.Identity.RunID {
		t.Fatal("committed experience belongs to another turn")
	}
	actor := cert.ObserverID
	_, e = a.f.bootstrap.Within(context.Background(), recentScoped(a, actor), func(ctx context.Context) error {
		result, e := service.ProjectCommittedExperience(ctx, recentMemoryScope(a), actor, cert)
		if e == nil && result.Disposition != "complete" {
			t.Fatalf("actual committed experience projection: %+v", result)
		}
		return e
	})
	if e != nil {
		t.Fatal("project committed experience", e)
	}
	var receipt memory.LearningReceipt
	var sceneID string
	_, e = a.f.bootstrap.Within(context.Background(), recentScoped(a, actor), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var group, source, scene, candidateSource string
		if e := tx.QueryRow(ctx, `SELECT m.group_id,m.source_id,g.scene_id FROM dreamecho_memory.committed_experience_memories m JOIN dreamecho_memory.evidence_groups g USING(tenant_id,principal_id,region,instance_id,branch_id,group_id)JOIN dreamecho_memory.sources s USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.observer_id,m.purpose) =($1,$2,$3,$4,$5,$6,'story_generation')AND s.source_kind='message'ORDER BY m.group_id LIMIT 1`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, actor).Scan(&group, &source, &scene); e != nil {
			return fmt.Errorf("read projected experience group: %w", e)
		}
		if e := tx.QueryRow(ctx, `SELECT s.source_id
			FROM dreamecho_memory.source_commitments sc
			JOIN dreamecho_memory.sources s USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)
			JOIN dreamecho_memory.lineage_plans lp ON
			  (lp.tenant_id,lp.principal_id,lp.region,lp.instance_id,lp.branch_id,lp.turn_id,lp.run_id,lp.candidate_source_id)=
			  (sc.tenant_id,sc.principal_id,sc.region,sc.instance_id,sc.branch_id,sc.turn_id,sc.run_id,sc.source_id)
			WHERE (sc.tenant_id,sc.principal_id,sc.region,sc.instance_id,sc.branch_id,sc.turn_id,sc.run_id)=($1,$2,$3,$4,$5,$6,$7)
			  AND lp.state='COMMITTED' AND s.source_kind='context'`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&candidateSource); e != nil {
			return fmt.Errorf("read actual committed inference source: %w", e)
		}
		sceneID = scene
		policy := memory.DefaultLearningPolicy()
		policy.MinSemanticSources = 1
		policy.MinRelationshipObservations = 1
		view, facet := "STORY_PERSONA", "current_goal"
		if layer == "L5" {
			view, facet = "CHARACTER_PERSPECTIVE", "relationship_impression"
		}
		var e error
		receipt, e = service.LearnCommitted(ctx, recentMemoryScope(a), memory.LearningCommand{TurnID: turn.location.Identity.TurnID, RunID: turn.location.Identity.RunID, SceneID: scene, CandidateSourceID: candidateSource, RunDeadline: time.Now().UTC().Add(time.Hour), Candidate: memory.LearningCandidate{CandidateID: memory.LearningCandidateID(candidateSource, actor, "story-command-fixture-"+layer), Layer: layer, ObserverID: actor, ViewKind: view, Facet: facet, Purpose: "story_generation", Summary: "A tentative interpretation of the player's conditional disagreement; the original conditions remain evidence.", EvidenceGroupIDs: []string{group}, SourceIDs: []string{source}}}, policy)
		if e != nil {
			return fmt.Errorf("record governed inference: %w", e)
		}
		return nil
	})
	if e != nil || receipt.Disposition != "accepted" {
		t.Fatalf("actual governed inference fixture unavailable: %+v %v", receipt, e)
	}
	if len(paused) > 0 && paused[0] {
		_, e = a.f.bootstrap.Within(context.Background(), recentScoped(a, actor), func(ctx context.Context) error {
			setting, e := service.ReadLearningSettings(ctx, recentMemoryScope(a))
			if e != nil {
				return e
			}
			fp, _ := wire.CanonicalHash([]byte(`"pause automatic learning"`))
			_, e = service.SetLearningSettings(ctx, recentMemoryScope(a), memory.LearningSettingsCommand{OperationID: a.f.author.id("operation", "story-command-pause"), IdempotencyKey: "story_command_pause_fixture_01", RequestFingerprint: fp, LearningEnabled: false, ExpectedGovernanceRevision: setting.GovernanceRevision})
			return e
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	var body map[string]any
	var primary memory.SourceRef
	revision := uint64(plan["worldRevision"].(float64))
	_, e = a.f.bootstrap.Within(context.Background(), recentScoped(a, actor), func(ctx context.Context) error {
		if layer == "L4" {
			snapshot, e := service.ReadStoryProfiles(ctx, recentMemoryScope(a), memory.StoryProfilesQuery{ObserverID: actor, SceneID: sceneID, WorldRevision: revision})
			if e != nil {
				return e
			}
			var value struct {
				Evidence []struct{ Memory map[string]any }
			}
			if json.Unmarshal(snapshot.JSON, &value) != nil {
				return memory.ErrInvalid
			}
			for _, entry := range value.Evidence {
				if entry.Memory["memoryId"] == receipt.MemoryID {
					body = entry.Memory
					break
				}
			}
		}
		page, e := service.ListRecords(ctx, recentMemoryScope(a), memory.RecordPageQuery{ObserverID: actor, Limit: 100})
		if e != nil {
			return e
		}
		for _, raw := range page.Records {
			var candidate map[string]any
			json.Unmarshal(raw, &candidate)
			if candidate["memoryId"] == receipt.MemoryID && body == nil {
				body = candidate
				break
			}
		}
		if body == nil {
			return memory.ErrNotFound
		}
		tx, _ := platform.Session(ctx)
		var primaryID string
		if e = tx.QueryRow(ctx, `SELECT source_id FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND memory_id=$6`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, receipt.MemoryID).Scan(&primaryID); e != nil {
			return e
		}
		primary, e = service.ReadSource(ctx, recentMemoryScope(a), primaryID)
		if e != nil {
			return e
		}
		return e
	})
	// World revision is the actual one committed by the fixture turn.
	if e != nil {
		t.Fatal(e)
	}
	recordHash, e := wire.CanonicalHash(privatePlaytestJSON(t, body))
	if e != nil {
		t.Fatal(e)
	}
	target := map[string]any{"memoryId": receipt.MemoryID, "memoryRevision": body["revision"], "originScope": body["scope"], "recordHash": recordHash, "primarySource": primary, "layer": body["layer"]}
	if layer == "L4" {
		fact := body["fact"].(map[string]any)
		target["factId"] = fact["factId"]
		target["factRevision"] = fact["revision"]
	} else {
		target["relationshipRevision"] = body["relationshipRevision"]
	}
	return a, service, map[string]any{"schemaVersion": "1", "protocol": "dreamecho.story_profile.command.v1", "observerCharacterId": actor, "purpose": "story_generation", "expectedWorldRevision": revision, "target": target}
}

func TestStoryProfileCommandHTTPNewExplicitSourceToldOriginalRecoveryAndNoWorldWalletEffects(t *testing.T) {
	a, service, query := storyCommandLearnedTarget(t, "L4", true)
	path := "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/"
	preview := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-command-target-queries", string(privatePlaytestJSON(t, query)), ""), 200)
	request := map[string]any{}
	for key, v := range query {
		request[key] = v
	}
	request["target"] = preview["target"]
	request["expectedAnnotationRevision"] = preview["annotationRevision"]
	request["action"] = "confirm"
	request["statement"] = "I explicitly confirm that I want to explore this story."
	before := openingMutationCounts(t, a)
	raw := privatePlaytestJSON(t, request)
	first := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-commands", string(raw), "story_profile_explicit_original_01"), 201)
	again := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-commands", string(raw), "story_profile_explicit_original_01"), 201)
	if !reflect.DeepEqual(first, again) || first["resultKind"] != "explicit_story_statement" {
		t.Fatal("original replay repeated or relabeled explicit statement", first, again)
	}
	after := openingMutationCounts(t, a)
	for n := 0; n < 6; n++ {
		if n == 3 {
			if after[n] != before[n]+1 {
				t.Fatal("exactly one actual TOLD acquisition required")
			}
		} else if after[n] != before[n] {
			t.Fatal("story command altered World/turn/run/wallet", before, after)
		}
	}
	if after[6] != before[6]+1 {
		t.Fatal("new statement must have one independent source")
	}
	_, e := a.f.bootstrap.Within(context.Background(), recentScoped(a, query["observerCharacterId"].(string)), func(ctx context.Context) error {
		setting, e := service.ReadLearningSettings(ctx, recentMemoryScope(a))
		if e != nil {
			return e
		}
		if setting.LearningEnabled {
			t.Fatal("explicit expression silently enabled automatic learning")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	var edges int
	if e := a.f.author.pool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_memory.dependencies WHERE instance_id=$1 AND child_source_id=$2`, a.scope.InstanceID, first["statementSource"].(map[string]any)["sourceId"]).Scan(&edges); e != nil || edges != 0 {
		t.Fatal("new explicit expression depends on old inference", edges, e)
	}
	legacyQuery := map[string]any{"schemaVersion": "1", "observerCharacterId": query["observerCharacterId"], "idempotencyKey": "story_profile_explicit_original_01", "requestFingerprint": first["requestFingerprint"]}
	legacy := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"memories/"+first["memoryId"].(string)+"/control-original-queries", string(privatePlaytestJSON(t, legacyQuery)), ""), 200)
	if legacy["kind"] != "not_located" || legacy["resultIsNoncommitProof"] != false {
		t.Fatal("legacy control API relabeled a story command", legacy)
	}
	actor := query["observerCharacterId"].(string)
	targetSource := query["target"].(map[string]any)["primarySource"].(memory.SourceRef)
	_, e = a.f.bootstrap.Within(context.Background(), recentScoped(a, actor), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.source_grants SET valid_until=clock_timestamp()-interval '1 second'WHERE source_id=$1 AND observer_id=$2 AND purpose='story_generation'AND permission='generation.use'`, targetSource.SourceID, actor)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	originalQuery := map[string]any{"schemaVersion": "1", "protocol": "dreamecho.story_profile.command.v1", "observerCharacterId": actor, "targetBindingHash": first["targetBindingHash"], "idempotencyKey": "story_profile_explicit_original_01", "requestFingerprint": first["requestFingerprint"]}
	located := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-command-read-queries", string(privatePlaytestJSON(t, originalQuery)), ""), 200)
	if located["kind"] != "located" || !reflect.DeepEqual(located["receipt"], first) {
		t.Fatal("original-key read depended on revoked old inference", located)
	}
}

func TestStoryProfileRelationshipFeedbackNeverWritesL5BeliefOrNumericRelationship(t *testing.T) {
	a, _, query := storyCommandLearnedTarget(t, "L5")
	path := "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/"
	preview := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-command-target-queries", string(privatePlaytestJSON(t, query)), ""), 200)
	request := map[string]any{}
	for key, v := range query {
		request[key] = v
	}
	request["target"] = preview["target"]
	request["expectedAnnotationRevision"] = preview["annotationRevision"]
	request["action"] = "relationship_feedback"
	request["statement"] = "I disagree with that impression and want you to hear my view."
	before := openingMutationCounts(t, a)
	result := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-commands", string(privatePlaytestJSON(t, request)), "story_profile_feedback_original_01"), 201)
	if result["resultKind"] != "relationship_feedback" || result["factId"] != nil {
		t.Fatal("feedback promoted to chosen belief", result)
	}
	after := openingMutationCounts(t, a)
	for _, n := range []int{0, 1, 2, 4, 5} {
		if before[n] != after[n] {
			t.Fatal("L5 feedback changed World/wallet")
		}
	}
	var layer string
	if e := a.f.author.pool.QueryRow(context.Background(), `SELECT layer FROM dreamecho_memory.records WHERE instance_id=$1 AND memory_id=$2`, a.scope.InstanceID, result["memoryId"]).Scan(&layer); e != nil || layer != "L3" {
		t.Fatal("L5 feedback was not actual L3/TOLD evidence", layer, e)
	}
}
