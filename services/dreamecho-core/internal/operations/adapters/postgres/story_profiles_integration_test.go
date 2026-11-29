//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func storyProfilesHTTPPath(a *authoredChoiceHTTP) string {
	return "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/story-profile-queries"
}
func storyProfilesHTTPBody(t *testing.T, a *authoredChoiceHTTP) string {
	t.Helper()
	opening := openingHTTPRead(t, a)
	certificate := opening["plan"].(map[string]any)["certificate"].(map[string]any)
	observer := certificate["witnesses"].([]any)[0].(map[string]any)["observerCharacterId"]
	return string(privatePlaytestJSON(t, map[string]any{"protocol": "dreamecho.story_profiles.v1", "observerCharacterId": observer}))
}

func TestStoryProfilesHTTPReadsCompleteIndependentEmptyViewsWithoutInferringAnAccount(t *testing.T) {
	a := newOpeningV5HTTP(t)
	body := storyProfilesHTTPBody(t, a)
	before := openingMutationCounts(t, a)
	for range 2 {
		response := a.f.player.call("POST", storyProfilesHTTPPath(a), body, "")
		value := privatePlaytestHTTPValue(t, response, 200)
		if response.Header().Get("Cache-Control") != "no-store" || value["kind"] != "ready" || a.f.validator.Validate("#/$defs/StoryProfilesReadResultV1", response.Body.Bytes()) != nil {
			t.Fatal("current complete read unavailable", response.Body.String())
		}
		snapshot := value["snapshot"].(map[string]any)
		if snapshot["completeness"] != "complete" || len(snapshot["evidence"].([]any)) != 0 || len(snapshot["playerPersona"].(map[string]any)["facts"].([]any)) != 0 || len(snapshot["characterPerspective"].(map[string]any)["facts"].([]any)) != 0 {
			t.Fatal("empty L4 state was inferred from author source", snapshot)
		}
		lease := value["lease"].(map[string]any)
		issued, _ := time.Parse(time.RFC3339Nano, lease["issuedAt"].(string))
		expires, _ := time.Parse(time.RFC3339Nano, lease["expiresAt"].(string))
		if !expires.After(issued) || expires.Sub(issued) > 30*time.Second {
			t.Fatal("unbounded profile lease")
		}
		for _, forbidden := range []string{"PRIVATE_SPEECH_DIRECTION", "real_user", "user_preference", "de_operation_"} {
			if strings.Contains(response.Body.String(), forbidden) {
				t.Fatal("read inferred account/private author content or mutation", forbidden)
			}
		}
	}
	if !reflect.DeepEqual(before, openingMutationCounts(t, a)) {
		t.Fatal("read created World/wallet/source/knowledge effects")
	}
}

func TestStoryProfilesHTTPUnknownReadCannotExposeBodyAndRevokedContentCannotReadProfiles(t *testing.T) {
	a := newOpeningV5HTTP(t)
	body := storyProfilesHTTPBody(t, a)
	before := openingMutationCounts(t, a)
	a.f.fault.armObjectRead()
	response := a.f.player.call("POST", storyProfilesHTTPPath(a), body, "")
	a.f.fault.clear()
	if response.Code != 503 || strings.Contains(response.Body.String(), "playerPersona") || strings.Contains(response.Body.String(), "de_operation_") {
		t.Fatal("unknown read exposed a prepared profile or invented recovery", response.Code, response.Body.String())
	}
	var tag string
	grant := privatePlaytestGrantID(a.grant)
	if err := a.f.author.pool.QueryRow(context.Background(), "SELECT grant_etag FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1", grant).Scan(&tag); err != nil {
		t.Fatal(err)
	}
	privatePlaytestHTTPValue(t, contentRevisionCall(a.f.author, "POST", "/api/dreamecho/v1/private-playtest-grants/"+grant+"/revocations", []byte(`{"reason":"owner_requested"}`), "story_profiles_revoke_grant_01", tag), 200)
	response = a.f.player.call("POST", storyProfilesHTTPPath(a), body, "")
	var value map[string]any
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &value) != nil || value["kind"] != "unavailable" {
		t.Fatal("revoked Content returned profile body", response.Code, response.Body.String())
	}
	if !reflect.DeepEqual(before, openingMutationCounts(t, a)) {
		t.Fatal("profile read mutated existing knowledge")
	}
}
