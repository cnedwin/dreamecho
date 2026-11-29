//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func TestNativeEngineThreeActorsCommitOnceOrDiscardAllOnThirdFailure(t *testing.T) {
	for _, thirdFails := range []bool{false, true} {
		name := "three-success"
		if thirdFails {
			name = "third-failure"
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, true)
			f.tx(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				_, err := tx.Exec(ctx, `INSERT INTO dreamecho_world.runtime_characters(tenant_id,principal_id,region,instance_id,branch_id,character_id,present) VALUES($1,$2,$3,$4,$5,$6,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID, f.id("character", "third"))
				return err
			})
			c := f.command("native-three-actors")
			f.accept(c)
			validator := configureNativePipeline(t, f)
			failOrdinal := 0
			if thirdFails {
				failOrdinal = 3
			}
			runtime := &countedRuntime{inner: realPythonRuntimeWithFailure(t, validator, failOrdinal)}
			engine := newNativeEngine(t, f, runtime, validator)
			result, err := engine.Process(context.Background(), f.scope, c.Identity)
			if runtime.calls.Load() != 3 || result.Knowledge != core.Committed || result.Snapshot.HeldUnits != 0 {
				t.Fatalf("three-actor original did not close: calls=%d %+v %v", runtime.calls.Load(), result, err)
			}
			if thirdFails {
				if err == nil || result.Snapshot.BusinessOutcome != "ABORTED" || result.Snapshot.AbortReceipt == nil || result.Snapshot.Receipt != nil || result.Snapshot.ReleasedUnits != 25 || result.Snapshot.CapturedUnits != 0 {
					t.Fatalf("partial triple was published or charged: %+v %v", result, err)
				}
				if _, err := f.service.ReadResult(context.Background(), f.scope, c.Identity); err == nil {
					t.Fatal("failed triple exposed earlier actors")
				}
			} else {
				if err != nil || result.Snapshot.Receipt == nil || result.Snapshot.CapturedUnits != 25 || result.Snapshot.ReleasedUnits != 0 {
					t.Fatalf("triple settlement: %+v %v", result, err)
				}
				body, err := f.service.ReadResult(context.Background(), f.scope, c.Identity)
				if err != nil || validator.Validate("#/$defs/PresentationPlan", []byte(body.Text)) != nil {
					t.Fatalf("no admitted triple plan: %v", err)
				}
				var plan struct {
					OrderedCues []struct{ Type, SpeakerCharacterID string }
				}
				if err := json.Unmarshal([]byte(body.Text), &plan); err != nil {
					t.Fatal(err)
				}
				speakers := map[string]bool{}
				for _, cue := range plan.OrderedCues {
					if cue.Type == "dialogue" {
						if speakers[cue.SpeakerCharacterID] {
							t.Fatal("actor repeated")
						}
						speakers[cue.SpeakerCharacterID] = true
					}
				}
				if len(speakers) != 3 {
					t.Fatalf("approved triple cast: %+v", speakers)
				}
				for _, expected := range []string{f.id("character", "a"), f.id("character", "b"), f.id("character", "third")} {
					if !speakers[expected] {
						t.Fatalf("approved dialogue changed speaker identity: %+v", speakers)
					}
				}
			}
			f.tx(func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				var calls, outcomes, events, commits, activePlans int
				err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_operations.dispatch_outcomes WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_world.events WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_memory.lineage_plans WHERE turn_id=$1 AND state='ACTIVE')`, c.Identity.TurnID).Scan(&calls, &outcomes, &events, &commits, &activePlans)
				if err != nil {
					return err
				}
				expected := 1
				if thirdFails {
					expected = 0
				}
				if calls != 3 || outcomes != 3 || events != expected || commits != expected || activePlans != 0 {
					t.Fatalf("triple durability: %d calls/%d outcomes/%d events/%d commits/%d active plans", calls, outcomes, events, commits, activePlans)
				}
				var settlements, captureTransactions, captureReceipts int
				var captured, released string
				if err := tx.QueryRow(ctx, `SELECT count(*),count(transaction_id),coalesce(sum(captured_units),0)::text,coalesce(sum(released_units),0)::text,(SELECT count(*) FROM dreamecho_commerce.receipts WHERE turn_id=$1) FROM dreamecho_commerce.user_settlements WHERE turn_id=$1`, c.Identity.TurnID).Scan(&settlements, &captureTransactions, &captured, &released, &captureReceipts); err != nil {
					return err
				}
				wantCaptured, wantReleased, wantBalance := "25", "0", "75"
				if thirdFails {
					wantCaptured, wantReleased, wantBalance = "0", "0", "100"
				}
				wallet, err := f.config.Commerce.Wallet(ctx, commerce.Scope(f.scope), "CREDIT")
				if err != nil {
					return err
				}
				if settlements != expected || captureTransactions != expected || captureReceipts != expected || captured != wantCaptured || released != wantReleased || wallet.Balance.String() != wantBalance || wallet.Held != 0 || wallet.Available.String() != wantBalance {
					t.Fatalf("triple accounting: settlements=%d captureTx=%d receipts=%d captured=%s released=%s wallet=%+v", settlements, captureTransactions, captureReceipts, captured, released, wallet)
				}
				var heldReservation, capturedReservation, releasedReservation string
				if err := tx.QueryRow(ctx, `SELECT held_units::text,captured_units::text,released_units::text FROM dreamecho_commerce.reservations WHERE turn_id=$1`, c.Identity.TurnID).Scan(&heldReservation, &capturedReservation, &releasedReservation); err != nil {
					return err
				}
				wantReservationRelease := "0"
				if thirdFails {
					wantReservationRelease = "25"
				}
				if heldReservation != "0" || capturedReservation != wantCaptured || releasedReservation != wantReservationRelease {
					t.Fatalf("triple original hold: held=%s captured=%s released=%s", heldReservation, capturedReservation, releasedReservation)
				}
				state, err := f.config.World.Read(ctx, world.Scope(f.scope))
				if err == nil && state.Revision != uint64(expected) {
					t.Fatalf("partial triple changed revision: %d", state.Revision)
				}
				return err
			})
			replay, replayErr := engine.Process(context.Background(), f.scope, c.Identity)
			if replayErr != nil || replay.Snapshot.BusinessOutcome != result.Snapshot.BusinessOutcome || runtime.calls.Load() != 3 {
				t.Fatalf("terminal triple reexecuted: %+v %v", replay, replayErr)
			}
		})
	}
}
