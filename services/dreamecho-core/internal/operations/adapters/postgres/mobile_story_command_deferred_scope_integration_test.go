//go:build integration

package postgres_test

import (
	"context"
	"dreamecho.local/core/platform/wire"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"strings"
	"sync/atomic"
	"testing"

	memory "dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

// The command is created under the actual Core login with no outer observer;
// immediate constraint evaluation is only an in-transaction test instrument.
func TestStoryProfileDeferredCloseObserverAndLateRevocationActualPostgres(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(fmt.Sprintf("late_permission_%v", late), func(t *testing.T) {
			privatePersonaLearningFlow(t, 3, func(t *testing.T, a *authoredChoiceHTTP, actor string, _ []string, _ func() string, _ *atomic.Int64) {
				service := a.f.author.config.Memory
				query := mobileDeferredPersonaTarget(t, a, actor)
				path := "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/"
				preview := privatePlaytestHTTPValue(t, a.f.player.call("POST", path+"story-profile-command-target-queries", string(privatePlaytestJSON(t, query)), ""), 200)
				request := map[string]any{}
				for k, v := range query {
					request[k] = v
				}
				request["target"] = preview["target"]
				request["expectedAnnotationRevision"] = preview["annotationRevision"]
				request["action"] = "correct"
				request["statement"] = "I want to visit the library."
				raw := privatePlaytestJSON(t, request)
				s := memory.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}
				fp, err := memory.StoryProfileCommandFingerprint(s, raw)
				if err != nil {
					t.Fatal(err)
				}
				var scene string
				err = a.f.author.pool.QueryRow(context.Background(), `SELECT scene_id FROM dreamecho_world.committed_experience_observations WHERE (tenant_id,principal_id,region,instance_id,branch_id,observer_id)=($1,$2,$3,$4,$5,$6) LIMIT 1`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, actor).Scan(&scene)
				if err != nil {
					t.Fatal(err)
				}
				command := memory.StoryProfileCommand{OperationID: a.f.author.id("operation", "mobile-close-regression"), IdempotencyKey: "mobile_close_scope_original_01", RequestFingerprint: fp, SceneID: scene, RequestJSON: raw, SessionEpoch: 23, AuthorizationVersion: 1, SubjectExpiresAt: a.f.playerSubject.ExpiresAt}
				outer := platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
				var before, after, closed string
				var lateChecked, lateRejected bool
				knowledge, e := a.f.bootstrap.Within(context.Background(), outer, func(ctx context.Context) error {
					tx, _ := platform.Session(ctx)
					if e := tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&before); e != nil {
						return e
					}
					if _, e := service.ApplyStoryProfileCommand(ctx, s, command); e != nil {
						return e
					}
					if e := tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&after); e != nil {
						return e
					}
					if before != "" || after != "" {
						return fmt.Errorf("observer leaked before deferred close")
					}
					other := "de_character_" + strings.Repeat("0", 26)
					if other == actor {
						other = "de_character_" + strings.Repeat("1", 26)
					}
					if _, e := tx.Exec(ctx, `SAVEPOINT wrong_observer_check`); e != nil {
						return e
					}
					if _, e := tx.Exec(ctx, `SELECT set_config('dreamecho.test_actor',$1,true),set_config('dreamecho.test_other',$2,true),set_config('dreamecho.test_operation',$3,true)`, actor, other, command.OperationID); e != nil {
						return e
					}
					_, wrongErr := tx.Exec(ctx, `DO $scope$ DECLARE c dreamecho_memory.player_memory_commands%ROWTYPE; BEGIN PERFORM set_config('dreamecho.observer_id',current_setting('dreamecho.test_actor'),true); SELECT * INTO c FROM dreamecho_memory.player_memory_commands WHERE operation_id=current_setting('dreamecho.test_operation'); IF c.operation_id IS NULL THEN RAISE EXCEPTION 'command unavailable'; END IF; PERFORM set_config('dreamecho.observer_id',current_setting('dreamecho.test_other'),true); PERFORM dreamecho_memory.close_story_profile_command(c); END $scope$`)
					if _, e := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT wrong_observer_check`); e != nil {
						return e
					}
					var pgerr *pgconn.PgError
					if wrongErr == nil || !errors.As(wrongErr, &pgerr) || pgerr.Code != "42501" {
						return fmt.Errorf("different observer close was not denied: %v", wrongErr)
					}
					if late {
						primary := query["target"].(map[string]any)["primarySource"].(map[string]any)
						if e := platform.WithinObserver(ctx, actor, func(ctx context.Context) error {
							tag, e := tx.Exec(ctx, `UPDATE dreamecho_memory.source_grants SET valid_until=clock_timestamp()-interval '1 second' WHERE (tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,purpose,permission)=($1,$2,$3,$4,$5,$6,$7,$8,'generation.use')`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, primary["sourceId"], actor, query["purpose"])
							if e == nil && tag.RowsAffected() != 1 {
								return fmt.Errorf("expected one original grant")
							}
							return e
						}); e != nil {
							return e
						}
						lateChecked = true
					}
					if _, e := tx.Exec(ctx, `SET CONSTRAINTS dreamecho_memory.player_memory_command_closed IMMEDIATE`); e != nil {
						lateRejected = lateChecked
						return e
					}
					if e := tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&closed); e != nil {
						return e
					}
					if closed != "" {
						return fmt.Errorf("observer leaked after deferred close")
					}
					return nil
				})
				if !late && (e == nil && knowledge == platform.Committed) {
					_, priorErr := a.f.bootstrap.Within(context.Background(), outer, func(ctx context.Context) error {
						return platform.WithinObserver(ctx, actor, func(ctx context.Context) error {
							tx, _ := platform.Session(ctx)
							_, e := tx.Exec(ctx, `SELECT dreamecho_memory.close_story_profile_command(c) FROM dreamecho_memory.player_memory_commands c WHERE (tenant_id,principal_id,region,instance_id,branch_id,operation_id)=($1,$2,$3,$4,$5,$6)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, command.OperationID)
							return e
						})
					})
					var pgerr *pgconn.PgError
					if priorErr == nil || !errors.As(priorErr, &pgerr) || pgerr.Code != "42501" {
						t.Fatalf("prior transaction direct call was not denied: %v", priorErr)
					}
				}
				if late {
					var pgerr *pgconn.PgError
					if !lateChecked || !lateRejected || e == nil || knowledge == platform.Committed || !errors.As(e, &pgerr) || pgerr.Code != "23514" {
						t.Fatalf("late permission did not fail deferred close with 23514: %v", e)
					}
					return
				}
				if e != nil || knowledge != platform.Committed {
					t.Fatalf("deferred scoped close failed: %s %v", knowledge, e)
				}
			})
		})
	}
}

func mobileDeferredPersonaTarget(t *testing.T, a *authoredChoiceHTTP, actor string) map[string]any {
	t.Helper()
	path := "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/story-profile-queries"
	response := privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(privatePlaytestJSON(t, map[string]any{"protocol": "dreamecho.story_profiles.v1", "observerCharacterId": actor})), ""), 200)
	if response["kind"] != "ready" {
		t.Fatal("actual profile snapshot unavailable")
	}
	snap := response["snapshot"].(map[string]any)
	for _, item := range snap["evidence"].([]any) {
		evidence := item.(map[string]any)
		body := evidence["memory"].(map[string]any)
		if body["layer"] != "l4_semantic" {
			continue
		}
		fact := body["fact"].(map[string]any)
		if fact["subjectKind"] != "player_persona" {
			continue
		}
		primaryID, _ := evidence["primarySourceId"].(string)
		var primary map[string]any
		for _, source := range body["sourceManifest"].(map[string]any)["sources"].([]any) {
			ref := source.(map[string]any)
			if ref["sourceId"] == primaryID {
				primary = ref
				break
			}
		}
		if primary == nil {
			t.Fatal("profile primary missing")
		}
		hash, e := wire.CanonicalHash(privatePlaytestJSON(t, body))
		if e != nil {
			t.Fatal(e)
		}
		target := map[string]any{"memoryId": body["memoryId"], "memoryRevision": body["revision"], "originScope": body["scope"], "recordHash": hash, "primarySource": primary, "layer": body["layer"], "factId": fact["factId"], "factRevision": fact["revision"]}
		return map[string]any{"schemaVersion": "1", "protocol": "dreamecho.story_profile.command.v1", "observerCharacterId": actor, "purpose": fact["purpose"], "expectedWorldRevision": snap["worldRevision"], "target": target}
	}
	t.Fatal("learned STORY_PERSONA missing")
	return nil
}
