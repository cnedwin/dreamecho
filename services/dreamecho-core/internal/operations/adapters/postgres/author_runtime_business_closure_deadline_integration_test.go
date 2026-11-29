//go:build integration

package postgres_test

import (
	"context"
	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Real current HTTP identity, Core coordinator and configured exec UOW, with a
// bounded server budget chosen BEFORE admission. No stored original is edited.
func businessShortDeadlineRoutingFixture(t *testing.T, price string) *routingServiceFixture {
	t.Helper()
	routingServiceOwnedDatabase(t)
	x := newActualAuthorExecutionPriceWithPolicy(t, price, func(definition map[string]any) {
		for _, value := range definition["models"].([]any) {
			model := value.(map[string]any)
			if model["capability"] == "ugc_text" || model["capability"] == "ugc_tags" {
				model["requestTimeoutMs"] = 1000
			}
		}
	})
	c := x.config
	coordinator, e := core.NewAuthorGenerationCoordinator(core.AuthorGenerationCoordinatorConfig{Base: c, Execution: x.service, EditorProjection: content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), loadHTTPValidator(t)), ExecutionBudget: 8 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	c.AuthorGenerationAdmitter = coordinator
	c.AuthorGenerationCanceller = coordinator
	c.AuthorGenerationReadinessInspector = coordinator
	config := x.f.admin.Config().Copy()
	config.ConnConfig.User = x.http.login
	config.ConnConfig.Password = x.http.loginPool.Config().ConnConfig.Password
	pool, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, e := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	api, e := os.ReadFile(filepath.Join(root, "contracts/openapi/public.openapi.json"))
	if e != nil {
		t.Fatal(e)
	}
	handler, e := transport.New(transport.Config{SchemaJSON: schema, OpenAPIJSON: api, Authorizer: composition.NewSessionAuthorizer(manager, c.Identity, time.Now), Application: core.NewPublicCore(c)})
	if e != nil {
		t.Fatal(e)
	}
	x.config = c
	x.http.handler = handler
	if price != "0" {
		x.http.fixture.tx(func(ctx context.Context) error {
			_, e := commerceDB.New().SeedDevelopmentCredits(ctx, commerce.Scope{TenantID: x.f.scope.TenantID, PrincipalID: x.f.scope.PrincipalID, Region: x.f.scope.Region}, "CREDIT", "explicit-owned-business-budget", 100)
			return e
		})
	}
	x.admit(t)
	return routingServiceForActual(t, routingRequestFor(t, x, nil, "ugc_text", ""), nil)
}
func TestCoreAuthorRuntimeBusinessOriginalDeadlineClosesExpiredClaimWithoutActiveUserOrService(t *testing.T) {
	x, _, _, _, calls := completionFixtureWithOptions(t, "7", false, completionFixtureOptions{RoutingFixture: businessShortDeadlineRoutingFixture})
	var binds bool
	var deadline, lease time.Time
	e := x.f.admin.QueryRow(context.Background(), `SELECT c.deadline_text::timestamptz=j.deadline_at AND(ad.private_json::jsonb->'approved'->'control'->>'executionDeadlineAt')::timestamptz=j.deadline_at AND d.expires_at<=j.deadline_at AND ad.private_hash=dreamecho_commerce.performance_account_raw_hash(ad.private_json),j.deadline_at,j.lease_until FROM dreamecho_operations.author_execution_tasks j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id)JOIN dreamecho_commerce.performance_admissions ad USING(tenant_id,principal_id,region,operation_id)JOIN dreamecho_operations.author_runtime_dispatches d USING(tenant_id,principal_id,region,operation_id)WHERE j.tenant_id=$1 AND j.operation_id=$2`, x.f.scope.TenantID, x.locator.OperationID).Scan(&binds, &deadline, &lease)
	if e != nil || !binds {
		t.Fatal("deadline not frozen from actual original into task/control/private hash/runtime expiry", binds, e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var expired bool
		if e = x.f.admin.QueryRow(ctx, `SELECT clock_timestamp()>=$1 AND clock_timestamp()>=$2`, deadline, lease).Scan(&expired); e != nil {
			t.Fatal(e)
		}
		if expired {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("actual original deadline/lease did not expire")
		case <-ticker.C:
		}
	}
	if _, e = x.f.admin.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET session_epoch=session_epoch+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, x.f.scope.TenantID, x.f.scope.PrincipalID, x.f.scope.Region); e != nil {
		t.Fatal(e)
	}
	k, e := x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_services SET active=false,authorization_version=authorization_version+1 WHERE region=$1 AND service_key=$2 AND service_version=$3`, x.f.scope.Region, x.f.registration.ServiceKey, x.f.registration.Version)
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("actual historical service revocation", k, e)
	}
	service := businessClosureService(t, x, nil, nil)
	v, e := service.CloseUnavailable(context.Background(), x.locator, "execution_deadline_reached")
	if e != nil || v.Knowledge != domain.Committed || v.Outcome != "aborted" || v.Terminal == nil || calls.Load() != 0 {
		t.Fatal("maintenance incorrectly required user/active claim or sent a request", v, e, calls.Load())
	}
	businessAssertReleased(t, x, "7")
}
