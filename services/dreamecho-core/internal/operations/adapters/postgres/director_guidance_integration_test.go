//go:build integration

package postgres_test

import (
	"context"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func newDirectorV5HTTP(t *testing.T, mode string) *authoredChoiceHTTP {
	t.Helper()
	f := newPrivatePlaytestHTTP(t)
	var author map[string]any
	if json.Unmarshal(f.draftBody, &author) != nil {
		t.Fatal("author fixture")
	}
	d := author["definition"].(map[string]any)
	scene := d["scenes"].([]any)[0].(map[string]any)
	sceneID := scene["sceneId"].(string)
	choice := map[string]any{"schemaVersion": "1", "decisionPointId": f.author.id("decisionpoint", "director-manual-choice"), "options": []any{map[string]any{"optionId": f.author.id("option", "director-manual-first"), "label": "A manual source option"}, map[string]any{"optionId": f.author.id("option", "director-manual-second"), "label": "Another manual source option"}}}
	scene["authoredChoices"] = []any{choice}
	requirements := d["compatibilityRequirements"].(map[string]any)
	requirements["requiredCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	d["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "A public source place.", "playerIdentity": "Visitor", "rules": "Source-bound deterministic actions.", "opening": map[string]any{"narration": "", "lines": []any{}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	d["directorConfiguration"] = map[string]any{"schemaVersion": "1", "protocol": "dreamecho.director_method.v1", "method": map[string]any{"methodId": "builtin.public_scene_guidance", "mode": mode, "focus": "decision", "maxSuggestions": 4, "maxDepth": 1, "deadlineMs": 1000, "failurePolicy": "controlled_fallback", "expression": "neutral", "gesture": "none", "intensity": 0}, "prompts": []any{map[string]any{"promptId": f.author.id("record", "director-prompt"), "category": "campaign_prompt", "sceneId": sceneID, "title": "A possible festival", "message": "A festival could become the next story theme."}}}
	d["characters"].([]any)[0].(map[string]any)["casting"] = map[string]any{"schemaVersion": "1", "displayColor": nil, "identity": "PRIVATE_DIRECTOR_IDENTITY", "motivation": "PRIVATE_DIRECTOR_MOTIVE", "relationships": "PRIVATE_DIRECTOR_RELATION", "secret": "PRIVATE_DIRECTOR_SECRET", "knownFactsDeclaration": "PRIVATE_DIRECTOR_KNOWLEDGE", "initialRelationship": map[string]any{"favorability": 0, "summary": "PRIVATE_DIRECTOR_RELATIONSHIP"}}
	f.draftBody = privatePlaytestJSON(t, author)
	draft := f.draft(t)
	grant := f.grant(t, draft, "director_v5_actual_grant_01")
	var request map[string]any
	json.Unmarshal(f.launchBody(t), &request)
	caps := request["clientCapabilities"].(map[string]any)
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy, recentV5Policy}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	a := &authoredChoiceHTTP{f: f, draft: draft, grant: grant, request: request, template: choice}
	a.launchWorld(t)
	return a
}
func directorHTTPRead(t *testing.T, a *authoredChoiceHTTP) map[string]any {
	t.Helper()
	path := "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/director-guidance-queries"
	body := privatePlaytestJSON(t, map[string]any{"protocol": "dreamecho.director_method.v1", "clientCapabilities": a.request["clientCapabilities"]})
	response := a.f.player.call("POST", path, string(body), "")
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cacheable Director guidance")
	}
	value := privatePlaytestHTTPValue(t, response, 200)
	if a.f.validator.Validate("#/$defs/DirectorGuidanceReadResultV1", response.Body.Bytes()) != nil {
		t.Fatal("Director wire contract", response.Body.String())
	}
	return value
}

func TestDirectorGuidanceHTTPPublicSourceZeroProcurementAndManualChoicesRemainAvailable(t *testing.T) {
	a := newDirectorV5HTTP(t, "deterministic_local")
	before := openingMutationCounts(t, a)
	for range 2 {
		result := directorHTTPRead(t, a)
		if result["kind"] != "ready" {
			t.Fatal("configured public method unavailable", result)
		}
		raw := string(privatePlaytestJSON(t, result))
		if strings.Contains(raw, "PRIVATE_DIRECTOR_") {
			t.Fatal("private casting entered public Director")
		}
		plan := result["plan"].(map[string]any)
		input := plan["publicInput"].(map[string]any)
		if input["budget"].(map[string]any)["providerCalls"] != float64(0) || len(input["availableIntents"].([]any)) != 2 {
			t.Fatal("current source/manual actions missing or provider budget fabricated", input)
		}
		manifest := input["sourceManifest"].(map[string]any)
		if len(manifest["sources"].([]any)) != 1 {
			t.Fatal("actor-private context closure entered director source", manifest)
		}
	}
	gameplay := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/gameplay", "", ""), 200)
	decisions := gameplay["decisions"].([]any)
	if len(decisions) != 1 || len(decisions[0].(map[string]any)["availableOptionIds"].([]any)) != 2 {
		t.Fatal("Director displaced manual choices", gameplay)
	}
	if !reflect.DeepEqual(before, openingMutationCounts(t, a)) {
		t.Fatal("guidance created a turn/event/source/acquisition/wallet mutation")
	}
	var dispatches int
	if err := a.f.author.pool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1`, a.scope.InstanceID).Scan(&dispatches); err != nil || dispatches != 0 {
		t.Fatal("free local method procured a model", dispatches, err)
	}
}

func TestDirectorGuidanceHTTPModelDeclarationCannotAuthorizePurchase(t *testing.T) {
	a := newDirectorV5HTTP(t, "requires_model_dispatch")
	before := openingMutationCounts(t, a)
	r := directorHTTPRead(t, a)
	if r["kind"] != "unavailable" || r["reason"] != "model_dispatch_authorization_required" {
		t.Fatal("model declaration became execution permission", r)
	}
	if !reflect.DeepEqual(before, openingMutationCounts(t, a)) {
		t.Fatal("closed model method mutated business state")
	}
}

func TestDirectorGuidanceHTTPRevokedCurrentActorGenerationBlocksPublicMethod(t *testing.T) {
	a := newDirectorV5HTTP(t, "deterministic_local")
	first := directorHTTPRead(t, a)
	if first["kind"] != "ready" {
		t.Fatal(first)
	}
	input := first["plan"].(map[string]any)["publicInput"].(map[string]any)
	actor := input["characters"].([]any)[0].(map[string]any)["characterId"].(string)
	source := input["sourceManifest"].(map[string]any)["sources"].([]any)[0].(map[string]any)["sourceId"]
	_, err := a.f.bootstrap.Within(context.Background(), recentScoped(a, actor), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.source_grants SET valid_until=clock_timestamp()WHERE source_id=$1 AND observer_id=$2 AND purpose='story_generation'AND permission='generation.use'`, source, actor)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	before := openingMutationCounts(t, a)
	r := directorHTTPRead(t, a)
	if r["kind"] != "unavailable" {
		t.Fatal("revoked source still entered public Director", r)
	}
	if !reflect.DeepEqual(before, openingMutationCounts(t, a)) {
		t.Fatal("Director read reacquired source permission or knowledge")
	}
}
