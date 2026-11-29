//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

func TestNativeEnginePublicStageDirectionsCommitWithOriginalReceipt(t *testing.T) {
	f, c, engine, v := nativeFixture(t, 0)
	result, e := engine.Process(context.Background(), f.scope, c.Identity)
	if e != nil || result.Knowledge != core.Committed || result.Snapshot.Receipt == nil {
		t.Fatal("actual stage pipeline did not commit", e)
	}
	body, e := f.service.ReadResult(context.Background(), f.scope, c.Identity)
	if e != nil || v.Validate("#/$defs/PresentationPlan", []byte(body.Text)) != nil {
		t.Fatal("actual delivery is not the canonical governed plan", e)
	}
	var plan struct {
		OrderedCues []struct {
			Type, CharacterID, SpeakerCharacterID, Expression, Gesture string
			Sequence, StartOffsetMs, DurationMs, Intensity             int
		}
		CompatibilityRequirements struct{ RequiredCueKinds []string }
	}
	if json.Unmarshal([]byte(body.Text), &plan) != nil || len(plan.OrderedCues) != 7 {
		t.Fatal("actual committed actor hints were not materialized", len(plan.OrderedCues))
	}
	if plan.OrderedCues[0].Type != "scene" {
		t.Fatal("first cue is not the scene")
	}
	for actor := range 2 {
		first := 1 + actor*3
		expression, gesture, dialogue := plan.OrderedCues[first], plan.OrderedCues[first+1], plan.OrderedCues[first+2]
		if expression.Type != "expression" || expression.Expression != "smile" || expression.Intensity != 67 || gesture.Type != "gesture" || gesture.Gesture != "nod" || gesture.Intensity != 67 || dialogue.Type != "dialogue" || expression.CharacterID != dialogue.SpeakerCharacterID || gesture.CharacterID != dialogue.SpeakerCharacterID || expression.StartOffsetMs != actor*3000 || gesture.StartOffsetMs != actor*3000 || dialogue.StartOffsetMs != actor*3000 || expression.DurationMs != 0 || gesture.DurationMs != 0 || dialogue.DurationMs != 3000 {
			t.Fatal("direction changed actor, dialogue timing or finite fixture semantics", actor)
		}
	}
	kinds := map[string]bool{}
	for _, kind := range plan.CompatibilityRequirements.RequiredCueKinds {
		kinds[kind] = true
	}
	if len(kinds) != 4 || !kinds["scene"] || !kinds["dialogue"] || !kinds["expression"] || !kinds["gesture"] {
		t.Fatal("plan did not declare the kinds it actually uses", kinds)
	}
	for index, cue := range plan.OrderedCues {
		if cue.Sequence != index {
			t.Fatal("cue sequence is not continuous")
		}
	}
	replay, e := engine.Process(context.Background(), f.scope, c.Identity)
	if e != nil || replay.Snapshot.Receipt == nil || !reflect.DeepEqual(replay.Snapshot.Receipt, result.Snapshot.Receipt) {
		t.Fatal("stage replay changed original receipt", e)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var dispatches, events, captures int
		var held, captured uint64
		e := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),(SELECT count(*) FROM dreamecho_world.events WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),(SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),(SELECT held_units FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),(SELECT captured_units FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.Identity.TurnID).Scan(&dispatches, &events, &captures, &held, &captured)
		if e == nil && (dispatches != 2 || events != 1 || captures != 1 || held != 0 || captured != 25) {
			t.Fatal("local stage decoration changed business accounting", dispatches, events, captures, held, captured)
		}
		return e
	})
}

// The provider calls and PostgreSQL are real. This explicit adversarial seam
// changes the returned candidate after the Python call, never its procurement.
type hostileStageRuntime struct {
	base core.RuntimeInvoker
	mode string
}

func (r hostileStageRuntime) Execute(ctx context.Context, permit *core.DispatchPermit) (core.RuntimeExecution, error) {
	out, e := r.base.Execute(ctx, permit)
	if e != nil || len(out.Proposals) != 1 {
		return out, e
	}
	var proposal map[string]any
	if json.Unmarshal(out.Proposals[0], &proposal) != nil {
		return out, core.ErrInvalid
	}
	items := proposal["items"].([]any)
	if r.mode == "duplicate" {
		for _, item := range items {
			if item.(map[string]any)["kind"] == "presentation_intent" {
				items = append(items, item)
				break
			}
		}
	} else if r.mode == "unpaired" {
		kept := []any{}
		for _, item := range items {
			if item.(map[string]any)["kind"] == "presentation_intent" {
				kept = append(kept, item)
			}
		}
		items = kept
	} else {
		for _, item := range items {
			if item.(map[string]any)["kind"] == "dialogue" {
				item.(map[string]any)["text"] = "Another syntactically valid line not approved by the loaded text policy."
			}
		}
	}
	proposal["items"] = items
	delete(proposal, "proposalDigest")
	raw, _ := json.Marshal(proposal)
	hash, e := wire.CanonicalHash(raw)
	if e != nil {
		return out, e
	}
	proposal["proposalDigest"] = hash
	out.Proposals[0], e = json.Marshal(proposal)
	return out, e
}

func TestNativeEngineStageInvalidHintsNeverPrepareOrCharge(t *testing.T) {
	for _, mode := range []string{"duplicate", "unpaired", "rejected_text"} {
		t.Run(mode, func(t *testing.T) {
			f, c, v := nativeBase(t)
			runtime := hostileStageRuntime{base: realPythonRuntimeWithFailure(t, v, 0), mode: mode}
			engine := newNativeEngine(t, f, runtime, v)
			result, _ := engine.Process(context.Background(), f.scope, c.Identity)
			if result.Snapshot.BusinessOutcome != "ABORTED" || result.Snapshot.HeldUnits != 0 || result.Snapshot.Prepared != nil {
				t.Fatal("known invalid stage output stayed prepared or held player funds", result.Snapshot.BusinessOutcome, result.Snapshot.HeldUnits, result.Snapshot.Prepared != nil)
			}
			f.tx(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				var events, dispatches int
				var held, captured, released uint64
				e := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_world.events WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),(SELECT held_units FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),(SELECT captured_units FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),(SELECT released_units FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.Identity.TurnID).Scan(&events, &dispatches, &held, &captured, &released)
				if e == nil && (events != 0 || dispatches != 2 || held != 0 || captured != 0 || released != 25) {
					t.Fatal("invalid stage candidate partially settled or purchased again", events, dispatches, held, captured, released)
				}
				return e
			})
		})
	}
}
