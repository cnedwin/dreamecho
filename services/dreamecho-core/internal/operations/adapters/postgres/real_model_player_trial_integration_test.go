//go:build integration && !dreamecho_engineering

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var realTrialFictionalLines = map[string]bool{
	"I want to explore the observatory and learn its history.":                      true,
	"I still want to explore the observatory, especially its star maps.":            true,
	"My story goal remains exploring the observatory, including its old telescope.": true,
}

// Only the isolated trial host uses this exact reviewed-input allowlist.
func realTrialFictionalHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && (strings.HasSuffix(r.URL.Path, "/turns") || r.URL.Path == "/api/dreamecho/v1/performance-quotes") {
			body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
			if e != nil {
				http.Error(w, "bounded fictional trial input required", 403)
				return
			}
			var value map[string]any
			if json.Unmarshal(body, &value) != nil {
				http.Error(w, "bounded fictional trial input required", 403)
				return
			}
			if strings.HasSuffix(r.URL.Path, "/turns") {
				intent, _ := value["intent"].(map[string]any)
				text, _ := intent["text"].(string)
				if intent["type"] != "say" || !realTrialFictionalLines[text] {
					http.Error(w, "only reviewed fictional trial lines are authorized", 403)
					return
				}
			} else {
				task, _ := value["task"].(map[string]any)
				parameters, _ := task["parameters"].(map[string]any)
				if parameters["maxOutputTokens"] != float64(2048) {
					http.Error(w, "trial requires the reviewed2048-token envelope", 403)
					return
				}
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		next.ServeHTTP(w, r)
	})
}

// Separately opted in and cost bounded. Content, grants and account policy use
// real Core APIs; the browser creates its World and confirms each original turn.
func TestRealModelPlayerTrialActualPostgres(t *testing.T) {
	if os.Getenv("DREAMECHO_REAL_MODEL_TRIAL") != "1" {
		t.Skip("explicit finite paid-test authorization required")
	}
	c := &realModelTrialConfig{Control: os.Getenv("DREAMECHO_REAL_MODEL_CONTROL"), Owner: os.Getenv("DREAMECHO_REAL_MODEL_OWNER")}
	c.validate(t)
	t.Cleanup(func() {
		if t.Failed() {
			c.stop(t)
		}
	})
	review, err := newTrialTextReviewWithWindow(filepath.Join(os.Getenv("DREAMECHO_MAIN_JOURNEY_CONTROL"), "text-review"), 45*time.Second)
	if err != nil {
		t.Fatal("review window configuration", err)
	}
	c.Review = review
	f, reviewer := newMobileJourneyFixtureWithTextPolicy(t, c.Review)
	var authored map[string]any
	if json.Unmarshal(f.draftBody, &authored) != nil {
		t.Fatal("native trial World fixture invalid")
	}
	definition := authored["definition"].(map[string]any)
	actors := definition["characters"].([]any)
	actor := actors[0].(map[string]any)
	actor["displayName"] = "Mira"
	actor["publicDescription"] = "A patient observatory guide who asks concrete questions and treats player story goals as roleplay."
	definition["title"] = "DreamEcho real-model observatory trial"
	definition["synopsis"] = "A fictional visit to a quiet seaside observatory."
	definition["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{actor["characterId"]}
	definition["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "A quiet observatory above the sea. Mira helps visitors examine an old telescope.", "playerIdentity": "A visitor in this fictional story.", "rules": "Do not infer real account facts. Do not invent completed actions or possessions.", "opening": map[string]any{"narration": "Mira stands beside the observatory telescope.", "lines": []any{}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	f.draftBody = privatePlaytestJSON(t, authored)
	draft := f.draft(t)
	grant := f.grant(t, draft, "real_model_fictional_grant_01")
	initializeApprovedRehearsalPlayerPolicy(t, &authoredChoiceHTTP{f: f, scope: f.playerScope}, approvedPlayerTextOptions{RealTrial: c, MaxOutputTokens: 2048, PersonaLearningPolicy: "dreamecho.persona_learning.public_evidence_private_output.v1", QuotaLimit: 12})
	root, e := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	control := os.Getenv("DREAMECHO_MAIN_JOURNEY_CONTROL")
	if control == "" {
		t.Fatal("explicit owned browser control required")
	}
	control, e = filepath.Abs(control)
	base := filepath.Join(root, "work", "full-code-wave", "mobile-main-journey")
	if e != nil || !strings.HasPrefix(control, base+string(filepath.Separator)) {
		t.Fatal("browser control outside owned evidence tree")
	}
	if e = os.MkdirAll(control, 0700); e != nil {
		t.Fatal(e)
	}
	bootstrap := func(kind, principal string, epoch int, token string) []byte {
		v := map[string]any{"principalId": principal, "sessionEpoch": epoch, "accessToken": token}
		if kind != "" {
			v["kind"] = kind
		} else {
			v["contentHash"] = f.starterHash
		}
		return privatePlaytestJSON(t, v)
	}
	var mu sync.Mutex
	paths := map[string]int{}
	capture := &mobileJourneyCapture{paths: paths, snapshot: func() string { return "not_used" }, readyForMemory: func() bool { return false }}
	wait, closeHosts, e := mobileJourneyHosts(root, control, realTrialFictionalHTTP(capture.handler(f.author.handler)), bootstrap("authoring", f.author.scope.PrincipalID, 17, f.author.token), bootstrap("operations", f.author.id("principal", "approved-reviewer"), 31, reviewer.token), bootstrap("", f.playerScope.PrincipalID, 23, f.player.token))
	if e != nil {
		t.Fatal(e)
	}
	defer closeHosts()
	info := map[string]any{"grantId": privatePlaytestGrantID(grant), "studioPrivateHandoff": "/_dreamecho/development/open-private-playtest/" + privatePlaytestGrantID(grant), "provider": "deepseek-flash", "maxOutputTokens": 2048, "fictionalInputsOnly": true}
	if e = os.WriteFile(filepath.Join(control, "trial-info.json"), privatePlaytestJSON(t, info), 0600); e != nil {
		t.Fatal(e)
	}
	executor := newMobileJourneyExecutor(f)
	executor.RealTrial = c
	ctx, cancel := context.WithTimeout(context.Background(), 650*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- wait(ctx) }()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	finished := false
	for !finished {
		select {
		case e := <-done:
			if e != nil {
				t.Fatal("real-model browser wait", e)
			}
			finished = true
		case <-ctx.Done():
			t.Fatal("real-model browser deadline; original work retained, no further calls")
		case <-ticker.C:
			if e = executor.Tick(t); e != nil {
				c.stop(t)
				t.Fatal("real-model original execution", e)
			}
			mu.Lock()
			progress := map[string]any{"processedOriginalTurns": executor.Processed, "providerCalls": executor.Calls, "phase": executor.LastPhase}
			mu.Unlock()
			if e = os.WriteFile(filepath.Join(control, "progress.json"), privatePlaytestJSON(t, progress), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	if executor.Processed < 1 || executor.Calls < 1 {
		t.Fatal("no actual model Player completion")
	}
	s := f.playerScope
	var commits, settlements, dispatches int
	e = f.author.pool.QueryRow(context.Background(), `SELECT
 (SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
 (SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
 (SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND status='SUCCEEDED')`, s.TenantID, s.PrincipalID, s.Region).Scan(&commits, &settlements, &dispatches)
	if e != nil || commits != executor.Processed || settlements != commits || int64(dispatches) != executor.Calls {
		t.Fatal("real-model business/dispatch reconciliation", commits, settlements, dispatches, e)
	}
	report := map[string]any{"provider": "DeepSeek deepseek-flash", "syntheticSupplier": false, "commits": commits, "settlements": settlements, "successfulDispatches": dispatches, "originals": executor.Originals, "providerUsage": "Reported transport metadata in separately retained trial budget; not a signed provider invoice", "scope": "Actual mobile private playtest; full59 and model quality not inferred from successful completion"}
	if e = os.WriteFile(filepath.Join(control, "database.json"), privatePlaytestJSON(t, report), 0600); e != nil {
		t.Fatal(e)
	}
}
