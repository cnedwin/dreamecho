//go:build integration

package postgres_test

import (
	"bufio"
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func dispatchFixture(f *fixture, c core.AcceptCommand, label string) (*bridge.Assembler, core.DispatchCommand, *wire.Validator) {
	f.t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		f.t.Fatal(e)
	}
	validator, e := wire.NewValidator(raw)
	if e != nil {
		f.t.Fatal(e)
	}
	var compiled memory.CompiledContext
	var input memory.SourceContent
	f.tx(func(ctx context.Context) error {
		state, e := f.config.World.Read(ctx, world.Scope(f.scope))
		if e != nil {
			return e
		}
		compiled, e = f.config.Memory.Compile(ctx, memory.Scope(f.scope), memory.CompileCommand{ContextID: f.id("context", label), RunID: c.Identity.RunID, TurnID: c.Identity.TurnID, SceneID: state.SceneID, Role: "actor", Projection: "public", ObserverID: state.PresentCharacterIDs[0], Purpose: "character_response", PolicyVersion: digest("dispatch-policy"), BudgetVersion: digest("dispatch-budget"), ParticipantCharacterIDs: state.PresentCharacterIDs, World: memory.WorldPerception{SceneID: state.SceneID, WorldRevision: state.Revision, VisibleCharacterIDs: state.PresentCharacterIDs, VisibleItemIDs: []string{}, AllowedActions: []string{"say", "choose", "explore", "use_item"}, ObservationRefs: []string{}, Sources: []memory.SourceRef{}}, MaxBytes: 65536})
		if e != nil {
			return e
		}
		input, e = f.config.Memory.ReadSourceBody(ctx, memory.Scope(f.scope), c.InputSourceID)
		return e
	})
	assembler, e := bridge.NewAssembler(validator, []byte(strings.Repeat("k", 32)), bridge.StepInput{Context: compiled, Input: input, IntentJSON: c.IntentJSON, ProviderIdentity: "deterministic-fixture:test-only", ProviderIdempotencyKey: "provider-" + f.id("providercall", label), CostUpperBound: "0", CostCurrency: "USD", Lifetime: 90 * time.Second})
	if e != nil {
		f.t.Fatal(e)
	}
	command := assembler.Bind(core.DispatchCommand{Identity: c.Identity, DispatchID: f.id("dispatch", label), ProviderCallID: f.id("providercall", label), StepID: f.id("step", label), ConsumptionOperationID: f.id("operation", "consume"+label), RouteHash: digest("fixture-route"), PlanRevision: 1, CallAttempt: 1, Fence: 1, AuthorityGeneration: 1, ExpectedRevision: c.ExpectedRevision, BudgetKind: "NORMAL"})
	command.LineagePlan = &memory.LineagePlan{Identity: memory.LineagePlanIdentity{TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, CommitKey: c.Identity.CommitKey, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1}, CandidateSourceID: f.id("source", "dispatch-candidate"+c.Identity.TurnID), DeliverySourceID: f.id("source", "dispatch-delivery"+c.Identity.TurnID), ContextBindingHash: digest("dispatch-component-context-plan"), Sources: assembler.Manifest().Sources}
	return assembler, command, validator
}

func TestDispatchConsumesOriginalBudgetOnceAndNeverReopensLogicalStep(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("dispatch")
	f.accept(c)
	builder, command, _ := dispatchFixture(f, c, "first")
	result, e := f.service.AdmitDispatch(context.Background(), f.scope, command, builder)
	if e != nil || result.Knowledge != core.Committed || result.Permit == nil {
		t.Fatalf("admit: %+v %v", result, e)
	}
	payload, e := result.Permit.Consume()
	if e != nil || len(payload.Payload) == 0 {
		t.Fatal("missing acknowledged payload")
	}
	if _, e = result.Permit.Consume(); e == nil {
		t.Fatal("permit replayed")
	}
	replay := command
	replay.DispatchID = f.id("dispatch", "second")
	replay.ProviderCallID = f.id("providercall", "second")
	replay.ConsumptionOperationID = f.id("operation", "second")
	if r, e := f.service.AdmitDispatch(context.Background(), f.scope, replay, builder); e == nil || r.Permit != nil {
		t.Fatal("SENT allowed new purchase")
	}
	k, e := f.service.FinalizeDispatch(context.Background(), f.scope, core.DispatchOutcome{Identity: payload.Spec.Identity, DispatchID: payload.Spec.DispatchID, RequestHash: payload.Spec.RequestHash, Outcome: "SUCCEEDED", ResponseHash: digest("synthetic-known-response")})
	if e != nil || k != core.Committed {
		t.Fatal(e)
	}
	if r, e := f.service.AdmitDispatch(context.Background(), f.scope, replay, builder); e == nil || r.Permit != nil {
		t.Fatal("same logical actorstep repurchased after success")
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var used, rows int
		if e := tx.QueryRow(ctx, "SELECT normal_calls_used FROM dreamecho_interaction.turn_controls WHERE turn_id=$1", c.Identity.TurnID).Scan(&used); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1", c.Identity.TurnID).Scan(&rows); e != nil {
			return e
		}
		if used != 1 || rows != 1 {
			t.Fatalf("duplicate cost counters: %d %d", used, rows)
		}
		return nil
	})
}

func TestDispatchRequiresCompleteLineageBeforeConsumingAuthorization(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("missing-lineage-plan")
	f.accept(c)
	builder, command, _ := dispatchFixture(f, c, "no-plan")
	command.LineagePlan = nil
	result, err := f.service.AdmitDispatch(context.Background(), f.scope, command, builder)
	if err == nil || result.Knowledge != core.KnownNotCommitted || result.Permit != nil {
		t.Fatalf("unreserved dispatch acquired authority: %+v %v", result, err)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var consumed, rows int
		err := tx.QueryRow(ctx, "SELECT normal_calls_used FROM dreamecho_interaction.turn_controls WHERE turn_id=$1", c.Identity.TurnID).Scan(&consumed)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1", c.Identity.TurnID).Scan(&rows)
		if err == nil && (consumed != 0 || rows != 0) {
			t.Fatalf("missing plan consumed %d calls and %d authorizations", consumed, rows)
		}
		return err
	})
}
func TestConcurrentDispatchOnlyOneCanCrossBoundary(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("concurrent-dispatch")
	f.accept(c)
	builder, command, _ := dispatchFixture(f, c, "first")
	var wg sync.WaitGroup
	var successes atomic.Int64
	for n := 0; n < 12; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := f.service.AdmitDispatch(context.Background(), f.scope, command, builder)
			if e == nil && r.Knowledge == core.Committed && r.Permit != nil {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("successful dispatches=%d", successes.Load())
	}
}
func TestUnknownDispatchCommitAcknowledgementNeverIssuesPermit(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("unknown-dispatch")
	f.accept(c)
	builder, command, _ := dispatchFixture(f, c, "first")
	enabled := true
	config := f.config
	config.UnitOfWork = responseUnknown{f.config.UnitOfWork, &enabled}
	service := core.New(config)
	result, e := service.AdmitDispatch(context.Background(), f.scope, command, builder)
	if e == nil || result.Knowledge != core.Reconciling || result.Permit != nil {
		t.Fatalf("unknown ACK produced send permit: %+v %v", result, e)
	}
	if r, e := f.service.AdmitDispatch(context.Background(), f.scope, command, builder); e == nil || r.Permit != nil {
		t.Fatal("unknownACK repurchased")
	}
}
func TestStaleFenceAndErasedSourceDenyDispatch(t *testing.T) {
	for _, kind := range []string{"fence", "generation", "source", "working-input", "projection"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, false)
			c := f.command(kind)
			f.accept(c)
			builder, command, _ := dispatchFixture(f, c, "first")
			switch kind {
			case "fence":
				command.Fence = 2
			case "generation":
				command.AuthorityGeneration = 2
			case "source":
				f.tx(func(ctx context.Context) error {
					return f.config.Memory.EraseSource(ctx, memory.Scope(f.scope), c.InputSourceID)
				})
			case "working-input":
				command.WorkingInputSourceID = f.id("source", "substituted-current-input")
			case "projection":
				command.ProjectionScope.BranchID = f.id("branch", "other-projection")
			}
			r, e := f.service.AdmitDispatch(context.Background(), f.scope, command, builder)
			if e == nil || r.Permit != nil {
				t.Fatal("stale authority/source sent")
			}
		})
	}
}

func TestRealHTTPUnknownIsNeverRetriedAndBlocksFurtherDispatch(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("http-unknown")
	f.accept(c)
	builder, command, validator := dispatchFixture(f, c, "first")
	admission, e := f.service.AdmitDispatch(context.Background(), f.scope, command, builder)
	if e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Idempotency-Key") != "" {
			t.Error("retry-enabling idempotency header sent")
		}
		conn, _, e := w.(http.Hijacker).Hijack()
		if e == nil {
			_ = conn.Close()
		}
	}))
	defer server.Close()
	client, e := bridge.NewClient(bridge.ClientConfig{Endpoint: server.URL + "/internal/dreamecho/v1/runtime-executions", ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: time.Second}, validator)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	result, e := client.Execute(context.Background(), admission.Permit)
	if !errors.Is(e, bridge.ErrUnknown) || result.Outcome.Outcome != "UNKNOWN" || result.Outcome.ResponseHash != "" {
		t.Fatalf("unknown collapsed: %+v %v", result, e)
	}
	if _, e := client.Execute(context.Background(), admission.Permit); e == nil {
		t.Fatal("replayed consumed permit")
	}
	if calls.Load() != 1 {
		t.Fatalf("HTTP attempts=%d", calls.Load())
	}
	k, e := f.service.FinalizeDispatch(context.Background(), f.scope, result.Outcome)
	if k != domain.Committed || e != nil {
		t.Fatal(e)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var missing bool
		if e := tx.QueryRow(ctx, "SELECT response_hash IS NULL FROM dreamecho_operations.dispatch_outcomes WHERE dispatch_id=$1", command.DispatchID).Scan(&missing); e != nil {
			return e
		}
		if !missing {
			t.Fatal("HTTP loss fabricated response evidence")
		}
		return nil
	})
	next := command
	next.StepID = f.id("step", "next")
	next.DispatchID = f.id("dispatch", "next")
	next.ProviderCallID = f.id("providercall", "next")
	next.ConsumptionOperationID = f.id("operation", "next")
	if r, e := f.service.AdmitDispatch(context.Background(), f.scope, next, builder); e == nil || r.Permit != nil {
		t.Fatal("unknown provider allowed new call")
	}
}

func TestImmutableDispatchOutcomeAndSessionMetadata(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("metadata")
	c.SessionEpoch = 17
	f.accept(c)
	builder, command, _ := dispatchFixture(f, c, "first")
	admission, e := f.service.AdmitDispatch(context.Background(), f.scope, command, builder)
	if e != nil {
		t.Fatal(e)
	}
	payload, e := admission.Permit.Consume()
	if e != nil {
		t.Fatal(e)
	}
	outcome := core.DispatchOutcome{Identity: payload.Spec.Identity, DispatchID: payload.Spec.DispatchID, RequestHash: payload.Spec.RequestHash, Outcome: "FAILED", ResponseHash: digest("known-failure")}
	if _, e = f.service.FinalizeDispatch(context.Background(), f.scope, outcome); e != nil {
		t.Fatal(e)
	}
	if _, e = f.service.FinalizeDispatch(context.Background(), f.scope, outcome); e != nil {
		t.Fatal("exact finalization replay", e)
	}
	outcome.Outcome = "SUCCEEDED"
	if _, e = f.service.FinalizeDispatch(context.Background(), f.scope, outcome); e == nil {
		t.Fatal("failed call silently reclassified")
	}
	subject := f.scope
	subject.InstanceID = ""
	subject.BranchID = ""
	location, e := f.service.Locate(context.Background(), subject, c.Identity.RunID)
	if e != nil || location.SessionEpoch != 17 || location.CreatedAt.IsZero() || !location.CreatedAt.Equal(location.UpdatedAt) {
		t.Fatalf("original metadata not stable: %+v %v", location, e)
	}
	encoded, _ := json.Marshal(location)
	if strings.Contains(string(encoded), "hello") {
		t.Fatal("locator copiedprivatebody")
	}
}

func TestOriginalDispatchBudgetIsFourNormalPlusOneSharedExtra(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("budgets")
	f.accept(c)
	builder, original, _ := dispatchFixture(f, c, "first")
	admit := func(label, kind string) (core.DispatchAdmission, error) {
		command := original
		command.StepID = f.id("step", label)
		command.DispatchID = f.id("dispatch", label)
		command.ProviderCallID = f.id("providercall", label)
		command.ConsumptionOperationID = f.id("operation", label)
		command.BudgetKind = kind
		return f.service.AdmitDispatch(context.Background(), f.scope, command, builder)
	}
	finish := func(r core.DispatchAdmission) {
		t.Helper()
		payload, e := r.Permit.Consume()
		if e != nil {
			t.Fatal(e)
		}
		_, e = f.service.FinalizeDispatch(context.Background(), f.scope, core.DispatchOutcome{Identity: payload.Spec.Identity, DispatchID: payload.Spec.DispatchID, RequestHash: payload.Spec.RequestHash, Outcome: "FAILED", ResponseHash: digest("definitive-provider-failure")})
		if e != nil {
			t.Fatal(e)
		}
	}
	for n := 0; n < 4; n++ {
		r, e := admit(fmt.Sprint("normal-", n), "NORMAL")
		if e != nil || r.Permit == nil {
			t.Fatal(e)
		}
		finish(r)
	}
	if r, e := admit("normal-exhausted", "NORMAL"); e == nil || r.Permit != nil {
		t.Fatal("fifth normal purchase permitted")
	}
	r, e := admit("shared-extra", "EXTRA")
	if e != nil || r.Permit == nil {
		t.Fatal(e)
	}
	finish(r)
	if r, e := admit("shared-extra-exhausted", "EXTRA"); e == nil || r.Permit != nil {
		t.Fatal("second extra purchase permitted")
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var normal, extra int
		e := tx.QueryRow(ctx, "SELECT normal_calls_used,extra_calls_used FROM dreamecho_interaction.turn_controls WHERE turn_id=$1", c.Identity.TurnID).Scan(&normal, &extra)
		if normal != 4 || extra != 1 {
			t.Fatalf("originalbudget=%d+%d", normal, extra)
		}
		return e
	})
}

func realPythonRuntime(t *testing.T, validator *wire.Validator) *bridge.Client {
	return realPythonRuntimeWithFailure(t, validator, 0)
}

// The failure is inside a real synthetic provider behind Python HTTP, never a
// mocked Runtime response. Each helper owns one fresh isolated provider process.
func realPythonRuntimeWithFailure(t *testing.T, validator *wire.Validator, failOrdinal int) *bridge.Client {
	t.Helper()
	if failOrdinal < 0 || failOrdinal > 5 {
		t.Fatal("synthetic failure ordinal must be0..5")
	}
	root, e := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	python := os.Getenv("DREAMECHO_RUNTIME_TEST_PYTHON")
	if python == "" {
		python = filepath.Join(root, "work/d0-venv/Scripts/python.exe")
	}
	if _, e = os.Stat(python); e != nil {
		t.Fatal("real Runtime Python interpreter is required")
	}
	script := `import os,sys
if any(key.upper().startswith(('DREAMECHO_', 'PG', 'AWS_', 'OPENAI_', 'ANTHROPIC_', 'AZURE_')) for key in os.environ):
    print('dreamecho-test-runtime-environment-denied',flush=True)
    raise SystemExit(2)
from datetime import datetime,timezone
from pathlib import Path
import sys
from threading import Lock
from dreamecho_agent_runtime.execution.http_server import create_server,RuntimeHTTPConfig
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters import DeterministicFixtureProvider,ProviderFailure
root=Path(sys.argv[1])
fail_ordinal=int(sys.argv[2])
class FailureInjectedFixture(DeterministicFixtureProvider):
    def __init__(self):
        self.calls=0
        self.lock=Lock()
    def generate(self,request):
        with self.lock:
            self.calls+=1
            ordinal=self.calls
        if fail_ordinal and ordinal==fail_ordinal:
            raise ProviderFailure('synthetic_definitive_failure')
        return super().generate(request)
server=create_server(config=RuntimeHTTPConfig(host='127.0.0.1',port=0,mode='development-loopback',service_bearer='b'*32,authorization_hmac_key=b'k'*32),provider=FailureInjectedFixture(),validator=CanonicalValidator(root/'contracts/json-schema/dreamecho.schema.json'),now=lambda:datetime.now(timezone.utc))
print(server.server_address[1],flush=True)
server.serve_forever()
`
	childctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	child := exec.CommandContext(childctx, python, "-X", "utf8", "-u", "-c", script, root, strconv.Itoa(failOrdinal))
	// The actual Python fixture has the same credential boundary as production
	// hosting. Its parent tester needs the scratch DB; the AI subprocess does not.
	for _, entry := range os.Environ() {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(key) {
		case "PATH", "SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "TEMP", "TMP", "USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE", "TZ":
			child.Env = append(child.Env, entry)
		}
	}
	child.Env = append(child.Env, "PYTHONPATH="+filepath.Join(root, "services/dreamecho-agent-runtime/src"), "PYTHONDONTWRITEBYTECODE=1")
	stdout, e := child.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = child.Start(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	lines := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			lines <- scanner.Text()
		} else {
			lines <- ""
		}
	}()
	var port string
	select {
	case port = <-lines:
	case <-childctx.Done():
		t.Fatal("Runtime failed to start within20seconds")
	}
	if port == "" {
		t.Fatal("Runtime did not publish its loopback listener")
	}
	if port == "dreamecho-test-runtime-environment-denied" {
		t.Fatal("actual fixture Runtime received forbidden inherited credentials")
	}
	client, e := bridge.NewClient(bridge.ClientConfig{Endpoint: "http://127.0.0.1:" + port + "/internal/dreamecho/v1/runtime-executions", ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: 5 * time.Second}, validator)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(client.Close)
	return client
}

func TestRealGoToPythonRuntimeUsesDurablePermitAndAuthenticHMAC(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "fixture-only-parent-secret")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fixture-only-parent-secret")
	f := newFixture(t, false)
	c := f.command("python-runtime")
	f.accept(c)
	builder, command, validator := dispatchFixture(f, c, "first")
	client := realPythonRuntime(t, validator)
	admission, e := f.service.AdmitDispatch(context.Background(), f.scope, command, builder)
	if e != nil {
		t.Fatal(e)
	}
	result, e := client.Execute(context.Background(), admission.Permit)
	if e != nil || result.Status != "proposed" || len(result.Proposals) != 1 || !result.FixtureOnly || result.Outcome.Outcome != "SUCCEEDED" {
		t.Fatalf("actual PythonRuntime rejected Core proof: status=%s outcome=%s err=%v", result.Status, result.Outcome.Outcome, e)
	}
	var proposal struct {
		TurnID, RunID, StepID string
		Items                 []struct {
			Kind, Text, SpeakerCharacterID, Expression, Gesture string
			Intensity                                           int
		}
	}
	if json.Unmarshal(result.Proposals[0], &proposal) != nil || proposal.TurnID != c.Identity.TurnID || proposal.RunID != c.Identity.RunID || proposal.StepID != command.StepID || len(proposal.Items) != 2 || proposal.Items[0].Kind != "dialogue" || proposal.Items[0].Text != "Development fixture response." || proposal.Items[0].SpeakerCharacterID == "" || proposal.Items[1].Kind != "presentation_intent" || proposal.Items[1].SpeakerCharacterID != proposal.Items[0].SpeakerCharacterID || proposal.Items[1].Expression != "smile" || proposal.Items[1].Gesture != "nod" || proposal.Items[1].Intensity != 67 {
		t.Fatal("Runtime response did not preserve original execution identity and its bound finite stage hint")
	}
	if k, e := f.service.FinalizeDispatch(context.Background(), f.scope, result.Outcome); e != nil || k != core.Committed {
		t.Fatalf("knownRuntimeoutcome notdurable: %s %v", k, e)
	}
	if _, e := client.Execute(context.Background(), admission.Permit); e == nil {
		t.Fatal("actual Runtime request replayed")
	}
}
