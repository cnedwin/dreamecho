//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

func mobileJourneyVendor(t *testing.T, sources func() []string, maxTokens uint64) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	calls := new(atomic.Int64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer local-text-fixture-secret" || !strings.HasPrefix(r.Header.Get("X-DreamEcho-Provider-Call-Id"), "de_providercall_") || r.Header.Get("Idempotency-Key") != "dreamecho-provider-"+r.Header.Get("X-DreamEcho-Provider-Call-Id") {
			t.Error("invalid original provider binding")
			w.WriteHeader(400)
			return
		}
		var req struct {
			Model     string `json:"model"`
			MaxTokens uint64 `json:"max_completion_tokens"`
			Messages  []struct{ Role, Content string }
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1048576)).Decode(&req) != nil || req.Model != "text-model-1" || req.MaxTokens != maxTokens || len(req.Messages) != 2 {
			t.Error("invalid provider request")
			w.WriteHeader(400)
			return
		}
		var input map[string]any
		if json.Unmarshal([]byte(req.Messages[1].Content), &input) != nil {
			t.Error("missing governed input")
			w.WriteHeader(400)
			return
		}
		pack, ok := input["contextPack"].(map[string]any)
		if !ok {
			t.Error("missing context")
			w.WriteHeader(400)
			return
		}
		directive, hasDirective := pack["personaLearning"].(map[string]any)
		if hasDirective && directive["policyVersion"] != "dreamecho.persona_learning.public_evidence_private_output.v1" {
			http.Error(w, "unsupported persona policy", 400)
			return
		}
		read := pack["readScope"].(map[string]any)
		items := []any{map[string]any{"kind": "dialogue", "speakerCharacterId": read["observerCharacterId"], "text": "Local HTTP provider candidate.", "audience": pack["outputAudience"], "sourceManifest": input["contributionManifest"]}}
		privateCandidates := []any{}
		sourceIDs := sources()
		if hasDirective && len(sourceIDs) > 0 {
			wanted := map[string]bool{}
			for _, id := range sourceIDs {
				wanted[id] = true
			}
			found := map[string]bool{}
			groups := []string{}
			refs := map[string]any{}
			for _, v := range pack["publicEvidenceGroups"].([]any) {
				group := v.(map[string]any)
				manifest := group["sourceManifest"].(map[string]any)
				sources := manifest["sources"].([]any)
				selected := false
				for _, v := range sources {
					ref := v.(map[string]any)
					if wanted[ref["sourceId"].(string)] {
						selected = true
						found[ref["sourceId"].(string)] = true
					}
				}
				if selected {
					groups = append(groups, group["groupId"].(string))
					for _, v := range sources {
						ref := v.(map[string]any)
						refs[ref["sourceId"].(string)] = ref
					}
				}
			}
			if len(found) == 0 {
				sourceIDs = nil
			}
			if len(found) > 0 {
				keys := make([]string, 0, len(refs))
				for id := range refs {
					keys = append(keys, id)
				}
				sort.Strings(keys)
				sources := make([]any, 0, len(keys))
				for _, id := range keys {
					sources = append(sources, refs[id])
				}
				manifest := map[string]any{"sources": sources, "governanceRevision": pack["governanceRevision"]}
				raw, _ := json.Marshal(manifest)
				hash, e := wire.CanonicalHash(raw)
				if e != nil {
					t.Error(e)
					w.WriteHeader(400)
					return
				}
				manifest["manifestHash"] = hash
				sort.Strings(groups)
				privateCandidates = append(privateCandidates, map[string]any{"kind": "story_persona_candidate", "facet": "current_goal", "value": map[string]any{"kind": "text", "text": "The story persona wants to explore the observatory."}, "supportingEvidence": groups, "counterEvidence": []any{}, "sourceManifest": manifest})
			}
		}
		responseBody := map[string]any{"items": items}
		if hasDirective {
			responseBody["privatePersonaCandidates"] = privateCandidates
		}
		content, _ := json.Marshal(responseBody)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "local-response-1", "object": "chat.completion", "created": 1, "model": "text-model-1", "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": string(content)}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 5, "total_tokens": 16}})
	}))
	t.Cleanup(server.Close)
	return server, calls
}

// mobileJourneyExecutor must be called synchronously from the test goroutine:
// its existing execution helper uses testing.T.Fatal on fixture failure.
type mobileJourneyExecutor struct {
	RealTrial *realModelTrialConfig
	f         *privatePlaytestHTTPFixture
	seeded    map[string]bool
	processed map[string]bool
	Calls     int64
	Processed int
	LastPhase string
	Originals []core.Identity
}

func newMobileJourneyExecutor(f *privatePlaytestHTTPFixture) *mobileJourneyExecutor {
	return &mobileJourneyExecutor{f: f, seeded: map[string]bool{}, processed: map[string]bool{}}
}

func (x *mobileJourneyExecutor) Tick(t *testing.T) error {
	t.Helper()
	ctx := context.Background()
	v := x.f.playerScope
	x.LastPhase = "funding"
	rows, err := x.f.author.pool.Query(ctx, `SELECT instance_id,branch_id FROM dreamecho_world.branches WHERE (tenant_id,principal_id,region)=($1,$2,$3) ORDER BY instance_id,branch_id LIMIT 20`, v.TenantID, v.PrincipalID, v.Region)
	if err != nil {
		return err
	}
	var scopes []core.Scope
	for rows.Next() {
		s := v
		if err = rows.Scan(&s.InstanceID, &s.BranchID); err != nil {
			rows.Close()
			return err
		}
		scopes = append(scopes, s)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, s := range scopes {
		key := s.TenantID + ":" + s.PrincipalID + ":" + s.Region
		if x.seeded[key] {
			continue
		}
		knowledge, e := x.f.bootstrap.Within(ctx, platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}, func(ctx context.Context) error {
			_, e := x.f.author.config.Commerce.SeedDevelopmentCredits(ctx, commerce.Scope(s), "CREDIT", "mobile-main-journey-test-wallet", 200)
			return e
		})
		if e != nil || knowledge != platform.Committed {
			return fmt.Errorf("wallet %s: %s: %w", key, knowledge, e)
		}
		x.seeded[key] = true
	}
	x.LastPhase = "discovery"
	rows, err = x.f.author.pool.Query(ctx, `SELECT a.instance_id,a.branch_id,a.turn_id,a.run_id,t.commit_key,t.input_fingerprint,a.route_json FROM dreamecho_commerce.player_turn_admissions a JOIN dreamecho_interaction.turns t USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) JOIN dreamecho_interaction.turn_controls c USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) JOIN dreamecho_operations.jobs j USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) WHERE (a.tenant_id,a.principal_id,a.region)=($1,$2,$3) AND c.business_outcome='OPEN' ORDER BY a.instance_id,a.branch_id,a.turn_id LIMIT 20`, v.TenantID, v.PrincipalID, v.Region)
	if err != nil {
		return err
	}
	type work struct {
		location core.Location
		route    []byte
	}
	var worklist []work
	for rows.Next() {
		w := work{}
		w.location.Scope = v
		if err = rows.Scan(&w.location.Scope.InstanceID, &w.location.Scope.BranchID, &w.location.Identity.TurnID, &w.location.Identity.RunID, &w.location.Identity.CommitKey, &w.location.Identity.InputFingerprint, &w.route); err != nil {
			rows.Close()
			return err
		}
		worklist = append(worklist, w)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, w := range worklist {
		id := w.location.Identity
		if x.processed[id.RunID] {
			continue
		}
		var route struct {
			EffectiveMaxOutputTokens uint32 `json:"effectiveMaxOutputTokens"`
			Model                    struct {
				PersonaLearningPolicy string `json:"personaLearningPolicy"`
			} `json:"model"`
		}
		if err = json.Unmarshal(w.route, &route); err != nil || route.EffectiveMaxOutputTokens == 0 {
			return fmt.Errorf("invalid frozen route for %s: %v", id.RunID, err)
		}
		s := w.location.Scope
		sourceRows, e := x.f.author.pool.Query(ctx, `SELECT DISTINCT source_id FROM dreamecho_world.committed_experience_observations WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5) AND experience_kind='player_input' ORDER BY source_id`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID)
		if e != nil {
			return e
		}
		var sources []string
		for sourceRows.Next() {
			var source string
			if e = sourceRows.Scan(&source); e != nil {
				sourceRows.Close()
				return e
			}
			sources = append(sources, source)
		}
		e = sourceRows.Err()
		sourceRows.Close()
		if e != nil {
			return e
		}
		options := approvedPlayerTextOptions{MaxOutputTokens: route.EffectiveMaxOutputTokens, PersonaLearningPolicy: route.Model.PersonaLearningPolicy, RealTrial: x.RealTrial}
		var calls *atomic.Int64
		if x.RealTrial == nil {
			vendor, count := mobileJourneyVendor(t, func() []string { return sources }, uint64(route.EffectiveMaxOutputTokens))
			calls = count
			options.VendorFactory = func(*testing.T) (*httptest.Server, *atomic.Int64) { return vendor, count }
		}
		x.LastPhase = "execute"
		run := runApprovedRehearsalPlayerTextWithOptions(t, &privatePlaytestHTTPTurn{fixture: x.f, location: w.location}, options)
		if x.RealTrial != nil {
			calls = run.providerCalls
		}
		x.Calls += calls.Load()
		x.Originals = append(x.Originals, core.Identity(id))
		x.LastPhase = "learning"
		var jobID string
		e = x.f.author.pool.QueryRow(ctx, `SELECT job_id FROM dreamecho_memory.learning_jobs WHERE (tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)=($1,$2,$3,$4,$5,$6,$7)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id.TurnID, id.RunID).Scan(&jobID)
		if e != nil {
			return fmt.Errorf("learning job for %s: %w", id.RunID, e)
		}
		learner, e := core.NewMemoryLearningWorker(core.MemoryLearningWorkerConfig{ExecutionWorker: run.worker, Discovery: memoryDB.NewLearningDiscovery(run.discovery), ProjectExperience: func(ctx context.Context, v core.Scope, q memory.LearningJob) (int, bool, error) {
			r, e := x.f.author.config.Memory.ProjectCommittedExperienceBatch(ctx, memory.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}, q.Command.Experiences, q.NextExperience, 4)
			return r.Next, r.CursorComplete, e
		}})
		if e != nil {
			return e
		}
		locators, e := learner.Discover(ctx, 20)
		if e != nil {
			return e
		}
		var locator memory.LearningJobLocator
		for _, l := range locators {
			if l.JobID == jobID {
				locator = l
				break
			}
		}
		if locator.JobID == "" {
			return fmt.Errorf("original learning job %s not discovered", jobID)
		}
		complete := false
		for i := 0; i < 10; i++ {
			result, e := learner.Process(ctx, locator)
			if e != nil {
				return e
			}
			if result.Job.State == "COMPLETE" || result.Job.State == "SKIPPED" {
				complete = true
				break
			}
		}
		if !complete {
			return fmt.Errorf("learning job %s did not complete", jobID)
		}
		x.processed[id.RunID] = true
		x.Processed++
	}
	x.LastPhase = "idle"
	return nil
}
