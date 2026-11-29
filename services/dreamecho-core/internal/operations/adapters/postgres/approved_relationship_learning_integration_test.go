//go:build integration

package postgres_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	memoryDB "dreamecho.local/core/internal/memory/adapters/postgres"
	memory "dreamecho.local/core/internal/memory/application/facade"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

func relationshipTextPythonRuntime(t *testing.T, v *wire.Validator, vendor string, maxTokens uint32) *bridge.Client {
	return configuredTextPythonRuntime(t, v, vendor, maxTokens, "legacy_v1")
}

func contentV2TextPythonRuntime(t *testing.T, v *wire.Validator, vendor string, maxTokens uint32) *bridge.Client {
	return configuredTextPythonRuntime(t, v, vendor, maxTokens, "content_only_v2")
}

func configuredTextPythonRuntime(t *testing.T, v *wire.Validator, vendor string, maxTokens uint32, contract string) *bridge.Client {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	providerRoot := os.Getenv("DREAMECHO_TEXT_PROVIDER_TEST_ROOT")
	if providerRoot == "" {
		providerRoot = root
	}
	python := os.Getenv("DREAMECHO_RUNTIME_TEST_PYTHON")
	if python == "" {
		python = filepath.Join(root, "work/d0-venv/Scripts/python.exe")
	}
	script := `import os,sys
if any(key.upper().startswith(('DREAMECHO_', 'PG', 'AWS_', 'OPENAI_', 'ANTHROPIC_', 'AZURE_')) for key in os.environ):
    print('environment_denied',flush=True);raise SystemExit(2)
from pathlib import Path
from datetime import datetime,timezone
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig,HttpTextProvider
from dreamecho_agent_runtime.model_adapters.deepseek_text import DeepSeekHttpTextProvider
from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig,create_server
validator=CanonicalValidator(Path(sys.argv[1])/'contracts/json-schema/dreamecho.schema.json')
v2=sys.argv[4]=='content_only_v2'
provider_class=DeepSeekHttpTextProvider if v2 else HttpTextProvider
provider=provider_class(HttpTextConfig(provider_identity='http-text:'+('e' if v2 else 'd')*64,endpoint=sys.argv[2]+'/v1/chat/completions',model='deepseek-flash' if v2 else 'text-model-1',credential_reference='local-fixture',max_output_tokens=int(sys.argv[3]),timeout_seconds=2,development_loopback=True,response_contract=sys.argv[4]),resolve_secret=lambda reference:'local-text-fixture-secret' if reference=='local-fixture' else None,validator=validator)
server=create_server(config=RuntimeHTTPConfig(host='127.0.0.1',port=0,mode='development-loopback',service_bearer='b'*32,authorization_hmac_key=b'k'*32),provider=provider,validator=validator,now=lambda:datetime.now(timezone.utc))
print(server.server_address[1],flush=True)
server.serve_forever()
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	child := exec.CommandContext(ctx, python, "-X", "utf8", "-u", "-c", script, root, vendor, strconv.FormatUint(uint64(maxTokens), 10), contract)
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		switch strings.ToUpper(key) {
		case "PATH", "SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "TEMP", "TMP", "USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE", "TZ":
			child.Env = append(child.Env, value)
		}
	}
	child.Env = append(child.Env, "PYTHONPATH="+filepath.Join(providerRoot, "services/dreamecho-agent-runtime/src"), "PYTHONDONTWRITEBYTECODE=1")
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	ports := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(stdout)
		if s.Scan() {
			ports <- s.Text()
		} else {
			ports <- ""
		}
	}()
	var port string
	select {
	case port = <-ports:
	case <-time.After(5 * time.Second):
		t.Fatal("real HTTP provider Runtime did not start within5s")
	}
	if port == "" || port == "environment_denied" {
		t.Fatal("real HTTP provider Runtime unavailable or inherited forbidden environment")
	}
	client, err := bridge.NewClient(bridge.ClientConfig{Endpoint: "http://127.0.0.1:" + port + "/internal/dreamecho/v1/runtime-executions", ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: 4 * time.Second}, v)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return client
}

func relationshipVendor(t *testing.T, sourceIDs []string) (*httptest.Server, *atomic.Int64) {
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
		directive, ok := pack["relationshipLearning"].(map[string]any)
		if !ok || directive["policyVersion"] != "dreamecho.relationship_learning.public_evidence.v1" {
			t.Error("missing relationship directive")
			w.WriteHeader(400)
			return
		}
		read := pack["readScope"].(map[string]any)
		items := []any{map[string]any{"kind": "dialogue", "speakerCharacterId": read["observerCharacterId"], "text": "Local HTTP provider candidate.", "audience": pack["outputAudience"], "sourceManifest": input["contributionManifest"]}}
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
			items = append(items, map[string]any{"kind": "memory_candidate", "layer": "l5_relationship", "observerCharacterId": directive["observerCharacterId"], "summary": "A tentative impression from observed interactions.", "evidenceGroupIds": groups, "sourceManifest": manifest})
		}
		content, _ := json.Marshal(map[string]any{"items": items})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "local-response-1", "object": "chat.completion", "created": 1, "model": "text-model-1", "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": string(content)}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 5, "total_tokens": 16}})
	}))
	t.Cleanup(server.Close)
	return server, calls
}

func TestApprovedRelationshipLearningActualPostgres(t *testing.T) {
	approvedRelationshipLearningFlow(t, 3, nil)
}

func approvedRelationshipLearningFlow(t *testing.T, quota int, afterLearning func(*testing.T, *authoredChoiceHTTP, string, []string, *core.MemoryLearningWorker, memory.LearningJobLocator, string, string, func() string, func(string) bool, func(string) bool)) {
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
	grant := f.grant(t, draft, "relationship_learning_grant_01")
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
		privatePlaytestHTTPValue(t, f.player.call("POST", path, string(privatePlaytestJSON(t, body)), "relationship_learning_enable_01"), 201)
	}
	var inputSources []string
	var totalCalls int64
	var lastLearner *core.MemoryLearningWorker
	var lastLocator memory.LearningJobLocator
	var callCounters []*atomic.Int64
	for i := 0; i < 3; i++ {
		sources := append([]string(nil), inputSources...)
		options := approvedPlayerTextOptions{MaxOutputTokens: 2048, RelationshipLearningPolicy: "dreamecho.relationship_learning.public_evidence.v1", QuotaLimit: quota, Revision: i, Label: "relationship_turn_" + strconv.Itoa(i), Initialize: i == 0, VendorFactory: func(t *testing.T) (*httptest.Server, *atomic.Int64) { return relationshipVendor(t, sources) }}
		turn := prepareApprovedRehearsalPlayerTextWithOptions(t, a, options)
		run := runApprovedRehearsalPlayerTextWithOptions(t, turn, options)
		if run.providerCalls.Load() != 1 {
			t.Fatal("one call per committed turn")
		}
		totalCalls += run.providerCalls.Load()
		callCounters = append(callCounters, run.providerCalls)
		var jobID, state string
		err := f.author.pool.QueryRow(context.Background(), `SELECT job_id,state FROM dreamecho_memory.learning_jobs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&jobID, &state)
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
			var disposition, reason, layer, view string
			err = f.author.pool.QueryRow(context.Background(), `SELECT disposition,reason,layer,view_kind FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID).Scan(&disposition, &reason, &layer, &view)
			if err != nil || layer != "L5" || view != "CHARACTER_PERSPECTIVE" || (i == 1 && (disposition != "held" || reason != "insufficient_evidence")) || (i == 2 && disposition != "accepted") {
				t.Fatal("relationship learning receipt", i, disposition, reason, layer, view, err)
			}
		}
		var actualL5, actualL4, actualAccount int
		err = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L5' AND observer_id=$6),(SELECT count(*) FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L4'),(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, actor).Scan(&actualL5, &actualL4, &actualAccount)
		expectedL5 := 0
		if i == 2 {
			expectedL5 = 1
		}
		if err != nil || actualL5 != expectedL5 || actualL4 != 0 || actualAccount != 0 {
			t.Fatal("actual L5/L4/account records", i, actualL5, actualL4, actualAccount, err)
		}
		var source string
		err = f.author.pool.QueryRow(context.Background(), `SELECT source_id FROM dreamecho_world.committed_experience_observations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7 AND experience_kind='player_input' AND observer_id=$8`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, turn.location.Identity.TurnID, turn.location.Identity.RunID, actor).Scan(&source)
		if err != nil {
			t.Fatal("actual player input source", err)
		}
		inputSources = append(inputSources, source)
		replay, err := learner.Process(context.Background(), locator)
		if err != nil || replay.Disposition != "terminal" || replay.Job.State != "COMPLETE" || run.providerCalls.Load() != 1 {
			t.Fatal("terminal replay", replay.Disposition, err)
		}
	}
	var l5, l4, account, settlements, dispatches, receipts int
	err := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L5' AND disposition='accepted'),(SELECT count(*) FROM dreamecho_memory.learning_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L4'),(SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5)`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID).Scan(&l5, &l4, &account, &settlements, &dispatches, &receipts)
	if err != nil || l5 != 1 || l4 != 0 || account != 0 || settlements != 3 || dispatches != 3 || receipts != 3 || totalCalls != 3 {
		t.Fatal("three-turn relationship totals", l5, l4, account, settlements, dispatches, receipts, totalCalls, err)
	}
	var memoryID, sourceID string
	err = f.author.pool.QueryRow(context.Background(), `SELECT memory_id,source_id FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND layer='L5' AND observer_id=$6`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, actor).Scan(&memoryID, &sourceID)
	if err != nil {
		t.Fatal("actual learned L5", err)
	}
	other := actors[1].(map[string]any)["characterId"].(string)
	if other == actor {
		t.Fatal("distinct observer required")
	}
	snapshot := func() string {
		var value string
		e := f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_interaction.commit_receipts x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.dispatch_authorizations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.user_settlements x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3))::text`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID).Scan(&value)
		if e != nil {
			t.Fatal("original financial snapshot", e)
		}
		return value
	}
	readSource := func(observer string) bool {
		scoped := platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID, ObserverID: observer}
		ms := memory.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}
		readable := false
		k, e := f.bootstrap.Within(context.Background(), scoped, func(ctx context.Context) error {
			_, e := f.author.config.Memory.ReadSourceBody(ctx, ms, sourceID)
			readable = e == nil
			if e != nil && !errors.Is(e, memory.ErrNotFound) {
				return e
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatal("read L5 source", observer, k, e)
		}
		return readable
	}
	readMemory := func(observer string) bool {
		q := url.Values{"instanceId": {a.scope.InstanceID}, "branchId": {a.scope.BranchID}, "observerCharacterId": {observer}, "limit": {"100"}}
		page := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/memory-records?"+q.Encode(), "", ""), 200)
		for _, v := range page["records"].([]any) {
			item := v.(map[string]any)
			if item["memoryId"] == memoryID && item["layer"] == "l5_relationship" {
				return true
			}
		}
		return false
	}
	profileBody := string(privatePlaytestJSON(t, map[string]any{"protocol": "dreamecho.story_profiles.v1", "observerCharacterId": actor}))
	profile := privatePlaytestHTTPValue(t, f.player.call("POST", storyProfilesHTTPPath(a), profileBody, ""), 200)
	if profile["kind"] != "ready" || !readSource(actor) || !readMemory(actor) || readSource(other) || readMemory(other) {
		t.Fatal("L5 observer isolation before revocation")
	}
	if afterLearning != nil {
		afterLearning(t, a, actor, inputSources, lastLearner, lastLocator, memoryID, sourceID, snapshot, readMemory, readSource)
		return
	}
	before := snapshot()
	tag := grant["receipt"].(map[string]any)["etag"].(string)
	privatePlaytestHTTPValue(t, contentRevisionCall(f.author, "POST", "/api/dreamecho/v1/private-playtest-grants/"+privatePlaytestGrantID(grant)+"/revocations", []byte(`{"reason":"owner_requested"}`), "relationship_learning_revoke_01", tag), 200)
	profile = privatePlaytestHTTPValue(t, f.player.call("POST", storyProfilesHTTPPath(a), profileBody, ""), 200)
	if profile["kind"] != "unavailable" || readSource(actor) || readMemory(actor) || readSource(other) || readMemory(other) {
		t.Fatal("revoked L5 or profile remained readable")
	}
	replay, e := lastLearner.Process(context.Background(), lastLocator)
	if e != nil || replay.Disposition != "terminal" || replay.Job.State != "COMPLETE" {
		t.Fatal("terminal post-revoke replay", replay.Disposition, e)
	}
	if readSource(actor) || readMemory(actor) || snapshot() != before {
		t.Fatal("replay revived L5 or changed originals")
	}
	for _, counter := range callCounters {
		if counter.Load() != 1 {
			t.Fatal("replay repeated supplier call")
		}
	}
}
