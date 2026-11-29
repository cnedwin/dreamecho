//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// This exercises one actual private governed turn, without asserting public-release
// or default-policy L4/L5 learning acceptance.
func TestStoryDeliveryCommittedMemoryCorrectionForgetActualPostgres(t *testing.T) {
	a := newRecentV5HTTP(t)
	for _, input := range []string{"whole-source evidence", "只在明天之后再考虑。🌙"} {
		var hash string
		err := a.f.author.pool.QueryRow(context.Background(), `SELECT encode(pg_catalog.sha256(pg_catalog.convert_to($1::text,'UTF8')),'hex')`, input).Scan(&hash)
		if err != nil || hash != fmt.Sprintf("%x", sha256.Sum256([]byte(input))) {
			t.Fatal("PostgreSQL whole-source UTF-8 hash differs from Go", err)
		}
	}
	var gateOwner string
	var definer, coreExecute, publicExecute, runtimeExecute, discoveryExecute bool
	err := a.f.author.pool.QueryRow(context.Background(), `SELECT pg_get_userbyid(p.proowner),p.prosecdef,
 has_function_privilege('dreamecho_core',p.oid,'EXECUTE'),
 EXISTS(SELECT 1 FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) x WHERE x.grantee=0 AND x.privilege_type='EXECUTE'),
 has_function_privilege('dreamecho_runtime',p.oid,'EXECUTE'),has_function_privilege('dreamecho_job_discovery',p.oid,'EXECUTE')
 FROM pg_proc p WHERE p.oid='dreamecho_world.assert_approved_story_v2(text,text,text,text,text,boolean)'::regprocedure`).Scan(&gateOwner, &definer, &coreExecute, &publicExecute, &runtimeExecute, &discoveryExecute)
	if err != nil || gateOwner != "dreamecho_publication_gate" || !definer || !coreExecute || publicExecute || runtimeExecute || discoveryExecute {
		t.Fatalf("approved V2 gate ACL/owner changed: %s %v %v/%v/%v/%v %v", gateOwner, definer, coreExecute, publicExecute, runtimeExecute, discoveryExecute, err)
	}
	var retirementOwner string
	var predicateExecute, unsafeOwner, coreOwnerMember bool
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT pg_get_userbyid(p.proowner),p.prosecdef,
 has_function_privilege('dreamecho_core',p.oid,'EXECUTE'),
 EXISTS(SELECT 1 FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) x WHERE x.grantee=0 AND x.privilege_type='EXECUTE'),
 has_function_privilege('dreamecho_runtime',p.oid,'EXECUTE'),has_function_privilege('dreamecho_job_discovery',p.oid,'EXECUTE'),
 has_function_privilege('dreamecho_core','dreamecho_memory.correction_retirement_matches(text,text,text,text,text,text,text,text,bigint,bigint)','EXECUTE'),
 r.rolcanlogin OR r.rolsuper OR r.rolbypassrls,
 pg_has_role('dreamecho_core',r.rolname,'MEMBER')
 FROM pg_proc p JOIN pg_roles r ON r.oid=p.proowner
 WHERE p.oid='dreamecho_memory.retire_player_corrected_memory(text,text,text,text,text,text,text)'::regprocedure`).Scan(&retirementOwner, &definer, &coreExecute, &publicExecute, &runtimeExecute, &discoveryExecute, &predicateExecute, &unsafeOwner, &coreOwnerMember)
	if err != nil || retirementOwner != "dreamecho_migration_owner" || !definer || !coreExecute || publicExecute || runtimeExecute || discoveryExecute || predicateExecute || unsafeOwner || coreOwnerMember {
		t.Fatal("correction retirement owner/ACL is unsafe", err)
	}
	var forced int
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_class WHERE oid IN('dreamecho_memory.records'::regclass,'dreamecho_memory.player_memory_commands'::regclass) AND relrowsecurity AND relforcerowsecurity`).Scan(&forced)
	if err != nil || forced != 2 {
		t.Fatal("memory control FORCE RLS missing", forced, err)
	}
	_, err = a.f.author.loginPool.Exec(context.Background(), `SELECT dreamecho_world.assert_approved_story_v2($1,$2,$3,$4,$5,true)`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID)
	var denied *pgconn.PgError
	if !errors.As(err, &denied) || denied.Code != "42501" {
		t.Fatal("approved gate admitted an unscoped Core caller", err)
	}
	_, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, ""), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.governance_controls SET learning_enabled=true WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	turn := recentV5Turn(t, a)
	a.run(t, turn)
	cert := recentCertificate(t, a)
	_, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, cert.ObserverID), func(ctx context.Context) error {
		result, e := a.f.author.config.Memory.ProjectCommittedExperience(ctx, recentMemoryScope(a), cert.ObserverID, cert)
		if e == nil && result.Disposition != "complete" {
			t.Fatalf("projection incomplete: %+v", result)
		}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	var memoryID string
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT memory_id FROM dreamecho_memory.committed_experience_memories WHERE instance_id=$1 AND branch_id=$2 AND observation_id=$3 AND observer_id=$4 AND purpose='story_generation'`, a.scope.InstanceID, a.scope.BranchID, cert.ObservationID, cert.ObserverID).Scan(&memoryID)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/dreamecho/v1/world-instances/" + a.scope.InstanceID + "/branches/" + a.scope.BranchID + "/memories/" + memoryID + "/"
	q := url.Values{"instanceId": {a.scope.InstanceID}, "branchId": {a.scope.BranchID}, "observerCharacterId": {cert.ObserverID}, "limit": {"100"}}
	list := func() map[string]any {
		return privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/memory-records?"+q.Encode(), "", ""), 200)
	}
	find := func(page map[string]any, id string) map[string]any {
		for _, item := range page["records"].([]any) {
			r := item.(map[string]any)
			if r["memoryId"] == id {
				return r
			}
		}
		return nil
	}
	original := find(list(), memoryID)
	if original == nil || original["layer"] != "l3_episodic" || original["schemaVersion"] != "2" || original["observationId"] != cert.ObservationID {
		t.Fatal("committed L3 not visible", original)
	}
	findSource := func(record map[string]any, id string) map[string]any {
		for _, raw := range record["sourceManifest"].(map[string]any)["sources"].([]any) {
			ref := raw.(map[string]any)
			if ref["sourceId"] == id {
				return ref
			}
		}
		t.Fatal("source absent from manifest", id)
		return nil
	}
	source := findSource(original, cert.Source.SourceID)
	sourceQuery := map[string]any{"schemaVersion": "1", "observerCharacterId": cert.ObserverID, "source": source}
	readSource := func() map[string]any {
		return privatePlaytestHTTPValue(t, a.f.player.call("POST", base+"source-queries", string(privatePlaytestJSON(t, sourceQuery)), ""), 200)
	}
	first := readSource()
	if first["kind"] != "available" || !strings.Contains(first["text"].(string), "Only if they return tomorrow") {
		t.Fatal("committed source unavailable", first)
	}
	snapshot := func() string {
		t.Helper()
		var value string
		err := a.f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_array(
			(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_world.events x WHERE instance_id=$1),
			(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.user_settlements x WHERE instance_id=$1),
			(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE instance_id=$1))::text`, a.scope.InstanceID).Scan(&value)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	beforeSnapshot := snapshot()
	before := openingMutationCounts(t, a)
	assertCannotRetire := func(operation, actor string) {
		t.Helper()
		_, e := a.f.bootstrap.Within(context.Background(), recentScoped(a, cert.ObserverID), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var retired bool
			err := tx.QueryRow(ctx, `SELECT dreamecho_memory.retire_player_corrected_memory($1,$2,$3,$4,$5,$6,$7)`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, operation, actor).Scan(&retired)
			if err == nil && retired {
				t.Fatal("retirement accepted missing/stale command or mismatched observer")
			}
			return err
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	assertCannotRetire(a.f.author.id("operation", "absent-correction"), cert.ObserverID)
	var eventBefore string
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT to_jsonb(e)::text FROM dreamecho_world.events e WHERE instance_id=$1 AND event_id=$2`, a.scope.InstanceID, cert.EventID).Scan(&eventBefore)
	if err != nil {
		t.Fatal(err)
	}
	text := "I meant I might reconsider only after tomorrow."
	correct := map[string]any{"schemaVersion": "1", "observerCharacterId": cert.ObserverID, "purpose": "story_generation", "kind": "correct", "correction": map[string]any{"memoryId": memoryID, "expectedRevision": original["revision"], "correction": text, "reason": "inaccurate"}}
	receipt := privatePlaytestHTTPValue(t, a.f.player.call("POST", base+"controls", string(privatePlaytestJSON(t, correct)), "story_delivery_memory_correct_01"), 201)
	replacement, ok := receipt["replacementMemoryId"].(string)
	if !ok || replacement == "" {
		t.Fatal("missing correction replacement", receipt)
	}
	corrected := find(list(), replacement)
	if corrected == nil || !strings.Contains(fmt.Sprint(corrected["eventSummary"]), text) {
		t.Fatal("corrected L3 not visible", corrected)
	}
	assertCannotRetire(receipt["operationId"].(string), cert.ObserverID)
	assertCannotRetire(receipt["operationId"].(string), a.f.author.id("character", "different-observer"))
	_, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, cert.ObserverID), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var oldVisible, replacementVisible int
		if e := tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE memory_id=$1),count(*) FILTER(WHERE memory_id=$2) FROM dreamecho_memory.records WHERE memory_id IN($1,$2)`, memoryID, replacement).Scan(&oldVisible, &replacementVisible); e != nil {
			return e
		}
		if oldVisible != 0 || replacementVisible != 1 {
			t.Fatal("Core current-record RLS widened during correction", oldVisible, replacementVisible)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	correctionRef := findSource(corrected, receipt["correctionSource"].(map[string]any)["sourceId"].(string))
	correctionQuery := map[string]any{"schemaVersion": "1", "observerCharacterId": cert.ObserverID, "source": correctionRef}
	correctionRead := privatePlaytestHTTPValue(t, a.f.player.call("POST", base+"source-queries", string(privatePlaytestJSON(t, correctionQuery)), ""), 200)
	if correctionRead["kind"] != "available" || !strings.Contains(fmt.Sprint(correctionRead["text"]), text) {
		t.Fatal("correction source unavailable", correctionRead)
	}
	var otherActor string
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT observer_id FROM dreamecho_world.committed_experience_observations WHERE instance_id=$1 AND branch_id=$2 AND observer_id<>$3 LIMIT 1`, a.scope.InstanceID, a.scope.BranchID, cert.ObserverID).Scan(&otherActor)
	if err != nil {
		t.Fatal("actual second observer missing", err)
	}
	otherQuery := map[string]any{"schemaVersion": "1", "observerCharacterId": otherActor, "source": correctionRef}
	otherRead := privatePlaytestHTTPValue(t, a.f.player.call("POST", base+"source-queries", string(privatePlaytestJSON(t, otherQuery)), ""), 200)
	if otherRead["kind"] != "unavailable" || strings.Contains(fmt.Sprint(otherRead), text) {
		t.Fatal("private correction crossed observer boundary", otherRead)
	}
	var lineage int
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.player_memory_correction_groups WHERE instance_id=$1 AND operation_id=$2 AND observer_id=$3`, a.scope.InstanceID, receipt["operationId"], cert.ObserverID).Scan(&lineage)
	if err != nil || lineage == 0 {
		t.Fatal("correction lineage missing", lineage, err)
	}
	forget := map[string]any{"schemaVersion": "1", "observerCharacterId": cert.ObserverID, "purpose": "story_generation", "kind": "forget", "expectedRevision": receipt["revision"], "erasure": map[string]any{"selection": map[string]any{"kind": "sources", "sourceIds": []string{cert.Source.SourceID}}, "includeDerivedAssets": true}}
	erased := privatePlaytestHTTPValue(t, a.f.player.call("POST", base+"controls", string(privatePlaytestJSON(t, forget)), "story_delivery_memory_forget_01"), 201)
	if erased["erasedSourceId"] != cert.Source.SourceID {
		t.Fatal("wrong erased source", erased)
	}
	if got := readSource(); got["kind"] != "unavailable" {
		t.Fatal("forgotten source still readable", got)
	}
	page := list()
	if find(page, memoryID) != nil || find(page, replacement) != nil || strings.Contains(fmt.Sprint(page), text) {
		t.Fatal("forgotten memory resurfaced", page)
	}
	_, err = a.f.bootstrap.Within(context.Background(), recentScoped(a, cert.ObserverID), func(ctx context.Context) error {
		result, e := a.f.author.config.Memory.ProjectCommittedExperience(ctx, recentMemoryScope(a), cert.ObserverID, cert)
		if e == nil && result.Disposition == "complete" {
			t.Fatal("erased source was projected again", result)
		}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := readSource(); got["kind"] != "unavailable" {
		t.Fatal("reprojection exposed erased source", got)
	}
	if afterSnapshot := snapshot(); afterSnapshot != beforeSnapshot {
		t.Fatal("World events or named ledger rows changed")
	}
	after := openingMutationCounts(t, a)
	for _, i := range []int{0, 1, 2, 4, 5} {
		if before[i] != after[i] {
			t.Fatal("turn/world/ledger counts changed", before, after)
		}
	}
	var eventAfter string
	err = a.f.author.pool.QueryRow(context.Background(), `SELECT to_jsonb(e)::text FROM dreamecho_world.events e WHERE instance_id=$1 AND event_id=$2`, a.scope.InstanceID, cert.EventID).Scan(&eventAfter)
	if err != nil || !reflect.DeepEqual(eventBefore, eventAfter) {
		t.Fatal("World event changed", err)
	}
}
