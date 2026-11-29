//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
)

func newOpeningV5HTTP(t *testing.T) *authoredChoiceHTTP {
	t.Helper()
	f := newPrivatePlaytestHTTP(t)
	var author map[string]any
	if json.Unmarshal(f.draftBody, &author) != nil {
		t.Fatal("author fixture")
	}
	definition := author["definition"].(map[string]any)
	actor := definition["characters"].([]any)[0].(map[string]any)["characterId"]
	definition["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "An authored public place.", "playerIdentity": "A visitor.", "rules": "No real account inference.", "opening": map[string]any{"narration": "The saved opening begins.", "lines": []any{map[string]any{"characterId": actor, "action": "wave", "dialogue": "Welcome to the original scene.", "speechDirection": "PRIVATE_SPEECH_DIRECTION_MUST_NOT_DISPLAY"}}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	f.draftBody = privatePlaytestJSON(t, author)
	draft := f.draft(t)
	grant := f.grant(t, draft, "opening_saved_v5_actual_grant_01")
	var request map[string]any
	if json.Unmarshal(f.launchBody(t), &request) != nil {
		t.Fatal("capability fixture")
	}
	caps := request["clientCapabilities"].(map[string]any)
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy, recentV5Policy}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	a := &authoredChoiceHTTP{f: f, draft: draft, grant: grant, request: request}
	a.launchWorld(t)
	a.seed(t)
	return a
}
func openingHTTPPath(a *authoredChoiceHTTP) string {
	return "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/opening-read-queries"
}
func openingHTTPRead(t *testing.T, a *authoredChoiceHTTP) map[string]any {
	t.Helper()
	body := privatePlaytestJSON(t, map[string]any{"openingProtocol": "dreamecho.initial_opening.v1", "clientCapabilities": a.request["clientCapabilities"]})
	response := a.f.player.call("POST", openingHTTPPath(a), string(body), "")
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cacheable opening")
	}
	v := privatePlaytestHTTPValue(t, response, 200)
	if a.f.validator.Validate("#/$defs/WorldOpeningReadResult", response.Body.Bytes()) != nil {
		t.Fatal("opening read wire shape", response.Body.String())
	}
	return v
}
func openingMutationCounts(t *testing.T, a *authoredChoiceHTTP) []int {
	t.Helper()
	out := make([]int, 7)
	err := a.f.author.pool.QueryRow(context.Background(), `SELECT
	(SELECT count(*)FROM dreamecho_interaction.turns WHERE instance_id=$1),
	(SELECT count(*)FROM dreamecho_interaction.runs WHERE instance_id=$1),
	(SELECT count(*)FROM dreamecho_world.events WHERE instance_id=$1),
	(SELECT count(*)FROM dreamecho_memory.acquisitions WHERE instance_id=$1),
	(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE instance_id=$1),
	(SELECT count(*)FROM dreamecho_commerce.reservations WHERE instance_id=$1),
	(SELECT count(*)FROM dreamecho_memory.sources WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&out[0], &out[1], &out[2], &out[3], &out[4], &out[5], &out[6])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOpeningHTTPRealSavedInitialProofIsStableAndPlaybackReadHasNoWorldWalletOrKnowledgeEffects(t *testing.T) {
	a := newOpeningV5HTTP(t)
	before := openingMutationCounts(t, a)
	first, second := openingHTTPRead(t, a), openingHTTPRead(t, a)
	if first["kind"] != "ready" || second["kind"] != "ready" {
		t.Fatal("saved opening not admitted", first, second)
	}
	p, q := first["plan"].(map[string]any), second["plan"].(map[string]any)
	if p["planId"] != q["planId"] || p["certificateHash"] != q["certificateHash"] || first["planHash"] != second["planHash"] {
		t.Fatal("read created another original score")
	}
	if strings.Contains(string(privatePlaytestJSON(t, first)), "PRIVATE_SPEECH_DIRECTION") {
		t.Fatal("private directing leaked into public opening")
	}
	if !reflect.DeepEqual(before, openingMutationCounts(t, a)) {
		t.Fatal("opening reads mutated durable gameplay or knowledge")
	}
	certificate := p["certificate"].(map[string]any)
	witnesses := certificate["witnesses"].([]any)
	if len(witnesses) != 4 {
		t.Fatal("missing initial audience/purpose closure", witnesses)
	}
	for _, value := range witnesses {
		w := value.(map[string]any)
		var exact bool
		err := a.f.author.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions WHERE instance_id=$1 AND branch_id=$2 AND record_id=$3 AND observer_id=$4 AND purpose=$5 AND observation_id=$6 AND source_id=$7 AND source_revision=1 AND acquisition_kind='INITIAL'AND event_sequence=0 AND acquired_at=$8::timestamptz)`, a.scope.InstanceID, a.scope.BranchID, w["acquisitionId"], w["observerCharacterId"], w["purpose"], w["observationId"], certificate["sourceId"], w["acquiredAt"]).Scan(&exact)
		if err != nil || !exact {
			t.Fatal("display fabricated initial knowledge", exact, err)
		}
	}
	turn := recentV5Turn(t, a)
	a.run(t, turn)
	progressedBefore := openingMutationCounts(t, a)
	history := openingHTTPRead(t, a)
	if history["kind"] != "ready" || history["currentWorldRevision"] != float64(1) {
		t.Fatal("current state not independently retained", history)
	}
	hp := history["plan"].(map[string]any)
	if hp["initialWorldRevision"] != float64(0) || hp["certificateHash"] != p["certificateHash"] || !reflect.DeepEqual(progressedBefore, openingMutationCounts(t, a)) {
		t.Fatal("historical replay changed current world or original certificate", history)
	}
}

func TestOpeningHTTPRevokedInitialPermissionFailsClosedWithoutReacquisition(t *testing.T) {
	a := newOpeningV5HTTP(t)
	first := openingHTTPRead(t, a)
	if first["kind"] != "ready" {
		t.Fatal(first)
	}
	cert := first["plan"].(map[string]any)["certificate"].(map[string]any)
	w := cert["witnesses"].([]any)[0].(map[string]any)
	_, err := a.f.bootstrap.Within(context.Background(), recentScoped(a, w["observerCharacterId"].(string)), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.source_grants SET valid_until=clock_timestamp() WHERE source_id=$1 AND observer_id=$2 AND purpose=$3 AND permission='generation.use'`, cert["sourceId"], w["observerCharacterId"], w["purpose"])
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	before := openingMutationCounts(t, a)
	for range 2 {
		result := openingHTTPRead(t, a)
		if result["kind"] != "unavailable" {
			t.Fatal("revoked opening was resurrected", result)
		}
	}
	if !reflect.DeepEqual(before, openingMutationCounts(t, a)) {
		t.Fatal("read replaced revoked INITIAL/grants")
	}
}

func TestOpeningHTTPReadUnknownDoesNotExposePreparedBodyOrInventWriteRecovery(t *testing.T) {
	a := newOpeningV5HTTP(t)
	before := openingMutationCounts(t, a)
	a.f.fault.armObjectRead()
	body := privatePlaytestJSON(t, map[string]any{"openingProtocol": "dreamecho.initial_opening.v1", "clientCapabilities": a.request["clientCapabilities"]})
	response := a.f.player.call("POST", openingHTTPPath(a), string(body), "")
	if response.Code != 503 || strings.Contains(response.Body.String(), "The saved opening begins") || strings.Contains(response.Body.String(), "de_operation_") {
		t.Fatal("unknown read exposed body or write identity", response.Code, response.Body.String())
	}
	a.f.fault.clear()
	if !reflect.DeepEqual(before, openingMutationCounts(t, a)) {
		t.Fatal("unknown read mutated state")
	}
}
