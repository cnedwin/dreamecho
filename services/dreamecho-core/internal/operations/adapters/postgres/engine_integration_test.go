//go:build integration

package postgres_test

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	candidates "dreamecho.local/core/internal/operations/adapters/candidate"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func nativeBase(t *testing.T) (*fixture, core.AcceptCommand, *wire.Validator) {
	t.Helper()
	f := newFixture(t, true)
	c := f.command("native-two-actors")
	f.accept(c)
	v := configureNativePipeline(t, f)
	return f, c, v
}

func configureNativePipeline(t *testing.T, f *fixture) *wire.Validator {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	decoder := candidates.NewDecoder(v)
	f.config.CandidateDecoder = decoder
	f.config.PresentationCompiler = presentation.NewCompiler(v, presentation.Config{DevelopmentFixture: true, ContentVersion: digest("original-fixture-content")})
	f.service = core.New(f.config)
	return v
}
func newNativeEngine(t *testing.T, f *fixture, runtime core.RuntimeInvoker, v *wire.Validator) *core.TurnEngine {
	t.Helper()
	decoder := candidates.NewDecoder(v)
	engine, e := core.NewTurnEngine(core.TurnEngineConfig{Coordinator: f.service, Runtime: runtime, Candidates: decoder, PolicyVersion: digest("engine-policy"), BudgetVersion: digest("engine-budget"), RouteHash: digest("fixture-route"), MaxContextBytes: 65536, Deadline: 15 * time.Second, PrepareStep: func(s core.RuntimeStepSnapshot, command core.DispatchCommand) (core.DispatchCommand, core.DispatchAssembler, memory.SourceManifest, error) {
		a, e := bridge.NewAssembler(v, []byte(strings.Repeat("k", 32)), bridge.StepInput{Context: s.Context, Input: s.Input, IntentJSON: s.IntentJSON, ProviderIdentity: "deterministic-fixture:test-only", ProviderIdempotencyKey: "provider-" + command.ProviderCallID, CostUpperBound: "0", CostCurrency: "USD", Lifetime: 90 * time.Second})
		if e != nil {
			return command, nil, memory.SourceManifest{}, e
		}
		return a.Bind(command), a, a.Manifest(), nil
	}})
	if e != nil {
		t.Fatal(e)
	}
	return engine
}
func nativeFixture(t *testing.T, failOrdinal int) (*fixture, core.AcceptCommand, *core.TurnEngine, *wire.Validator) {
	t.Helper()
	f, c, v := nativeBase(t)
	runtime := realPythonRuntimeWithFailure(t, v, failOrdinal)
	return f, c, newNativeEngine(t, f, runtime, v), v
}
func TestNativeEngineTwoActorsOnePaidCommit(t *testing.T) {
	f, c, engine, v := nativeFixture(t, 0)
	result, e := engine.Process(context.Background(), f.scope, c.Identity)
	if e != nil || result.Knowledge != core.Committed || result.Snapshot.Receipt == nil {
		t.Fatalf("native pipeline %+v %v", result, e)
	}
	if result.Snapshot.Receipt.CapturedUnits != 25 || result.Snapshot.HeldUnits != 0 || result.Snapshot.Receipt.WorldRevisionAfter != 1 {
		t.Fatal("receipt/charge mismatch")
	}
	body, e := f.service.ReadResult(context.Background(), f.scope, c.Identity)
	if e != nil || v.Validate("#/$defs/PresentationPlan", []byte(body.Text)) != nil {
		t.Fatal("no canonical governed presentation", e)
	}
	var plan struct {
		OrderedCues []struct{ Type, ApprovedText string }
	}
	json.Unmarshal([]byte(body.Text), &plan)
	dialogues := 0
	for _, cue := range plan.OrderedCues {
		if cue.Type == "dialogue" {
			dialogues++
			if cue.ApprovedText != "Development fixture response." {
				t.Fatal("unapproved text")
			}
		}
	}
	if dialogues != 2 {
		t.Fatalf("actor count %d", dialogues)
	}
	replay, e := engine.Process(context.Background(), f.scope, c.Identity)
	if e != nil || replay.Snapshot.Receipt == nil || *replay.Snapshot.Receipt != *result.Snapshot.Receipt {
		t.Fatal("original replay changed receipt", e)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var calls, events int
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1", c.Identity.TurnID).Scan(&calls); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_world.events WHERE turn_id=$1", c.Identity.TurnID).Scan(&events); e != nil {
			return e
		}
		if calls != 2 || events != 1 {
			t.Fatalf("duplicate call/worldwrite %d/%d", calls, events)
		}
		return nil
	})
	metadata, e := f.service.TerminalMetadata(context.Background(), f.scope, c.Identity)
	if e != nil {
		t.Fatal(e)
	}
	f.tx(func(ctx context.Context) error {
		return f.config.Memory.EraseSource(ctx, memory.Scope(f.scope), c.InputSourceID)
	})
	if _, e = f.service.ReadResult(context.Background(), f.scope, c.Identity); e == nil {
		t.Fatal("input erasure failed to hide downstream plan")
	}
	after, e := f.service.TerminalMetadata(context.Background(), f.scope, c.Identity)
	if e != nil || after != metadata {
		t.Fatal("erasure changed original accounting proof", e)
	}
}
func TestNativeEnginePartialActorFailureReleasesHold(t *testing.T) {
	f, c, engine, _ := nativeFixture(t, 2)
	result, e := engine.Process(context.Background(), f.scope, c.Identity)
	if e == nil || result.Knowledge != core.Committed || result.Snapshot.BusinessOutcome != "ABORTED" || result.Snapshot.AbortReceipt == nil || result.Snapshot.Receipt != nil || result.Snapshot.ReleasedUnits != 25 || result.Snapshot.HeldUnits != 0 || result.Snapshot.CapturedUnits != 0 {
		t.Fatalf("partial failure did not close original safely %+v %v", result, e)
	}
	f.tx(func(ctx context.Context) error {
		state, e := f.config.World.Read(ctx, world.Scope(f.scope))
		if e != nil {
			return e
		}
		branch, e := f.config.World.LockBranch(ctx, world.Scope(f.scope))
		if e != nil {
			return e
		}
		if state.Revision != 0 || branch.ActiveTurnID != "" {
			t.Fatal("partial actor success committed world effects")
		}
		wallet, e := f.config.Commerce.Wallet(ctx, commerce.Scope(f.scope), "CREDIT")
		if e != nil {
			return e
		}
		if wallet.Balance != 100 || wallet.Held != 0 || wallet.Available != 100 {
			t.Fatalf("partial failure charged player %+v", wallet)
		}
		tx, _ := platform.Session(ctx)
		var calls, events, commits int
		if e = tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1", c.Identity.TurnID).Scan(&calls); e != nil {
			return e
		}
		if e = tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_world.events WHERE turn_id=$1", c.Identity.TurnID).Scan(&events); e != nil {
			return e
		}
		if e = tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1", c.Identity.TurnID).Scan(&commits); e != nil {
			return e
		}
		if calls != 2 || events != 0 || commits != 0 {
			t.Fatalf("partial publication %d/%d/%d", calls, events, commits)
		}
		return nil
	})
}
