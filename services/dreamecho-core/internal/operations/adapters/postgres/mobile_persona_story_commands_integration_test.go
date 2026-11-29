//go:build integration

package postgres_test

import (
	"context"
	"net/url"
	"reflect"
	"sync/atomic"
	"testing"

	"dreamecho.local/core/platform/wire"
)

func TestMobileStoryProfileCommandAcceptanceActualPostgres(t *testing.T) {
	t.Run("actual_generated_persona_http_correction_forget", TestMobilePersonaStoryCorrectionAndForgetActualPostgres)
	t.Run("deferred_observer_and_late_revocation", TestStoryProfileDeferredCloseObserverAndLateRevocationActualPostgres)
}

func TestMobilePersonaStoryCorrectionAndForgetActualPostgres(t *testing.T) {
	privatePersonaLearningFlow(t, 3, func(t *testing.T, a *authoredChoiceHTTP, actor string, _ []string, snapshot func() string, calls *atomic.Int64) {
		s := a.scope
		var memoryID, sourceID string
		var worldRevision uint64
		err := a.f.author.pool.QueryRow(context.Background(), `SELECT m.memory_id,m.source_id,b.revision FROM dreamecho_memory.records m JOIN dreamecho_world.branches b USING(tenant_id,principal_id,region,instance_id,branch_id) WHERE (m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.observer_id)=($1,$2,$3,$4,$5,$6) AND m.layer='L4' AND m.lifecycle='ACTIVE'`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, actor).Scan(&memoryID, &sourceID, &worldRevision)
		if err != nil {
			t.Fatal("actual L4 target", err)
		}
		q := url.Values{"instanceId": {s.InstanceID}, "branchId": {s.BranchID}, "observerCharacterId": {actor}, "limit": {"100"}}
		page := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/memory-records?"+q.Encode(), "", ""), 200)
		var generic map[string]any
		for _, item := range page["records"].([]any) {
			m := item.(map[string]any)
			if m["memoryId"] == memoryID {
				generic = m
				break
			}
		}
		if generic == nil {
			t.Fatal("actual L4 not readable")
		}
		path := "/api/dreamecho/v1/world-instances/" + s.InstanceID + "/branches/" + s.BranchID + "/"
		profiles := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-queries", string(privatePlaytestJSON(t, map[string]any{"protocol": "dreamecho.story_profiles.v1", "observerCharacterId": actor})), ""), 200)
		if profiles["kind"] != "ready" {
			t.Fatal("actual story profiles unavailable")
		}
		actualSnapshot := profiles["snapshot"].(map[string]any)
		if actualSnapshot["worldRevision"] != float64(worldRevision) {
			t.Fatal("story profile world revision differs")
		}
		var body map[string]any
		var snapshotPrimary string
		for _, item := range actualSnapshot["evidence"].([]any) {
			evidence := item.(map[string]any)
			m := evidence["memory"].(map[string]any)
			if m["memoryId"] == memoryID {
				body = m
				snapshotPrimary, _ = evidence["primarySourceId"].(string)
				break
			}
		}
		if body == nil || snapshotPrimary != sourceID {
			t.Fatal("story profile target or primary source differs")
		}
		var primary map[string]any
		for _, item := range body["sourceManifest"].(map[string]any)["sources"].([]any) {
			ref := item.(map[string]any)
			if ref["sourceId"] == snapshotPrimary {
				primary = ref
				break
			}
		}
		if primary == nil {
			t.Fatal("story profile primary source absent")
		}
		recordHash, err := wire.CanonicalHash(privatePlaytestJSON(t, body))
		if err != nil {
			t.Fatal(err)
		}
		fact := body["fact"].(map[string]any)
		purpose, ok := fact["purpose"].(string)
		if !ok || (purpose != "story_generation" && purpose != "character_response") {
			t.Fatal("invalid actual target purpose")
		}
		target := map[string]any{"memoryId": memoryID, "memoryRevision": body["revision"], "originScope": body["scope"], "recordHash": recordHash, "primarySource": primary, "layer": body["layer"], "factId": fact["factId"], "factRevision": fact["revision"]}
		query := map[string]any{"schemaVersion": "1", "protocol": "dreamecho.story_profile.command.v1", "observerCharacterId": actor, "purpose": purpose, "expectedWorldRevision": worldRevision, "target": target}
		before, count := snapshot(), calls.Load()
		genericHash, err := wire.CanonicalHash(privatePlaytestJSON(t, generic))
		if err != nil {
			t.Fatal(err)
		}
		if genericHash != recordHash {
			wrongTarget := map[string]any{}
			for key, value := range target {
				wrongTarget[key] = value
			}
			wrongTarget["recordHash"] = genericHash
			wrongQuery := map[string]any{}
			for key, value := range query {
				wrongQuery[key] = value
			}
			wrongQuery["target"] = wrongTarget
			wrong := a.f.player.call("POST", path+"story-profile-command-target-queries", string(privatePlaytestJSON(t, wrongQuery)), "")
			if wrong.Code != 409 {
				t.Fatalf("foreign projection expected conflict, got %d", wrong.Code)
			}
		}
		preview := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-command-target-queries", string(privatePlaytestJSON(t, query)), ""), 200)
		request := map[string]any{}
		for key, v := range query {
			request[key] = v
		}
		request["target"] = preview["target"]
		request["expectedAnnotationRevision"] = preview["annotationRevision"]
		request["action"] = "correct"
		request["statement"] = "In this story I want to explore the library, not the observatory."
		key := "mobile_persona_story_correction_01"
		raw := privatePlaytestJSON(t, request)
		receipt := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-commands", string(raw), key), 201)
		original := map[string]any{"schemaVersion": "1", "protocol": "dreamecho.story_profile.command.v1", "observerCharacterId": actor, "targetBindingHash": receipt["targetBindingHash"], "idempotencyKey": key, "requestFingerprint": receipt["requestFingerprint"]}
		found := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-command-read-queries", string(privatePlaytestJSON(t, original)), ""), 200)
		if receipt["resultKind"] != "explicit_story_statement" || found["kind"] != "located" || !reflect.DeepEqual(found["receipt"], receipt) {
			t.Fatal("actual original correction recovery mismatch")
		}
		replay := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-commands", string(raw), key), 201)
		if !reflect.DeepEqual(replay, receipt) {
			t.Fatal("correction replay changed original")
		}
		forget := map[string]any{"schemaVersion": "1", "observerCharacterId": actor, "purpose": purpose, "kind": "forget", "expectedRevision": body["revision"], "erasure": map[string]any{"selection": map[string]any{"kind": "sources", "sourceIds": []string{sourceID}}, "includeDerivedAssets": true}}
		erased := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"memories/"+memoryID+"/controls", string(privatePlaytestJSON(t, forget)), "mobile_persona_forget_original_01"), 201)
		if erased["erasedSourceId"] != sourceID {
			t.Fatal("forget did not bind original L4 source")
		}
		after := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/memory-records?"+q.Encode(), "", ""), 200)
		for _, item := range after["records"].([]any) {
			if item.(map[string]any)["memoryId"] == memoryID {
				t.Fatal("forgotten original L4 still readable")
			}
		}
		if calls.Load() != count || snapshot() != before {
			t.Fatal("memory commands changed financial or dispatch state")
		}
	})
}
