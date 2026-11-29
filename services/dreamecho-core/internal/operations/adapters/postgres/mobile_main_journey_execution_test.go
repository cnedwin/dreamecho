//go:build integration && !dreamecho_engineering

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type mobileJourneyCapture struct {
	mu             sync.Mutex
	paths          map[string]int
	memoryLedger   string
	snapshot       func() string
	readyForMemory func() bool
}
type mobileJourneyStatus struct {
	http.ResponseWriter
	status int
}

func (w *mobileJourneyStatus) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
		w.ResponseWriter.WriteHeader(code)
	}
}
func (w *mobileJourneyStatus) Write(raw []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(raw)
}
func (w *mobileJourneyStatus) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *mobileJourneyStatus) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func (c *mobileJourneyCapture) handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (strings.Contains(r.URL.Path, "/memories") || strings.Contains(r.URL.Path, "/story-profile")) && c.readyForMemory() {
			c.mu.Lock()
			if c.memoryLedger == "" {
				c.memoryLedger = c.snapshot()
			}
			c.mu.Unlock()
		}
		response := &mobileJourneyStatus{ResponseWriter: w}
		next.ServeHTTP(response, r)
		c.mu.Lock()
		c.paths[r.Method+" "+r.URL.Path+" "+http.StatusText(response.status)]++
		c.mu.Unlock()
	})
}

// Runs only when explicitly selected by the owned browser verification command.
// All content authoring, rehearsal, review, publication and memory controls are
// performed by the browser, not by this test's administrative initialization.
func TestMobileMainJourneyBrowserActualPostgres(t *testing.T) {
	runMobileMainJourney(t, true)
}

// A separately selected manual experiment is a disposable local session, never
// a substitute for the complete journey assertions in the acceptance test.
func TestDreamEchoLocalExperimentSession(t *testing.T) {
	if os.Getenv("DREAMECHO_LOCAL_EXPERIMENT_SESSION") != "1" {
		t.Skip("explicit manual experiment session required")
	}
	runMobileMainJourney(t, false)
}

func runMobileMainJourney(t *testing.T, requireCompleteJourney bool) {
	if os.Getenv("DREAMECHO_MAIN_JOURNEY_BROWSER") != "1" {
		t.Skip("explicit isolated browser journey required")
	}
	f, reviewer := newMobileJourneyFixture(t)
	initializeApprovedRehearsalPlayerPolicy(t, &authoredChoiceHTTP{f: f, scope: f.playerScope}, approvedPlayerTextOptions{MaxOutputTokens: 2048, PersonaLearningPolicy: "dreamecho.persona_learning.public_evidence_private_output.v1", QuotaLimit: 20})
	root, e := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	control := os.Getenv("DREAMECHO_MAIN_JOURNEY_CONTROL")
	if control == "" {
		control = filepath.Join(root, "work", "full-code-wave", "mobile-main-journey", "browser-attempt-01")
	}
	control, e = filepath.Abs(control)
	if e != nil {
		t.Fatal(e)
	}
	base := filepath.Join(root, "work", "full-code-wave", "mobile-main-journey")
	relative, e := filepath.Rel(base, control)
	if e != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		t.Fatal("control directory outside owned journey workspace")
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
	snapshot := func() string {
		var raw string
		e := f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_array(
   (SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY to_jsonb(x)::text),'[]'::jsonb)FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
   (SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY to_jsonb(x)::text),'[]'::jsonb)FROM dreamecho_commerce.reservations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
   (SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY to_jsonb(x)::text),'[]'::jsonb)FROM dreamecho_commerce.user_settlements x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
   (SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY to_jsonb(x)::text),'[]'::jsonb)FROM dreamecho_operations.dispatch_authorizations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3))::text`, f.playerScope.TenantID, f.playerScope.PrincipalID, f.playerScope.Region).Scan(&raw)
		if e != nil {
			return "snapshot_error"
		}
		return raw
	}
	capture := &mobileJourneyCapture{paths: map[string]int{}, snapshot: snapshot, readyForMemory: func() bool {
		var n int
		return f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.playerScope.TenantID, f.playerScope.PrincipalID, f.playerScope.Region).Scan(&n) == nil && n >= 4
	}}
	wait, closeHosts, e := mobileJourneyHosts(root, control, capture.handler(f.author.handler), bootstrap("authoring", f.author.scope.PrincipalID, 17, f.author.token), bootstrap("operations", f.author.id("principal", "approved-reviewer"), 31, reviewer.token), bootstrap("", f.playerScope.PrincipalID, 23, f.player.token))
	if e != nil {
		t.Fatal(e)
	}
	defer closeHosts()
	executor := newMobileJourneyExecutor(f)
	ctx, cancel := context.WithTimeout(context.Background(), 1080*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- wait(ctx) }()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	t.Log("Owned main journey hosts ready; metadata-only active.json contains local URLs and nonce")
	completed := false
	for !completed {
		select {
		case e := <-done:
			if e != nil {
				if !requireCompleteJourney && ctx.Err() != nil {
					completed = true
					continue
				}
				t.Fatal("browser handoff", e)
			}
			completed = true
		case <-ctx.Done():
			if !requireCompleteJourney {
				completed = true
				continue
			}
			t.Fatal("browser main journey deadline")
		case <-ticker.C:
			if e = executor.Tick(t); e != nil {
				t.Fatal("actual browser execution scheduler", e)
			}
			capture.mu.Lock()
			paths := make(map[string]int, len(capture.paths))
			for k, v := range capture.paths {
				paths[k] = v
			}
			capture.mu.Unlock()
			progress, _ := json.MarshalIndent(map[string]any{"processedOriginalTurns": executor.Processed, "providerCalls": executor.Calls, "phase": executor.LastPhase, "requests": paths}, "", "  ")
			if e = os.WriteFile(filepath.Join(control, "progress.json"), progress, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	if e = executor.Tick(t); e != nil {
		t.Fatal(e)
	}
	if !requireCompleteJourney {
		report, _ := json.MarshalIndent(map[string]any{"sessionClosed": true, "acceptance": "NOT_RUN", "provider": "local synthetic HTTP only", "providerCalls": executor.Calls, "processedOriginalTurns": executor.Processed}, "", "  ")
		if e = os.WriteFile(filepath.Join(control, "session-closed.json"), report, 0600); e != nil {
			t.Fatal(e)
		}
		return
	}
	capture.mu.Lock()
	before := capture.memoryLedger
	paths := capture.paths
	capture.mu.Unlock()
	var raw []byte
	e = f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_object(
 'roles',(SELECT count(*)FROM dreamecho_content.character_heads WHERE tenant_id=$1),
 'roleRevisions',(SELECT count(*)FROM dreamecho_content.character_revisions WHERE tenant_id=$1),
 'draftSnapshots',(SELECT count(*)FROM dreamecho_content.private_draft_snapshots WHERE tenant_id=$1),
 'draftRevisions',(SELECT coalesce(max(revision),0)FROM dreamecho_content.draft_revisions WHERE tenant_id=$1),
 'publications',(SELECT count(*)FROM dreamecho_content.publication_ugc_publications WHERE tenant_id=$1),
 'releases',(SELECT count(*)FROM dreamecho_content.approved_world_releases_v2 WHERE tenant_id=$1),
 'approvedEntries',(SELECT count(*)FROM dreamecho_world.approved_experiment_entries WHERE tenant_id=$1),
 'commits',(SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
 'admissions',(SELECT count(*)FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
 'settlements',(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
 'dispatches',(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND status='SUCCEEDED'),
 'memories',(SELECT count(*)FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
 'privatePersonaMemories',(SELECT count(*)FROM dreamecho_memory.records WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND layer='L4' AND subject_kind='STORY_PERSONA' AND observer_id IS NOT NULL),
 'corrections',(SELECT count(*)FROM dreamecho_memory.player_memory_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND command_kind='correct'),
 'forgets',(SELECT count(*)FROM dreamecho_memory.player_memory_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND command_kind='forget'),
 'erasedSources',(SELECT count(*)FROM dreamecho_memory.sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND lifecycle='ERASED'))`, f.playerScope.TenantID, f.playerScope.PrincipalID, f.playerScope.Region).Scan(&raw)
	if e != nil {
		t.Fatal("browser database evidence", e)
	}
	var facts map[string]int
	if json.Unmarshal(raw, &facts) != nil {
		t.Fatal("database facts")
	}
	if e = os.WriteFile(filepath.Join(control, "database-observed.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	if before == "" || before == "snapshot_error" || before != snapshot() {
		t.Fatal("memory control or reload not observed, or changed wallet/dispatch bytes", string(raw))
	}
	seen := map[string]bool{}
	for _, original := range executor.Originals {
		if seen[original.TurnID] {
			t.Fatal("executor redispatched an original", original.TurnID)
		}
		seen[original.TurnID] = true
		var commits, settlements, dispatches int
		e = f.author.pool.QueryRow(context.Background(), `SELECT
 (SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4 AND run_id=$5 AND commit_key=$6),
 (SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4 AND run_id=$5),
 (SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4 AND run_id=$5 AND status='SUCCEEDED')`, f.playerScope.TenantID, f.playerScope.PrincipalID, f.playerScope.Region, original.TurnID, original.RunID, original.CommitKey).Scan(&commits, &settlements, &dispatches)
		if e != nil || commits != 1 || settlements != 1 || dispatches != 1 {
			t.Fatal("original commitment, settlement and single dispatch mismatch", original.TurnID, commits, settlements, dispatches, e)
		}
	}
	if facts["roles"] < 1 || facts["roleRevisions"] < 2 || facts["draftSnapshots"] < 1 || facts["draftRevisions"] < 2 || facts["publications"] < 1 || facts["releases"] < 1 || facts["approvedEntries"] < 1 || facts["commits"] < 4 || facts["commits"] != facts["admissions"] || facts["commits"] != facts["settlements"] || int64(facts["dispatches"]) != executor.Calls || executor.Processed != facts["commits"] || facts["memories"] < 2 || facts["privatePersonaMemories"] < 1 || facts["corrections"] < 1 || facts["forgets"] < 1 || facts["erasedSources"] < 1 {
		t.Fatal("main journey incomplete", string(raw), executor.Processed, executor.Calls)
	}
	report, _ := json.MarshalIndent(map[string]any{"database": facts, "originals": executor.Originals, "originalCommitSettlementDispatchOnce": true, "providerCalls": executor.Calls, "processedOriginalTurns": executor.Processed, "memoryControlsNoFinancialOrDispatchChange": true, "requests": paths, "model": "local synthetic HTTP supplier; not paid-model quality"}, "", "  ")
	if e = os.WriteFile(filepath.Join(control, "database.json"), report, 0600); e != nil {
		t.Fatal(e)
	}
}
