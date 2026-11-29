//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
)

func TestRealTrialReviewedTextActualPostgres(t *testing.T) {
	runReviewedTextProtocol(t, false, 0)
}

// This is an actual Core/Python/PostgreSQL test with a loopback synthetic
// DeepSeek-shaped supplier. It never resolves a real credential or calls it.
func TestModelContentV2PlayerActualPostgres(t *testing.T) {
	runReviewedTextProtocol(t, true, 0)
}

// Real PostgreSQL and local synthetic supplier; the independent reviewer waits
// beyond the former 25-second limit before deciding this exact request.
func TestModelContentV2DelayedReviewActualPostgres(t *testing.T) {
	runReviewedTextProtocol(t, true, 26*time.Second)
}

func runReviewedTextProtocol(t *testing.T, contentV2 bool, reviewDelay time.Duration) {
	const reviewed = "Welcome to the observatory. Which star map should we examine?"
	review := newTrialTextReview(t.TempDir())
	if reviewDelay > 0 {
		var err error
		review, err = newTrialTextReviewWithWindow(review.directory, 45*time.Second)
		if err != nil {
			t.Fatal(err)
		}
	}
	f, _ := newMobileJourneyFixtureWithTextPolicy(t, review)
	var author map[string]any
	if json.Unmarshal(f.draftBody, &author) != nil {
		t.Fatal("authored V5 fixture")
	}
	definition := author["definition"].(map[string]any)
	actor := definition["characters"].([]any)[0].(map[string]any)["characterId"].(string)
	definition["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{actor}
	definition["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "A public observatory.", "playerIdentity": "A visitor.", "rules": "Do not infer real account facts.", "opening": map[string]any{"narration": "At the beginning.", "lines": []any{}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	f.draftBody = privatePlaytestJSON(t, author)
	draft := f.draft(t)
	grant := f.grant(t, draft, "reviewed_text_grant_01")
	var request map[string]any
	if json.Unmarshal(f.launchBody(t), &request) != nil {
		t.Fatal("V5 capabilities")
	}
	caps := request["clientCapabilities"].(map[string]any)
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy, recentV5Policy}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	a := &authoredChoiceHTTP{f: f, draft: draft, grant: grant, request: request}
	a.launchWorld(t)
	a.seed(t)
	options := approvedPlayerTextOptions{MaxOutputTokens: 128, TextReview: review, ExtendedReview: reviewDelay > 0}
	if contentV2 {
		options.ContentOnlyV2 = true
		options.MaxOutputTokens = 2048
		options.PersonaLearningPolicy = "dreamecho.persona_learning.public_evidence_private_output.v1"
	}
	prepare := options
	prepare.Label, prepare.Initialize, prepare.QuotaLimit = "approved_rehearsal", true, 3
	turn := prepareApprovedRehearsalPlayerTextWithOptions(t, a, prepare)
	review.Bind(turn.location.Scope, core.Identity(turn.location.Identity))
	bindingControl := t.TempDir()
	vendor := func(t *testing.T) (*httptest.Server, *atomic.Int64) {
		calls := new(atomic.Int64)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			// Exercise the exact committed-binding query during the local SENT
			// call. This synthetic route costs7; the paid trial must reject it.
			if e := persistRealTrialBinding(t, bindingControl, f.author.pool, turn.location.Scope, core.Identity(turn.location.Identity)); !errors.Is(e, errTrialSupplierBound) {
				t.Errorf("committed binding did not reach its strict supplier ceiling check: %v", e)
				w.WriteHeader(500)
				return
			}
			var in struct {
				Model    string `json:"model"`
				Messages []struct {
					Content string `json:"content"`
				} `json:"messages"`
			}
			model := "text-model-1"
			if contentV2 {
				model = "deepseek-flash"
			}
			if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Messages) != 2 || in.Model != model {
				t.Error("invalid synthetic vendor request")
				w.WriteHeader(400)
				return
			}
			var input map[string]any
			if json.Unmarshal([]byte(in.Messages[1].Content), &input) != nil {
				t.Error("missing context")
				w.WriteHeader(400)
				return
			}
			pack := input["contextPack"].(map[string]any)
			read := pack["readScope"].(map[string]any)
			content, _ := json.Marshal(map[string]any{"items": []any{map[string]any{"kind": "dialogue", "speakerCharacterId": read["observerCharacterId"], "text": reviewed, "audience": pack["outputAudience"], "sourceManifest": input["contributionManifest"]}}})
			usage := map[string]any{"prompt_tokens": 11, "completion_tokens": 5, "total_tokens": 16}
			if contentV2 {
				contract := input["outputContract"].(map[string]any)
				if contract["version"] != "dreamecho.world_text.content_only.v2" || !strings.Contains(in.Messages[0].Content, "without speaker, audience, source, or authority") {
					t.Error("content-only protocol not explicitly negotiated")
					w.WriteHeader(400)
					return
				}
				content, _ = json.Marshal(map[string]any{"text": reviewed, "privatePersonaCandidates": []any{}})
				usage["prompt_cache_hit_tokens"], usage["prompt_cache_miss_tokens"] = 0, 11
				usage["prompt_tokens_details"] = map[string]any{"cached_tokens": 0}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "local-review-test", "object": "chat.completion", "created": 1, "model": model, "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": string(content)}, "finish_reason": "stop"}}, "usage": usage})
		}))
		t.Cleanup(server.Close)
		return server, calls
	}
	decided := make(chan error, 1)
	go func() {
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			paths, _ := filepath.Glob(filepath.Join(review.directory, "*.request.json"))
			if len(paths) == 0 {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			raw, e := os.ReadFile(paths[0])
			if e != nil {
				decided <- e
				return
			}
			var req trialReviewRequest
			if json.Unmarshal(raw, &req) != nil || len(req.Dialogues) != 1 || req.Dialogues[0].Text != reviewed || req.Dialogues[0].Speaker != actor || req.Scope != review.Scope {
				decided <- core.ErrInvalid
				return
			}
			if (textFixtureApproval{}).Approve(req.Scope, actor, reviewed, req.Dialogues[0].Audience) {
				decided <- core.ErrInvalid
				return
			}
			if reviewDelay > 0 {
				time.Sleep(reviewDelay)
			}
			decision, _ := json.Marshal(trialReviewDecision{req.CandidateHash, trialDigest(raw), "approve"})
			decided <- os.WriteFile(strings.TrimSuffix(paths[0], ".request.json")+".decision.json", decision, 0600)
			return
		}
		decided <- context.DeadlineExceeded
	}()
	options.VendorFactory = vendor
	execution := runApprovedRehearsalPlayerTextWithOptions(t, turn, options)
	if err := <-decided; err != nil {
		t.Fatal("explicit review", err)
	}
	if execution.providerCalls.Load() != 1 {
		t.Fatal("provider call count", execution.providerCalls.Load())
	}
	id, scope := core.Identity(turn.location.Identity), turn.location.Scope
	inspect, err := f.coordinator.InspectOriginalCommit(turn.ctx, scope, id)
	if err != nil || inspect.Snapshot.Receipt == nil || inspect.Snapshot.BusinessOutcome != "COMMITTED" || inspect.Snapshot.Receipt.WorldRevisionAfter != 1 || inspect.Snapshot.Receipt.CapturedUnits != 7 || inspect.Snapshot.HeldUnits != 0 {
		t.Fatal("reviewed original did not commit once", inspect, err)
	}
	var commits, settlements, dispatches int
	err = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1 AND run_id=$2),(SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE turn_id=$1 AND run_id=$2),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1 AND run_id=$2 AND status='SUCCEEDED')`, id.TurnID, id.RunID).Scan(&commits, &settlements, &dispatches)
	if err != nil || commits != 1 || settlements != 1 || dispatches != 1 {
		t.Fatal("original counts", commits, settlements, dispatches, err)
	}
}
