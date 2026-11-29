//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// Keep valid SQL column values separate from the untrusted raw JSON document.
// A pgx parameter-encoding failure would not exercise the registry's SQL guard.
func routingConformanceInsertRaw(t *testing.T, f *authorExecutionFixture, columns, document map[string]any) error {
	t.Helper()
	ref := columns["reference"].(map[string]any)
	_, err := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.performance_provider_deployments(tenant_id,region,deployment_id,revision,configuration_hash,physical_binding_hash,authorization_version,is_current,active,execution_login,deployment_kind,capabilities,max_in_flight,registry_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, columns["tenantId"], columns["region"], ref["deploymentId"], ref["revision"], ref["configurationHash"], columns["physicalBindingHash"], columns["authorizationVersion"], columns["isCurrent"], columns["active"], columns["executionLogin"], columns["deploymentKind"], columns["capabilities"], columns["maxInFlight"], performanceCanonical(t, document))
	return err
}

func routingConformanceRequireDatabaseRejection(t *testing.T, err error) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("invalid closed registry JSON must be rejected by the actual database, not accepted or blocked by client encoding: %v", err)
	}
	if pgErr.Code != "23514" && pgErr.Code != "23502" && pgErr.Code != "22023" {
		t.Fatalf("invalid registry was not rejected by the expected shape/constraint guard: %s %v", pgErr.Code, err)
	}
}

func TestPerformanceRoutingRegistryJSONKindsCannotAliasTypedColumns(t *testing.T) {
	f := newAuthorExecutionFixture(t)
	for _, tc := range []struct {
		name   string
		value  any
		column string
	}{
		{"number_region", 123, "123"},
		{"boolean_region", false, "false"},
		{"array_region", []any{}, "[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := routingRegistry(t, f, tc.name)
			document["region"] = tc.value
			routingRegistryHash(t, document)
			columns := routingCopy(t, document)
			columns["region"] = tc.column
			routingConformanceRequireDatabaseRejection(t, routingConformanceInsertRaw(t, f, columns, document))
		})
	}
}
