//go:build integration

package postgres_test

import (
	"context"
	"testing"
)

// V5's genuine original entry and HTTP fork must retain exact actor metadata.
// This is a fork-binding component test, not a continuation or A14 acceptance.
func TestForkV5ActorBindingsActualPostgres(t *testing.T) {
	a := newRecentV5HTTP(t)
	s := a.scope
	ctx := context.Background()
	var original int
	err := a.f.author.pool.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.content_ingress_actor_bindings x JOIN dreamecho_memory.content_ingress_origins o USING(tenant_id,principal_id,region,instance_id,branch_id,source_id) WHERE (x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5) AND x.observer_id IS NOT NULL AND x.initial_scene_id IS NOT NULL AND x.observation_id IS NOT NULL`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&original)
	if err != nil || original == 0 {
		t.Fatalf("actual V5 original actor bindings missing: %d %v", original, err)
	}
	body := privatePlaytestJSON(t, map[string]any{"fromBranchId": s.BranchID, "forkAtEventSequence": 0, "expectedWorldRevision": 0})
	path := "/api/dreamecho/v1/world-instances/" + s.InstanceID + "/timeline-branches"
	receipt := privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(body), "v5_actor_bindings_fork_01"), 201)
	child, ok := receipt["branchId"].(string)
	if !ok || child == "" || child == s.BranchID || receipt["parentBranchId"] != s.BranchID || receipt["forkEventSequence"] != float64(0) {
		t.Fatal("fork receipt did not retain original scope", receipt)
	}
	var mounts, expected, actual, missing, extra, childAcquisitions, childBindings int
	err = a.f.author.pool.QueryRow(ctx, `WITH orig AS (
 SELECT to_jsonb(x) AS row_json FROM dreamecho_memory.content_ingress_actor_bindings x JOIN dreamecho_memory.content_ingress_origins o USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)
 WHERE (x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)
 ), mount AS (
 SELECT f.* FROM dreamecho_memory.branch_fork_ingresses f WHERE (f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=($1,$2,$3,$4,$6)
 ), copied AS (SELECT value AS row_json FROM mount CROSS JOIN LATERAL jsonb_array_elements(mount.actor_bindings))
 SELECT (SELECT count(*) FROM mount WHERE origin_row->>'branch_id'=$5 AND origin_row->>'tenant_id'=$1 AND origin_row->>'principal_id'=$2 AND origin_row->>'region'=$3 AND origin_row->>'instance_id'=$4 AND source_id=origin_row->>'source_id'),
 (SELECT count(*) FROM orig),(SELECT count(*) FROM copied),
 (SELECT count(*) FROM (SELECT row_json FROM orig EXCEPT ALL SELECT row_json FROM copied) q),
 (SELECT count(*) FROM (SELECT row_json FROM copied EXCEPT ALL SELECT row_json FROM orig) q),
 (SELECT count(*) FROM dreamecho_memory.acquisitions WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$6)),
 (SELECT count(*) FROM dreamecho_memory.content_ingress_actor_bindings WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$6))`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, child).Scan(&mounts, &expected, &actual, &missing, &extra, &childAcquisitions, &childBindings)
	if err != nil {
		t.Fatal("read exact fork bindings", err)
	}
	// Full row equality checks original scope, source, observer, scene, observation,
	// and timestamp without relying on array order or a test-authored identity.
	if mounts != 1 || expected != original || actual != expected || missing != 0 || extra != 0 || childAcquisitions != 0 || childBindings != 0 {
		t.Fatalf("fork must preserve original actor binding rows without new acquisitions: mounts=%d original=%d copied=%d missing=%d extra=%d acquisitions=%d newBindings=%d", mounts, expected, actual, missing, extra, childAcquisitions, childBindings)
	}
}
