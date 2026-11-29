//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"testing"

	world "dreamecho.local/core/internal/world/application/facade"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

func TestCorePrivateAuthoredChoiceHTTPUnknownLaunchRecoversOneBoundBootstrap(t *testing.T) {
	a := newAuthoredChoiceHTTP(t)
	key := "authored_choice_unknown_launch_01"
	body := privatePlaytestJSON(t, a.request)
	a.f.fault.armWrite("launch", key)
	op := privatePlaytestUnknownOperation(t, a.f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+privatePlaytestGrantID(a.grant)+"/world-instances", string(body), key))
	if !a.f.fault.fired.Load() {
		t.Fatal("V2 unknown must follow actual committed owned World transaction")
	}
	a.f.fault.clear()
	fp, e := world.PlaytestCreationFingerprint(privatePlaytestGrantID(a.grant), body)
	if e != nil {
		t.Fatal(e)
	}
	query := map[string]any{"operationType": "playtest.world.create", "targetId": privatePlaytestGrantID(a.grant), "idempotencyKey": key, "requestFingerprint": fp}
	got := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/private-playtest-world-creation-read-queries", string(privatePlaytestJSON(t, query)), ""), 200)
	receipt := got["receipt"].(map[string]any)
	if receipt["operationId"] != op || got["entryView"].(map[string]any)["worldRevision"] != float64(0) {
		t.Fatal("actual unknown launch recovered a different original", got)
	}
	replay := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+privatePlaytestGrantID(a.grant)+"/world-instances", string(body), key), 201)
	if !bytes.Equal(privatePlaytestJSON(t, receipt), privatePlaytestJSON(t, replay["receipt"])) {
		t.Fatal("unknown original replay rewrote receipt")
	}
	instance := receipt["instance"].(map[string]any)["instanceId"].(string)
	var decisions, options, bindings, ingress, captures, dispatches int
	var captured []byte
	if e = a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*)FROM dreamecho_world.runtime_decisions WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.runtime_options WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.private_playtest_choice_bindings WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_memory.content_ingress_origins WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1),(SELECT client_capabilities_json FROM dreamecho_world.creation_receipts WHERE instance_id=$1)`, instance).Scan(&decisions, &options, &bindings, &ingress, &captures, &dispatches, &captured); e != nil || decisions != 1 || options != 2 || bindings != 1 || ingress != 1 || captures != 0 || dispatches != 0 {
		t.Fatal("unknown launch/recovery duplicated one-time bootstrap or purchased a turn", decisions, options, bindings, ingress, captures, dispatches, e)
	}
	expected, e := jsoncanonicalizer.Transform(privatePlaytestJSON(t, a.request["clientCapabilities"]))
	if e != nil || !bytes.Equal(captured, expected) {
		t.Fatal("V2 captured caps must be the exact request JCS, not an admitted boolean", e)
	}
}
