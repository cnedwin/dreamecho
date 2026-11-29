//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	definition "dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/platform/wire"
)

func registryBoundAuthorRequest(t *testing.T, f *privatePlaytestHTTPFixture) []byte {
	t.Helper()
	response := f.author.call("GET", "/api/dreamecho/v1/content-component-catalog", "", "")
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("installed catalog is cacheable")
	}
	catalog := privatePlaytestHTTPValue(t, response, 200)
	var request map[string]any
	if json.Unmarshal(f.draftBody, &request) != nil {
		t.Fatal("author fixture")
	}
	d := request["definition"].(map[string]any)
	projections, err := definition.GameplayComponentProjection(privatePlaytestJSON(t, d))
	if err != nil {
		t.Fatal(err)
	}
	refs, caps := []any{}, []string{}
	for _, value := range catalog["components"].([]any) {
		component := value.(map[string]any)
		id := component["componentId"].(string)
		if projection, active := projections[id]; active {
			h, e := wire.CanonicalHash(projection)
			if e != nil {
				t.Fatal(e)
			}
			refs = append(refs, map[string]any{"componentId": id, "version": component["version"], "implementationHash": component["implementationHash"], "configurationHash": h})
			for _, cap := range component["requiredCapabilities"].([]any) {
				caps = append(caps, cap.(string))
			}
		}
	}
	d["componentAssembly"] = map[string]any{"schemaVersion": "1", "protocol": "dreamecho.gameplay_components.v1", "registryVersion": catalog["registryVersion"], "registryHash": catalog["registryHash"], "templateId": "builtin.narrative_story", "templateVersion": "1.0.0", "components": refs, "requiredCapabilities": caps}
	return privatePlaytestJSON(t, request)
}

func TestGameplayRegistryHTTPAuthorCASAndExactSavedVersionPlaytestKeepExistingWorldImmutable(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	f.draftBody = registryBoundAuthorRequest(t, f)
	draft := f.draft(t)
	read := privatePlaytestHTTPValue(t, f.author.call("GET", "/api/dreamecho/v1/content-packages/"+draft["packageId"].(string), "", ""), 200)
	if !strings.Contains(string(privatePlaytestJSON(t, read)), "componentAssembly") {
		t.Fatal("normal save/read lost component versions")
	}
	grant := f.grant(t, draft, "registered_template_actual_grant_01")
	world := f.launch(t, privatePlaytestGrantID(grant), "registered_template_actual_launch_01")
	instance := world["receipt"].(map[string]any)["instance"].(map[string]any)["instanceId"].(string)
	var mutated map[string]any
	json.Unmarshal(f.draftBody, &mutated)
	mutated["definition"].(map[string]any)["scenes"].([]any)[0].(map[string]any)["sceneId"] = "de_scene_00000000000000000000000099"
	path := "/api/dreamecho/v1/content-packages/" + draft["packageId"].(string) + "/draft"
	response := contentRevisionCall(f.author, "PUT", path, privatePlaytestJSON(t, mutated), "registered_template_stale_update_01", draft["etag"].(string))
	if response.Code != 422 {
		t.Fatal("stale configuration hash saved", response.Code, response.Body.String())
	}
	var revision, turns, events int
	err := f.author.pool.QueryRow(context.Background(), `SELECT(SELECT revision FROM dreamecho_world.branches WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_interaction.turns WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.events WHERE instance_id=$1)`, instance).Scan(&revision, &turns, &events)
	if err != nil || revision != 0 || turns != 0 || events != 0 {
		t.Fatal("author template configuration changed a running world", revision, turns, events, err)
	}
	player := f.player.call("GET", "/api/dreamecho/v1/content-component-catalog", "", "")
	if player.Code != 403 {
		t.Fatal("PLAYER obtained AUTHOR configuration route", player.Code, player.Body.String())
	}
}
