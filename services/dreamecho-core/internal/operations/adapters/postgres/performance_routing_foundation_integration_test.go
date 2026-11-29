//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestPerformanceRoutingSevenTablesAreForcedRLSWithoutRuntimeOrDiscoveryGrants(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	for _, name := range []string{"performance_provider_deployments", "performance_circuit_controls", "performance_route_attempts", "performance_circuit_probe_leases", "performance_attempt_consumptions", "performance_attempt_outcomes", "performance_circuit_events"} {
		var exists, protected, runtime, discovery bool
		e := f.admin.QueryRow(context.Background(), `SELECT c.oid IS NOT NULL,coalesce(c.relrowsecurity AND c.relforcerowsecurity,false),coalesce(has_table_privilege('dreamecho_runtime',c.oid,'SELECT,INSERT,UPDATE,DELETE'),false),coalesce(has_table_privilege('dreamecho_job_discovery',c.oid,'SELECT,INSERT,UPDATE,DELETE'),false)FROM(SELECT to_regclass($1)oid)x LEFT JOIN pg_class c ON c.oid=x.oid`, "dreamecho_operations."+name).Scan(&exists, &protected, &runtime, &discovery)
		if e != nil || !exists || !protected || runtime || discovery {
			t.Fatalf("routing table requires actual forced-RLS isolation: %s exists=%v protected=%v runtime=%v discovery=%v error=%v", name, exists, protected, runtime, discovery, e)
		}
	}
}

var routingPhysicalFields = []string{"tenantId", "region", "endpointBindingHash", "providerProfileKey", "providerProfileVersion", "providerModelKey", "credentialReferenceKey", "credentialReferenceGeneration", "runtimeServiceKey", "runtimeDeploymentKey", "runtimeDeploymentRevision", "runtimeAuthenticationKey", "runtimeAuthenticationKeyVersion", "runtimeProtocolKey", "runtimeProtocolVersion"}

func routingRegistryHash(t *testing.T, v map[string]any) {
	t.Helper()
	physical := map[string]any{"kind": "dreamecho.operations.routing_physical_binding.v1"}
	for _, k := range routingPhysicalFields {
		physical[k] = v[k]
	}
	v["physicalBindingHash"] = performanceHash(performanceCanonical(t, physical))
	config := map[string]any{"kind": "dreamecho.operations.routing_deployment.configuration.v1"}
	for k, x := range v {
		if k != "reference" && k != "authorizationVersion" && k != "active" && k != "isCurrent" && k != "auditOperationId" && k != "auditHash" {
			config[k] = x
		}
	}
	ref := v["reference"].(map[string]any)
	config["deploymentId"], config["revision"] = ref["deploymentId"], ref["revision"]
	ref["configurationHash"] = performanceHash(performanceCanonical(t, config))
}

func routingRegistry(t *testing.T, f *authorExecutionFixture, label string) map[string]any {
	t.Helper()
	v := map[string]any{"reference": map[string]any{"deploymentId": typed("deployment", t.Name()+label), "revision": 1}, "tenantId": f.scope.TenantID, "region": f.scope.Region,
		"endpointBindingHash": digest("exact endpoint reference " + label), "authorizationVersion": 1, "isCurrent": true, "active": true, "deploymentKind": "protocol_fixture", "capabilities": []string{"ugc_text", "ugc_tags"},
		"executionLogin": f.registration.ExecutionLogin, "runtimeServiceKey": "fixture_runtime", "runtimeDeploymentKey": "fixture_runtime_deployment", "runtimeDeploymentRevision": 1, "runtimeAuthenticationKey": "fixture_runtime_auth_reference", "runtimeAuthenticationKeyVersion": 1,
		"workerId": f.registration.WorkerID, "writerId": f.registration.WriterID, "authorityIdentityHash": f.registration.AuthorityIdentityHash,
		"providerProfileKey": "fixture_provider", "providerProfileVersion": 1, "providerModelKey": "模型/é/e\u0301/🌌", "credentialReferenceKey": "fixture_credential_reference", "credentialReferenceGeneration": 1,
		"runtimeProtocolKey": "author_routing_fixture_v1", "runtimeProtocolVersion": 1, "maxInFlight": 1, "auditOperationId": typed("operation", t.Name()+label), "auditHash": digest("actual trusted fixture registration " + label)}
	routingRegistryHash(t, v)
	return v
}

func routingCopy(t *testing.T, v map[string]any) map[string]any {
	t.Helper()
	raw, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		t.Fatal("copy registry")
	}
	return out
}

func routingInsertRegistry(t *testing.T, f *authorExecutionFixture, v map[string]any) error {
	t.Helper()
	ref := v["reference"].(map[string]any)
	_, e := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.performance_provider_deployments(tenant_id,region,deployment_id,revision,configuration_hash,physical_binding_hash,authorization_version,is_current,active,execution_login,deployment_kind,capabilities,max_in_flight,registry_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, v["tenantId"], v["region"], ref["deploymentId"], ref["revision"], ref["configurationHash"], v["physicalBindingHash"], v["authorizationVersion"], v["isCurrent"], v["active"], v["executionLogin"], v["deploymentKind"], v["capabilities"], v["maxInFlight"], performanceCanonical(t, v))
	return e
}

func TestPerformanceRoutingRegistryPhysicalIdentityCannotResetThroughAliasesOrRevision(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	first := routingRegistry(t, f, "root")
	if e := routingInsertRegistry(t, f, first); e != nil {
		t.Fatal("actual registry root", e)
	}
	alias := routingCopy(t, first)
	alias["reference"].(map[string]any)["deploymentId"] = typed("deployment", t.Name()+"alias")
	routingRegistryHash(t, alias)
	if e := routingInsertRegistry(t, f, alias); e == nil {
		t.Fatal("physical alias created a fresh health identity")
	}
	revision := routingCopy(t, first)
	revision["reference"].(map[string]any)["revision"] = 2
	revision["isCurrent"] = false
	revision["maxInFlight"] = 8
	routingRegistryHash(t, revision)
	if e := routingInsertRegistry(t, f, revision); e != nil {
		t.Fatal("capacity revision cannot share physical history", e)
	}
	changed := routingCopy(t, revision)
	changed["reference"].(map[string]any)["revision"] = 3
	changed["credentialReferenceGeneration"] = 2
	routingRegistryHash(t, changed)
	if e := routingInsertRegistry(t, f, changed); e == nil {
		t.Fatal("changed physical credential generation reused old deployment identity")
	}
	_, e := f.admin.Exec(context.Background(), `UPDATE dreamecho_operations.performance_provider_deployments SET registry_json='{}'WHERE tenant_id=$1`, f.scope.TenantID)
	if e == nil {
		t.Fatal("historical configuration overwritten")
	}
}

func TestPerformanceRoutingRegistryValidatesClosedHashesAndActualSafeExecutionLogin(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	for _, kind := range []string{"unsafe_login", "extra_runtime_login", "forged_physical", "forged_configuration", "zero_capacity", "false_kind"} {
		v := routingRegistry(t, f, kind)
		switch kind {
		case "unsafe_login":
			v["executionLogin"] = f.admin.Config().ConnConfig.User
			routingRegistryHash(t, v)
		case "extra_runtime_login":
			v["runtimeLogin"] = "runtime_is_not_a_database_login"
			routingRegistryHash(t, v)
		case "forged_physical":
			v["physicalBindingHash"] = digest("not the actual descriptor")
		case "forged_configuration":
			v["reference"].(map[string]any)["configurationHash"] = digest("not the actual configuration")
		case "zero_capacity":
			v["maxInFlight"] = 0
			routingRegistryHash(t, v)
		case "false_kind":
			v["active"] = nil
		}
		if e := routingInsertRegistry(t, f, v); e == nil {
			t.Fatal("invalid actual deployment registered", kind)
		}
	}
}

func TestPerformanceRoutingRegistryReadIsAssignedOwnerOnlyAndDoesNotInventHealthyState(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	v := routingRegistry(t, f, "private")
	if e := routingInsertRegistry(t, f, v); e != nil {
		t.Fatal(e)
	}
	k, e := f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var n int
		if e := tx.QueryRow(ctx, `SELECT count(*)FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=$1`, f.scope.TenantID).Scan(&n); e != nil {
			return e
		}
		if n != 1 {
			t.Fatal("assigned registry hidden", n)
		}
		if e := tx.QueryRow(ctx, `SELECT count(*)FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1`, f.scope.TenantID).Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			t.Fatal("registry read created virtual health", n)
		}
		return nil
	})
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	t.Run("other_actual_owner", func(t *testing.T) {
		other := newAuthorExecutionFixture(t)
		k, e := other.within(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var n int
			e := tx.QueryRow(ctx, `SELECT count(*)FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=$1`, f.scope.TenantID).Scan(&n)
			if e == nil && n != 0 {
				t.Fatal("other actual owner read private registry", n)
			}
			return e
		})
		if k != platform.Committed || e != nil {
			t.Fatal(k, e)
		}
	})
}

func TestPerformanceRoutingMetadataJCSIsBoundedAndDuplicateSensitive(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	ctx := context.Background()
	for _, value := range []any{map[string]any{"a": "汉字 🌌 é e\u0301 \u2028\u2029", "z": []any{false, nil, 0, "\b\f\n\r\t\u0001\u001f"}}, map[string]any{"maximum": 9007199254740991}} {
		raw := performanceCanonical(t, value)
		var got string
		if e := f.admin.QueryRow(ctx, `SELECT dreamecho_operations.routing_canonical_json($1,294912)`, raw).Scan(&got); e != nil || got != raw {
			t.Fatalf("restricted routing JCS must equal actual canonical bytes: got=%q want=%q error=%v", got, raw, e)
		}
	}
	for _, raw := range []string{`{"a":1,"a":2}`, `{"a":1.0}`, `{"a":9007199254740992}`, `{"z":1,"a":2}`, ` {"a":1}`, `{"a":` + strings.Repeat("[", 65) + `0` + strings.Repeat("]", 65) + `}`, `{"a":"` + strings.Repeat("x", 294912) + `"}`} {
		_, e := f.admin.Exec(ctx, `SELECT dreamecho_operations.routing_canonical_json($1,294912)`, raw)
		var pe *pgconn.PgError
		if !errors.As(e, &pe) || pe.Code != "23514" {
			t.Fatalf("ambiguous/unbounded metadata accepted: bytes=%d code=%v error=%v", len(raw), pe, e)
		}
	}
}

func TestPerformanceRoutingPrivateDeadlineFormattingPreservesNanoseconds(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	for _, stamp := range []string{"2026-11-01T00:00:00.000000001Z", "2026-11-01T00:00:00.123456789Z", "2026-11-01T00:00:00.999999999Z", "2026-11-01T00:00:00Z"} {
		var got string
		if e := f.admin.QueryRow(context.Background(), `SELECT dreamecho_operations.routing_ns_timestamp(dreamecho_commerce.performance_account_timestamp_ns($1))`, stamp).Scan(&got); e != nil || got != stamp {
			t.Fatal("private deadline rounded through float/timestamptz", stamp, got, e)
		}
	}
}
