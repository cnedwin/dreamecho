//go:build integration

package postgres_test

import (
	"context"
	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func privatePersonaVendor(t *testing.T, sources func() []string) (*httptest.Server, *atomic.Int64) {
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
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1048576)).Decode(&req) != nil || req.Model != "text-model-1" || req.MaxTokens != 2048 || len(req.Messages) != 2 {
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
		directive, ok := pack["personaLearning"].(map[string]any)
		if !ok || directive["policyVersion"] != "dreamecho.persona_learning.public_evidence_private_output.v1" {
			t.Error("missing persona directive")
			w.WriteHeader(400)
			return
		}
		read := pack["readScope"].(map[string]any)
		items := []any{map[string]any{"kind": "dialogue", "speakerCharacterId": read["observerCharacterId"], "text": "Local HTTP provider candidate.", "audience": pack["outputAudience"], "sourceManifest": input["contributionManifest"]}}
		privateCandidates := []any{}
		sourceIDs := sources()
		if len(sourceIDs) > 0 {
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
			if len(found) != len(wanted) {
				t.Error("previous committed player input not present in context")
				w.WriteHeader(400)
				return
			}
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
		content, _ := json.Marshal(map[string]any{"items": items, "privatePersonaCandidates": privateCandidates})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "local-response-1", "object": "chat.completion", "created": 1, "model": "text-model-1", "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": string(content)}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 5, "total_tokens": 16}})
	}))
	t.Cleanup(server.Close)
	return server, calls
}

func TestPrivatePersonaLearningActualPostgres(t *testing.T) {
	privatePersonaLearningFlow(t, 3, nil)
}

func privatePersonaLearningFlow(t *testing.T, quota int, afterLearning func(*testing.T, *authoredChoiceHTTP, string, []string, func() string, *atomic.Int64)) {
	t.Helper()
	f := newPrivatePlaytestHTTPWithPublicConfig(t, func(c *core.Config) {
		c.CommittedExperienceCaptureEnabled = true
		c.PresentationCompiler = presentation.NewCompiler(loadHTTPValidator(t), presentation.Config{DevelopmentFixture: true, ContentVersion: digest("forbidden-global-starter-version"), TextPolicy: textFixtureApproval{}})
	}, func(c *core.PublicCoreConfig) { configurePlayerRetailTurnHTTP(t, c) })
	var author map[string]any
	if json.Unmarshal(f.draftBody, &author) != nil {
		t.Fatal("V5 fixture")
	}
	definition := author["definition"].(map[string]any)
	actors := definition["characters"].([]any)
	actor := actors[0].(map[string]any)["characterId"].(string)
	definition["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{actor}
	definition["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "A public place.", "playerIdentity": "A visitor.", "rules": "Do not infer real account facts.", "opening": map[string]any{"narration": "At the beginning.", "lines": []any{}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	f.draftBody = privatePlaytestJSON(t, author)
	draft := f.draft(t)
	grant := f.grant(t, draft, "private_persona_grant_01")
	var request map[string]any
	if json.Unmarshal(f.launchBody(t), &request) != nil {
		t.Fatal("client capabilities")
	}
	caps := request["clientCapabilities"].(map[string]any)
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy, recentV5Policy}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	a := &authoredChoiceHTTP{f: f, draft: draft, grant: grant, request: request}
	a.launchWorld(t)
	a.seed(t)
	path := "/api/dreamecho/v1/timeline-branches/" + a.scope.BranchID + "/memory-learning-settings"
	settings := privatePlaytestHTTPValue(t, f.player.call("GET", path+"?instanceId="+url.QueryEscape(a.scope.InstanceID), "", ""), 200)
	if settings["learningEnabled"] != true {
		body := map[string]any{"instanceId": a.scope.InstanceID, "learningEnabled": true, "expectedGovernanceRevision": settings["governanceRevision"]}
		privatePlaytestHTTPValue(t, f.player.call("POST", path, string(privatePlaytestJSON(t, body)), "private_persona_enable_01"), 201)
	}
	var inputSources []string
	other := actors[1].(map[string]any)["characterId"].(string)
	if other == actor {
		t.Fatal("distinct observer required")
	}
	var privateSources []string
	var lastLearner *core.MemoryLearningWorker
	var lastLocator memory.LearningJobLocator
	var sourceMu sync.Mutex
	vendor, calls := privatePersonaVendor(t, func() []string {
		sourceMu.Lock()
		defer sourceMu.Unlock()
		return append([]string(nil), inputSources...)
	})
	for i := 0; i < 3; i++ {
		options := approvedPlayerTextOptions{MaxOutputTokens: 2048, PersonaLearningPolicy: "dreamecho.persona_learning.public_evidence_private_output.v1", QuotaLimit: quota, Revision: i, Label: "private_persona_turn_" + strconv.Itoa(i), Initialize: i == 0, VendorFactory: func(t *testing.T) (*httptest.Server, *atomic.Int64) { return vendor, calls }}
		turn := prepareApprovedRehearsalPlayerTextWithOptions(t, a, options)
		run := runApprovedRehearsalPlayerTextWithOptions(t, turn, options)
		if run.providerCalls.Load() != int64(i+1) {
			t.Fatal("one call per committed turn")
		}
		var privateSource, publicSource, stageState string
		err := f.author.pool.QueryRow(context.Background(), `SELECT source_id,public_candidate_source_id,state FROM dreamecho_memory.private_persona_stages WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7 AND observer_id=$8`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID, actor).Scan(&privateSource, &publicSource, &stageState)
		if err != nil || stageState != "COMMITTED" || privateSource == publicSource {
			t.Fatal("private stage identity", i, stageState, err)
		}
		privateSources = append(privateSources, privateSource)
		// Whole-job enumeration must not silently become an actor-filtered
		// subset. Only its separate body reads may narrow the Core observer.
		scopedCursor := platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID, ObserverID: actor}
		cursorBlocked := false
		cursorKnowledge, cursorErr := f.bootstrap.Within(context.Background(), scopedCursor, func(ctx context.Context) error {
			_, e := f.author.config.Memory.ReadCommittedPrivatePersonas(ctx, memory.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}, memory.PrivatePersonaBinding{TurnID: turn.location.Identity.TurnID, RunID: turn.location.Identity.RunID, CommitKey: turn.location.Identity.CommitKey, PublicCandidateSourceID: publicSource, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1})
			if errors.Is(e, memory.ErrBlocked) {
				cursorBlocked = true
				return nil
			}
			return memory.ErrConflict
		})
		if cursorErr != nil || cursorKnowledge != platform.Committed || !cursorBlocked {
			t.Fatal("actor-scoped job cursor did not fail closed", cursorKnowledge, cursorErr)
		}
		readSource := func(observer, id string) (string, bool) {
			scoped := platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID, ObserverID: observer}
			ms := memory.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}
			var body string
			readable := false
			k, e := f.bootstrap.Within(context.Background(), scoped, func(ctx context.Context) error {
				content, e := f.author.config.Memory.ReadSourceBody(ctx, ms, id)
				if e == nil {
					body = content.Text
					readable = true
					return nil
				}
				if errors.Is(e, memory.ErrNotFound) || errors.Is(e, memory.ErrBlocked) {
					return nil
				}
				return e
			})
			if e != nil || k != platform.Committed {
				t.Fatal("observer source read", observer, k, e)
			}
			return body, readable
		}
		privateBody, own := readSource(actor, privateSource)
		_, otherRead := readSource(other, privateSource)
		_, blankRead := readSource("", privateSource)
		publicBody, publicRead := readSource("", publicSource)
		if !own || otherRead || blankRead || !publicRead || !strings.Contains(privateBody, `"contextPack"`) || !strings.Contains(privateBody, `"executionSourceManifest"`) || strings.Contains(publicBody, `"privatePersonaCandidates"`) || strings.Contains(publicBody, `"personaLearning"`) {
			t.Fatal("private source isolation", i, own, otherRead, blankRead, publicRead)
		}
		var privateDecoded struct {
			Result struct {
				Candidates []json.RawMessage `json:"candidates"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(privateBody), &privateDecoded) != nil || len(privateDecoded.Result.Candidates) != min(i, 1) {
			t.Fatal("private results for turn", i)
		}
		var jobID, state string
		err = f.author.pool.QueryRow(context.Background(), `SELECT job_id,state FROM dreamecho_memory.learning_jobs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&jobID, &state)
		if err != nil || state != "PENDING" {
			t.Fatal("actual learning job", state, err)
		}
		learner, err := core.NewMemoryLearningWorker(core.MemoryLearningWorkerConfig{ExecutionWorker: run.worker, Discovery: memoryDB.NewLearningDiscovery(run.discovery), ProjectExperience: func(ctx context.Context, v core.Scope, q memory.LearningJob) (int, bool, error) {
			result, e := f.author.config.Memory.ProjectCommittedExperienceBatch(ctx, memory.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}, q.Command.Experiences, q.NextExperience, 4)
			return result.Next, result.CursorComplete, e
		}})
		if err != nil {
			t.Fatal(err)
		}
		locators, err := learner.Discover(context.Background(), 8)
		if err != nil {
			t.Fatal(err)
		}
		var locator memory.LearningJobLocator
		for _, v := range locators {
			if v.JobID == jobID {
				locator = v
			}
		}
		lastLearner, lastLocator = learner, locator
		if locator.JobID == "" {
			t.Fatal("original job not discovered")
		}
		for step := 0; step < 10; step++ {
			result, e := learner.Process(context.Background(), locator)
			if e != nil {
				t.Fatal("learning process", e)
			}
			if result.Job.State == "COMPLETE" {
				break
			}
			if step == 9 {
				t.Fatal("learning incomplete", result.Disposition)
			}
		}
		if i > 0 {
			var disposition, reason, layer, view, receiptSource string
			err = f.author.pool.QueryRow(context.Background(), `SELECT disposition,reason,layer,view_kind,candidate_source_id FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&disposition, &reason, &layer, &view, &receiptSource)
			if err != nil || layer != "L4" || view != "STORY_PERSONA" || receiptSource != privateSource || (i == 1 && (disposition != "held" || reason != "insufficient_evidence")) || (i == 2 && disposition != "accepted") {
				t.Fatal("private persona learning receipt", i, disposition, reason, layer, view, err)
			}
		}
		if i == 0 {
			var count int
			err = f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&count)
			if err != nil || count != 0 {
				t.Fatal("empty first result created learning", count, err)
			}
		}
		var actualL5, actualL4, actualAccount int
		err = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L5'),(SELECT count(*) FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L4'),(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID).Scan(&actualL5, &actualL4, &actualAccount)
		expectedL4 := 0
		if i == 2 {
			expectedL4 = 1
		}
		if err != nil || actualL5 != 0 || actualL4 != expectedL4 || actualAccount != 0 {
			t.Fatal("actual L5/L4/account records", i, actualL5, actualL4, actualAccount, err)
		}
		var source string
		err = f.author.pool.QueryRow(context.Background(), `SELECT source_id FROM dreamecho_world.committed_experience_observations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7 AND experience_kind='player_input' AND observer_id=$8`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID, actor).Scan(&source)
		if err != nil {
			t.Fatal("actual player input source", err)
		}
		sourceMu.Lock()
		inputSources = append(inputSources, source)
		sourceMu.Unlock()
		replay, err := learner.Process(context.Background(), locator)
		if err != nil || replay.Disposition != "terminal" || replay.Job.State != "COMPLETE" || run.providerCalls.Load() != int64(i+1) {
			t.Fatal("terminal replay", replay.Disposition, err)
		}
	}
	var acceptedL4, l5, account, settlements, dispatches, receipts int
	err := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L4' AND view_kind='STORY_PERSONA' AND disposition='accepted'),(SELECT count(*) FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L5'),(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5)`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID).Scan(&acceptedL4, &l5, &account, &settlements, &dispatches, &receipts)
	if err != nil || acceptedL4 != 1 || l5 != 0 || account != 0 || settlements != 3 || dispatches != 3 || receipts != 3 || calls.Load() != 3 {
		t.Fatal("three-turn persona totals", acceptedL4, l5, account, settlements, dispatches, receipts, calls.Load(), err)
	}
	var memoryID, learnedSource string
	err = f.author.pool.QueryRow(context.Background(), `SELECT memory_id,source_id FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L4' AND observer_id=$6`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, actor).Scan(&memoryID, &learnedSource)
	if err != nil {
		t.Fatal("actual L4 source", err)
	}
	readLearned := func(observer string) bool {
		scoped := platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID, ObserverID: observer}
		ms := memory.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}
		readable := false
		k, e := f.bootstrap.Within(context.Background(), scoped, func(ctx context.Context) error {
			_, e := f.author.config.Memory.ReadSourceBody(ctx, ms, learnedSource)
			if e == nil {
				readable = true
				return nil
			}
			if errors.Is(e, memory.ErrNotFound) || errors.Is(e, memory.ErrBlocked) {
				return nil
			}
			return e
		})
		if e != nil || k != platform.Committed {
			t.Fatal("learned source read", observer, k, e)
		}
		return readable
	}
	readMemory := func(observer string) bool {
		q := url.Values{"instanceId": {a.scope.InstanceID}, "branchId": {a.scope.BranchID}, "observerCharacterId": {observer}, "limit": {"100"}}
		page := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/memory-records?"+q.Encode(), "", ""), 200)
		for _, value := range page["records"].([]any) {
			item := value.(map[string]any)
			if item["memoryId"] == memoryID && item["layer"] == "l4_semantic" {
				return true
			}
		}
		return false
	}
	if !readMemory(actor) || readMemory(other) || !readLearned(actor) || readLearned(other) || readLearned("") || len(privateSources) != 3 {
		t.Fatal("L4 observer isolation")
	}
	q := url.Values{"instanceId": {a.scope.InstanceID}, "branchId": {a.scope.BranchID}, "observerCharacterId": {actor}, "limit": {"100"}}
	page := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/memory-records?"+q.Encode(), "", ""), 200)
	var revision any
	for _, value := range page["records"].([]any) {
		item := value.(map[string]any)
		if item["memoryId"] == memoryID {
			revision = item["revision"]
		}
	}
	if revision == nil {
		t.Fatal("L4 revision missing")
	}
	var purpose string
	err = f.author.pool.QueryRow(context.Background(), `SELECT purpose FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND memory_id=$6 AND disposition='accepted' AND layer='L4' AND view_kind='STORY_PERSONA'`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, memoryID).Scan(&purpose)
	if err != nil {
		t.Fatal("accepted persona purpose", err)
	}
	snapshot := func() string {
		var value string
		e := f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT revision FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_interaction.commit_receipts x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.dispatch_authorizations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.user_settlements x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3))::text`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID).Scan(&value)
		if e != nil {
			t.Fatal("original ledger snapshot", e)
		}
		return value
	}
	if afterLearning != nil {
		afterLearning(t, a, actor, inputSources, snapshot, calls)
		return
	}
	before := snapshot()
	base := "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/memories/" + memoryID + "/controls"
	requestBody := map[string]any{"schemaVersion": "1", "observerCharacterId": actor, "purpose": purpose, "kind": "forget", "expectedRevision": revision, "erasure": map[string]any{"selection": map[string]any{"kind": "sources", "sourceIds": []string{learnedSource}}, "includeDerivedAssets": true}}
	forget := privatePlaytestHTTPValue(t, f.player.call("POST", base, string(privatePlaytestJSON(t, requestBody)), "private_persona_forget_01"), 201)
	if forget["erasedSourceId"] != learnedSource || readMemory(actor) || readLearned(actor) {
		t.Fatal("forgotten private memory or source still readable", forget)
	}
	var suppressions, barriers int
	err = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.profile_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND observer_id=$6 AND source_id=$7 AND active),(SELECT count(*) FROM dreamecho_memory.profile_conclusion_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND observer_id=$6 AND layer='L4')`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, actor, learnedSource).Scan(&suppressions, &barriers)
	if err != nil || suppressions == 0 || barriers == 0 {
		t.Fatal("forget suppression", suppressions, barriers, err)
	}
	replay, err := lastLearner.Process(context.Background(), lastLocator)
	if err != nil || replay.Disposition != "terminal" || replay.Job.State != "COMPLETE" || readMemory(actor) || readLearned(actor) || readMemory(other) || readLearned(other) || snapshot() != before || calls.Load() != 3 {
		t.Fatal("terminal replay revived persona or changed original ledgers", replay.Disposition, err)
	}
}
