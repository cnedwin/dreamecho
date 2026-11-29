//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const recentV5Policy = "dreamecho.private_playtest.public_projection.v5"

// Real AUTHOR draft/grant and PLAYER launch. No admin-authored World
// certificate, copied receipt, synthetic XID or fabricated observation is used.
func newRecentV5HTTP(t *testing.T) *authoredChoiceHTTP {
	t.Helper()
	// Match cmd/api's committed-experience capture; no test-authored observation is inserted.
	f := newPrivatePlaytestHTTP(t, func(c *core.Config) { c.CommittedExperienceCaptureEnabled = true })
	var author map[string]any
	if json.Unmarshal(f.draftBody, &author) != nil {
		t.Fatal("author fixture")
	}
	definition := author["definition"].(map[string]any)
	definition["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "A public place.", "playerIdentity": "A visitor.", "rules": "Do not infer real account facts.", "opening": map[string]any{"narration": "At the beginning.", "lines": []any{}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	f.draftBody = privatePlaytestJSON(t, author)
	draft := f.draft(t)
	grant := f.grant(t, draft, "recent_v5_actual_grant_01")
	var request map[string]any
	if json.Unmarshal(f.launchBody(t), &request) != nil {
		t.Fatal("client capabilities")
	}
	caps := request["clientCapabilities"].(map[string]any)
	// V5 negotiates the authored-choice interface even for this text-only scenario.
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy, recentV5Policy}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	a := &authoredChoiceHTTP{f: f, draft: draft, grant: grant, request: request}
	a.launchWorld(t)
	a.seed(t)
	return a
}

func recentV5Turn(t *testing.T, a *authoredChoiceHTTP) *privatePlaytestHTTPTurn {
	t.Helper()
	intent := map[string]any{"type": "say", "text": "I do not agree. Only if they return tomorrow will I reconsider."}
	action := map[string]any{"branchId": a.scope.BranchID, "intent": intent, "expectedWorldRevision": 0, "privatePlaytestCompilerPolicy": recentV5Policy}
	quote := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "recent_v5_quote_01"), 201)
	command := map[string]any{"clientMessageId": a.f.author.id("clientmsg", "recent-v5"), "locale": a.request["locale"], "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": intent, "privatePlaytestCompilerPolicy": recentV5Policy}
	accepted := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(privatePlaytestJSON(t, command)), "recent_v5_turn_01"), 202)
	ctx := core.WithSubject(context.Background(), a.f.playerSubject, "PLAYER")
	location, err := a.f.coordinator.Locate(ctx, a.f.playerScope, accepted["runId"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return &privatePlaytestHTTPTurn{fixture: a.f, grant: a.grant, launch: a.launch, accepted: accepted, location: location, ctx: ctx}
}

func recentCounts(t *testing.T, a *authoredChoiceHTTP) (int, int, int) {
	t.Helper()
	var intents, admissions, permissions int
	err := a.f.author.pool.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_memory.recent_first_acquisitions WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_memory.recent_session_admissions WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_memory.source_changes c WHERE c.instance_id=$1 AND c.change_kind='PERMISSION'AND EXISTS(SELECT 1 FROM dreamecho_memory.recent_first_acquisitions x WHERE x.instance_id=c.instance_id AND x.source_id=c.source_id))`, a.scope.InstanceID).Scan(&intents, &admissions, &permissions)
	if err != nil {
		t.Fatal(err)
	}
	return intents, admissions, permissions
}

func recentCertificate(t *testing.T, a *authoredChoiceHTTP) memory.CommittedExperienceCertificate {
	t.Helper()
	var c memory.CommittedExperienceCertificate
	err := a.f.author.pool.QueryRow(context.Background(), `SELECT observation_id,observer_id,scene_id,turn_id,run_id,event_id,experience_kind,source_id,source_revision,content_hash,event_sequence,world_revision,occurred_at FROM dreamecho_world.committed_experience_observations WHERE instance_id=$1 AND experience_kind='player_input'ORDER BY observer_id LIMIT 1`, a.scope.InstanceID).Scan(&c.ObservationID, &c.ObserverID, &c.SceneID, &c.TurnID, &c.RunID, &c.EventID, &c.Kind, &c.Source.SourceID, &c.Source.SourceRevision, &c.Source.ContentHash, &c.EventSequence, &c.WorldRevision, &c.OccurredAt)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func recentScoped(a *authoredChoiceHTTP, actor string) platform.Scope {
	return platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID, ObserverID: actor}
}
func recentMemoryScope(a *authoredChoiceHTTP) memory.Scope {
	return memory.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}
}

func TestRecentV5FirstAcquisitionPreservesOriginalManifestAndDoesNotResurrect(t *testing.T) {
	a := newRecentV5HTTP(t)
	// This fixture opts in before accepting/sealing the turn. The other V5
	// cases retain the default disabled long-term setting and still admit L2.
	_, err := a.f.bootstrap.Within(context.Background(), recentScoped(a, ""), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `UPDATE dreamecho_memory.governance_controls SET learning_enabled=true WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	turn := recentV5Turn(t, a)
	// run includes a real governed presentation-read query after actual Core TxB.
	// Before this fix its first positive grant INSERT invalidates that read.
	plan := a.run(t, turn)
	intents, admissions, permissions := recentCounts(t, a)
	if intents != 8 || admissions != 8 || permissions != 0 {
		t.Fatalf("actual two-actor/two-artifact/two-purpose acquisition set: %d %d %d", intents, admissions, permissions)
	}
	c := recentCertificate(t, a)
	_, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, c.ObserverID), func(ctx context.Context) error {
		result, err := a.f.author.config.Memory.ProjectCommittedExperience(ctx, recentMemoryScope(a), c.ObserverID, c)
		if err == nil && result.Disposition != "complete" {
			t.Fatal("real async projection failed to reuse the complete thin acquisition", result)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, permissions = recentCounts(t, a)
	if permissions != 0 {
		t.Fatal("async promotion inserted a second permission set", permissions)
	}
	var manifestID string
	if err := a.f.author.pool.QueryRow(context.Background(), `SELECT source_manifest_id FROM dreamecho_interaction.prepared_commits WHERE turn_id=$1 AND run_id=$2`, c.TurnID, c.RunID).Scan(&manifestID); err != nil {
		t.Fatal(err)
	}
	var generationID string
	if err := a.f.author.pool.QueryRow(context.Background(), `SELECT generation_grant_id FROM dreamecho_memory.recent_first_acquisitions WHERE instance_id=$1 AND observation_id=$2 AND observer_id=$3 AND purpose='story_generation'`, a.scope.InstanceID, c.ObservationID, c.ObserverID).Scan(&generationID); err != nil {
		t.Fatal(err)
	}
	_, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, c.ObserverID), func(ctx context.Context) error {
		original, err := a.f.author.config.Memory.ReadManifest(ctx, recentMemoryScope(a), manifestID)
		if err != nil {
			return err
		}
		manifest := plan["sourceManifest"].(map[string]any)
		if original.Manifest.ManifestHash != manifest["manifestHash"] {
			t.Fatal("original sealed manifest was rewritten")
		}
		tx, _ := platform.Session(ctx)
		_, err = tx.Exec(ctx, `UPDATE dreamecho_memory.source_grants SET valid_until=clock_timestamp()WHERE record_id=$1`, generationID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, c.ObserverID), func(ctx context.Context) error {
		if _, err := a.f.author.config.Memory.ReadManifest(ctx, recentMemoryScope(a), manifestID); !errors.Is(err, memory.ErrConflict) {
			t.Fatalf("revocation did not invalidate strict original read: %v", err)
		}
		result, err := a.f.author.config.Memory.AdmitCommittedRecentExperience(ctx, recentMemoryScope(a), c.ObserverID, c)
		if err != nil {
			return err
		}
		if result.Disposition != "held" {
			t.Fatal("revoked grant was reacquired", result)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// A stale certificate and a copied XID cannot authorize another first set.
	k, err := a.f.bootstrap.Within(context.Background(), recentScoped(a, c.ObserverID), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_memory.recent_first_acquisitions SELECT * FROM dreamecho_memory.recent_first_acquisitions WHERE observation_id=$1 AND observer_id=$2 AND purpose='story_generation'`, c.ObservationID, c.ObserverID)
		return err
	})
	var pe *pgconn.PgError
	if k != platform.KnownNotCommitted || !errors.As(err, &pe) || pe.Code != "23514" {
		t.Fatalf("old XID reused for positive permission: %s %v", k, err)
	}
	k, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, c.ObserverID), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `UPDATE dreamecho_memory.source_grants SET valid_until='infinity'WHERE record_id=$1`, generationID)
		return err
	})
	if k != platform.KnownNotCommitted || !errors.As(err, &pe) || pe.Code != "23514" {
		t.Fatalf("revoked row restored through UPDATE: %s %v", k, err)
	}
	_, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, c.ObserverID), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `DELETE FROM dreamecho_memory.source_grants WHERE record_id=$1`, generationID)
		return err
	})
	if err != nil {
		t.Fatal("negative permission DELETE must remain possible", err)
	}
	_, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, c.ObserverID), func(ctx context.Context) error {
		result, err := a.f.author.config.Memory.AdmitCommittedRecentExperience(ctx, recentMemoryScope(a), c.ObserverID, c)
		if err != nil {
			return err
		}
		if result.Disposition != "held" {
			t.Fatal("deleted grant was recreated")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_memory.source_grants WHERE record_id=$1`, generationID).Scan(&count); err != nil || count != 0 {
		t.Fatal("deleted authorization resurrected", count, err)
	}
	_, _, permissions = recentCounts(t, a)
	if permissions != 2 {
		t.Fatal("revocation/delete failed to retain both permission changes", permissions)
	}
}

// The fault deletes a real first permission after the actual Core callback and
// before its real COMMIT. It never manufactures positive authority/evidence.
type recentIncompleteUOW struct {
	inner    ports.UnitOfWork
	observer string
	fired    atomic.Bool
	cause    error
}

func (u *recentIncompleteUOW) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	return u.inner.Within(ctx, s, func(ctx context.Context) error {
		if err := fn(ctx); err != nil {
			return err
		}
		tx, _ := platform.Session(ctx)
		var prior string
		if err := tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&prior); err != nil {
			return err
		}
		if prior != "" {
			return errors.New("fault requires public observer before narrowing")
		}
		var found bool
		err := platform.WithinObserver(ctx, u.observer, func(inner context.Context) error {
			var id string
			err := tx.QueryRow(inner, `SELECT disclosure_grant_id FROM dreamecho_memory.recent_first_acquisitions WHERE creation_xid=pg_current_xact_id() AND observer_id=$1 LIMIT 1`, u.observer).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			deleted, err := tx.Exec(inner, `DELETE FROM dreamecho_memory.disclosure_grants WHERE record_id=$1`, id)
			if err != nil {
				return err
			}
			if deleted.RowsAffected() != 1 {
				return errors.New("actual disclosure grant was not deleted")
			}
			found = true
			return nil
		})
		if err != nil || !found {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&prior); err != nil {
			return err
		}
		if prior != "" {
			return errors.New("fault failed to restore public observer")
		}
		u.fired.Store(true)
		_, err = tx.Exec(ctx, `SET CONSTRAINTS dreamecho_memory.first_acquisition_closed IMMEDIATE`)
		u.cause = err
		return err
	})
}
func TestRecentV5IncompleteFourPermissionsRollsBackActualCoreCommit(t *testing.T) {
	a := newRecentV5HTTP(t)
	entry := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", ""), 200)
	audience := entry["outputAudience"].(map[string]any)["participantCharacterIds"].([]any)
	if len(audience) == 0 {
		t.Fatal("actual entry has no audience")
	}
	observer := audience[0].(string)
	turn := recentV5Turn(t, a)
	fault := &recentIncompleteUOW{inner: a.f.fault.inner, observer: observer}
	a.f.fault.inner = fault
	result, err := turn.engine(t, realPythonRuntime(t, a.f.validator)).Process(turn.ctx, turn.location.Scope, core.Identity(turn.location.Identity))
	var pe *pgconn.PgError
	if !fault.fired.Load() || !errors.As(fault.cause, &pe) || pe.Code != "23514" || err == nil || result.Knowledge == core.Committed {
		t.Fatalf("incomplete actual TxB escaped its deferred closure: %t %v %+v %v", fault.fired.Load(), fault.cause, result, err)
	}
	intents, admissions, _ := recentCounts(t, a)
	if intents != 0 || admissions != 0 {
		t.Fatal("failed actual first acquisition left partial committed rows", intents, admissions)
	}
}

func TestRecentV5ConcurrentRetriesDoNotInsertPermissionsAgain(t *testing.T) {
	a := newRecentV5HTTP(t)
	turn := recentV5Turn(t, a)
	a.run(t, turn)
	c := recentCertificate(t, a)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for n := 0; n < 2; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := a.f.bootstrap.Within(context.Background(), recentScoped(a, c.ObserverID), func(ctx context.Context) error {
				result, err := a.f.author.config.Memory.AdmitCommittedRecentExperience(ctx, recentMemoryScope(a), c.ObserverID, c)
				if err == nil && result.Disposition != "admitted" {
					return errors.New("complete actual acquisition was not reused")
				}
				return err
			})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	intents, admissions, permissions := recentCounts(t, a)
	if intents != 8 || admissions != 8 || permissions != 0 {
		t.Fatal("concurrent retry changed original first-set identities or permissions", intents, admissions, permissions)
	}
}
