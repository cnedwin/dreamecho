//go:build integration

package postgres_test

import (
	"context"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"testing"
)

// Actual migrated PostgreSQL tests; no fake database or SQL text assertions.
// NOT_RUN by the worker. Shape validity itself is never a dispatch grant.
func actorUnsignedShapeFixture() (map[string]any, map[string]any) {
	id := func(k string) string { return "de_" + k + "_00000000000000000000000000" }
	h := digest("actor contract fixture")
	auth := map[string]any{"schemaVersion": "1", "protocol": "dreamecho.actor_private_planner.v1", "stage": "private_planner", "scope": map[string]any{"tenantId": id("tenant"), "instanceId": id("instance"), "branchId": id("branch")}, "turnId": id("turn"), "runId": id("run"), "actorCharacterId": id("character"), "sceneId": id("scene"), "worldRevision": 1, "dispatchId": id("dispatch"), "providerCallId": id("providercall"), "providerIdempotencyKey": "original-actor-call", "providerIdentity": "http-text:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "configurationHash": h, "routeHash": h, "planHash": h, "releaseHash": h, "roleConsentHash": h, "contextHash": h, "contextCanonicalHash": h, "manifestHash": h, "optionsHash": h, "executionFence": 1, "authorityGeneration": 1, "maxOutputTokens": 256, "supplierUpperBoundMinor": 10, "issuedAt": "2026-11-03T00:00:00Z", "expiresAt": "2026-11-03T00:01:00Z", "requestHash": h, "authorizationId": id("actorstageauth"), "outputRightsHash": h}
	return map[string]any{"schemaVersion": "1", "authorization": auth, "contextPack": map[string]any{}, "options": []any{}, "workingIntent": map[string]any{}}, map[string]any{"jobId": id("job"), "claimId": id("claim"), "workerId": id("worker"), "leaseGeneration": 1, "leaseServiceVersion": 1}
}
func TestActorPrivateUnsignedShapeRejectsPrivateTextInPersistedMetadata(t *testing.T) {
	f := newFixture(t, true)
	for _, mode := range []string{"closed_shape", "private_text", "proof_before_consumption", "numeric_string", "cross_protocol", "missing_current_input"} {
		t.Run(mode, func(t *testing.T) {
			request, job := actorUnsignedShapeFixture()
			a := request["authorization"].(map[string]any)
			switch mode {
			case "private_text":
				a["privateThought"] = "must never enter supplier authorization"
			case "proof_before_consumption":
				a["proof"] = "runtime-must-not-sign"
			case "numeric_string":
				a["maxOutputTokens"] = "256"
			case "cross_protocol":
				a["protocol"] = "dreamecho.actor_public_realizer.v1"
			case "missing_current_input":
				delete(request, "workingIntent")
			}
			raw, _ := json.Marshal(request)
			binding, _ := json.Marshal(job)
			f.tx(func(ctx context.Context) error {
				tx, e := platform.Session(ctx)
				if e != nil {
					return e
				}
				var valid bool
				if e = tx.QueryRow(ctx, `SELECT dreamecho_operations.actor_private_task_shape_v1($1::jsonb,$2::jsonb)`, string(raw), string(binding)).Scan(&valid); e != nil {
					return e
				}
				if valid != (mode == "closed_shape") {
					t.Fatalf("actual SQL closed task result: %s %v", mode, valid)
				}
				return nil
			})
		})
	}
}
