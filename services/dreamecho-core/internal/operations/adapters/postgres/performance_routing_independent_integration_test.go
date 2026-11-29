//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestPerformanceRoutingIndependentConcurrentPhysicalAliasesHaveOneWinner(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	first := routingRegistry(t, f, "concurrent_physical_identity")
	second := routingCopy(t, first)
	second["reference"].(map[string]any)["deploymentId"] = typed("deployment", t.Name()+"different_alias")
	second["auditOperationId"] = typed("operation", t.Name()+"second_registration")
	routingRegistryHash(t, second)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	left, err := f.admin.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer left.Release()
	right, err := f.admin.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer right.Release()
	if left.Conn().PgConn().PID() == right.Conn().PgConn().PID() {
		t.Fatal("independent registration race requires two actual database connections")
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	for index, value := range []map[string]any{first, second} {
		conn := left
		if index == 1 {
			conn = right
		}
		ref := value["reference"].(map[string]any)
		body := performanceCanonical(t, value)
		go func() {
			<-start
			_, err := conn.Exec(ctx, `INSERT INTO dreamecho_operations.performance_provider_deployments(tenant_id,region,deployment_id,revision,configuration_hash,physical_binding_hash,authorization_version,is_current,active,execution_login,deployment_kind,capabilities,max_in_flight,registry_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, value["tenantId"], value["region"], ref["deploymentId"], ref["revision"], ref["configurationHash"], value["physicalBindingHash"], value["authorizationVersion"], value["isCurrent"], value["active"], value["executionLogin"], value["deploymentKind"], value["capabilities"], value["maxInFlight"], body)
			done <- err
		}()
	}
	close(start)
	winners := 0
	for range 2 {
		select {
		case err := <-done:
			if err == nil {
				winners++
				continue
			}
			var pgerr *pgconn.PgError
			if !errors.As(err, &pgerr) || (pgerr.Code != "23505" && pgerr.Code != "23514") {
				t.Fatal("registration loser must be a proven physical-identity rejection", err)
			}
		case <-ctx.Done():
			t.Fatal("physical-identity race did not terminate", ctx.Err())
		}
	}
	if winners != 1 {
		t.Fatal("concurrent aliases must have exactly one durable physical identity", winners)
	}
	var registered, health, attempts int
	err = f.admin.QueryRow(ctx, `SELECT (SELECT count(*)FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=$1)`, f.scope.TenantID).Scan(&registered, &health, &attempts)
	if err != nil || registered != 1 || health != 0 || attempts != 0 {
		t.Fatal("registration must preserve one identity without inventing health or attempts", registered, health, attempts, err)
	}
}

func TestPerformanceRoutingIndependentRegistryRejectsNullTypedAuthorityFields(t *testing.T) {
	for _, field := range []string{"workerId", "writerId", "auditOperationId"} {
		t.Run(field, func(t *testing.T) {
			f := newAuthorExecutionFixture(t)
			value := routingRegistry(t, f, "null_typed_identity")
			value[field] = nil
			routingRegistryHash(t, value)
			err := routingInsertRegistry(t, f, value)
			var pgerr *pgconn.PgError
			if !errors.As(err, &pgerr) || pgerr.Code != "23514" {
				t.Fatalf("closed authority field %s must reject JSON null before persistence: %v", field, err)
			}
			var persisted int
			if err := f.admin.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=$1`, f.scope.TenantID).Scan(&persisted); err != nil || persisted != 0 {
				t.Fatal("invalid authority registry became durable", persisted, err)
			}
		})
	}
}
