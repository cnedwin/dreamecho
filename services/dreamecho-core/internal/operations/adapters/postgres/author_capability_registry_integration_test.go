//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// productionAuthorRegistryFixture is a real isolated-database registration;
// its endpoint is a deterministic synthetic binding and is never contacted.
type productionAuthorRegistryFixture struct {
	operator   *httpFixture
	policyBody []byte
	policyMeta map[string]any
	execution  *authorExecutionFixture
	store      *adapter.AuthorCapabilityExecutionStore
	model      domain.PerformanceModelV1
	backend    domain.AuthorCapabilityBackend
}

func newProductionAuthorRegistryFixture(t *testing.T) *productionAuthorRegistryFixture {
	return newProductionAuthorRegistryFixtureWithPolicy(t, nil)
}
func newProductionAuthorRegistryFixtureWithPolicy(t *testing.T, configure func(map[string]any)) *productionAuthorRegistryFixture {
	return newProductionAuthorRegistryFixtureWithBinding(t, configure, nil)
}
func newProductionAuthorRegistryFixtureWithBinding(t *testing.T, configure func(map[string]any), bind func(*authorExecutionFixture, string, string, map[string]any)) *productionAuthorRegistryFixture {
	t.Helper()
	op, _, raw := realPolicyHTTP(t, "v2-production-author-registry", nil)
	return newProductionAuthorRegistryFixtureFromOperator(t, op, raw, op.scope, configure, bind)
}

func newProductionAuthorRegistryFixtureFromOperator(t *testing.T, op *httpFixture, raw []byte, executionScope domain.Scope, configure func(map[string]any), bind func(*authorExecutionFixture, string, string, map[string]any)) *productionAuthorRegistryFixture {
	t.Helper()
	if op == nil || executionScope.TenantID != op.scope.TenantID || executionScope.Region != op.scope.Region || executionScope.PrincipalID == "" {
		t.Fatal("registry execution scope must be an explicit principal in the operator tenant and region")
	}
	var policy map[string]any
	if json.Unmarshal(raw, &policy) != nil {
		t.Fatal("invalid policy fixture")
	}
	definition := policy["definition"].(map[string]any)
	for _, entry := range definition["models"].([]any) {
		model := entry.(map[string]any)
		if model["capability"] == "ugc_text" {
			model["providerProfileKey"] = "dreamecho_local_synthetic"
			model["providerModelKey"] = "dreamecho_local_author_echo_v1"
			model["providerCostUpperBound"] = "0"
			model["providerCostCurrency"] = "USD"
		}
	}
	for _, entry := range definition["offers"].([]any) {
		offer := entry.(map[string]any)
		if offer["key"] == "ugc_text_standard_offer" {
			offer["userSelectable"] = true
			offer["fixedDiamondUnits"] = "0"
		}
	}
	if configure != nil {
		configure(definition)
	}
	raw, _ = json.Marshal(policy)
	published := policyProof(t, op.call("POST", "/api/dreamecho/v1/performance-policies", string(raw), "production_author_policy_01"), 201)
	f := newAuthorExecutionFixture(t)
	f.scope = domain.Scope{TenantID: executionScope.TenantID, PrincipalID: executionScope.PrincipalID, Region: executionScope.Region}
	var operatorDB, executionDB string
	if err := op.pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&operatorDB); err != nil {
		t.Fatal(err)
	}
	if err := f.admin.QueryRow(context.Background(), "SELECT current_database()").Scan(&executionDB); err != nil || operatorDB != executionDB {
		t.Fatal("registry and operator must share database", err)
	}
	f.registration.Region = f.scope.Region
	f.registration.Capabilities = []string{"ugc_text"}
	f.registration.OfferKeys = []string{"ugc_text_standard_offer"}
	desc := core.AuthorCapabilityProjectionDescription()
	f.registration.ExecutionKind = "production"
	f.registration.HandlerKey, f.registration.HandlerVersion, f.registration.RecipeVersion = desc.HandlerKey, desc.HandlerVersion, desc.RecipeVersion
	var snapshot domain.PerformancePolicySnapshot
	k, err := f.within(func(ctx context.Context) error {
		var e error
		snapshot, e = adapter.NewPerformancePolicyCatalogStore().GetCurrent(ctx, f.scope)
		if e != nil {
			return e
		}
		authority, e := adapter.NewStore().Authority(ctx, f.scope, true)
		if e != nil {
			return e
		}
		proof, e := op.config.Authority.Verify(ctx, f.scope, authority)
		if e != nil {
			return e
		}
		f.registration.AuthorityIdentityHash = proof.EvidenceHash
		f.registration.CanonicalConfigurationJSON, f.registration.ConfigurationHash, e = core.AuthorExecutionConfiguration(snapshot, desc, f.registration.Capabilities, f.registration.OfferKeys)
		return e
	})
	if k != platform.Committed || err != nil {
		t.Fatal("production policy and authority unavailable")
	}
	var parsed domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(snapshot.DefinitionJSON, &parsed) != nil {
		t.Fatal("policy parse failed")
	}
	var modelKeys []string
	for _, offer := range parsed.Offers {
		if offer.Key != "ugc_text_standard_offer" {
			continue
		}
		for _, route := range parsed.Routes {
			if route.Key == offer.RouteKey {
				modelKeys = append([]string{route.PrimaryModelKey}, route.BackupModelKeys...)
			}
		}
	}
	if len(modelKeys) == 0 {
		t.Fatal("production text route missing")
	}
	store, err := adapter.NewAuthorCapabilityExecutionStore(f.registration.WorkerID, loadHTTPValidator(t))
	if err != nil {
		t.Fatal("registry store configuration failed")
	}
	result := &productionAuthorRegistryFixture{operator: op, execution: f, store: store, policyBody: raw, policyMeta: policyMetadata(published)}
	for i, key := range modelKeys {
		var selected domain.PerformanceModelV1
		for _, candidate := range parsed.Models {
			if candidate.Key == key {
				selected = candidate
				break
			}
		}
		if selected.Key == "" {
			t.Fatal("route model missing")
		}
		registry := routingRegistry(t, f, "v2-"+key)
		registry["deploymentKind"] = "provider"
		registry["capabilities"] = []string{"ugc_text"}
		registry["providerProfileKey"], registry["providerModelKey"] = selected.ProviderProfileKey, selected.ProviderModelKey
		registry["runtimeProtocolKey"] = "dreamecho_author_runtime_text_v1"
		providerID := "http-text:" + strings.TrimPrefix(digest(t.Name()+key+"synthetic-provider"), "sha256:")
		if bind != nil {
			bind(f, key, providerID, registry)
		}
		routingRegistryHash(t, registry)
		if err = routingInsertRegistry(t, f, registry); err != nil {
			t.Fatal("provider physical deployment registration failed")
		}
		ref := registry["reference"].(map[string]any)
		endpoint := registry["endpointBindingHash"].(string)
		_, err = f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.author_runtime_deployments(tenant_id,region,deployment_id,deployment_revision,adapter_key,adapter_version,provider_identity,max_output_tokens,endpoint_binding_hash,supplier_currency,supplier_upper_bound_minor) VALUES($1,$2,$3,$4,$5,$6,$7,2048,$8,'USD',1)`, f.scope.TenantID, f.scope.Region, ref["deploymentId"], ref["revision"], core.AuthorRuntimeAdapterKey, core.AuthorRuntimeAdapterVersion, providerID, endpoint)
		if err != nil {
			t.Fatal("initial runtime deployment registration failed")
		}
		until := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
		backend := domain.AuthorCapabilityBackend{Model: domain.CapabilityProcurementModel{LogicalModelKey: selected.Key, ProviderIdentity: providerID, ProviderProfileKey: selected.ProviderProfileKey, ProviderModelKey: selected.ProviderModelKey, DeploymentID: ref["deploymentId"].(string), DeploymentRevision: 1, ConfigurationHash: ref["configurationHash"].(string), PhysicalBindingHash: registry["physicalBindingHash"].(string), UpperBoundMinor: 1, SupplierCurrency: "USD", MinorExponent: 2, OutputRightsEvidenceHash: digest("synthetic-rights-" + key), ValidUntil: until}, EndpointBindingHash: endpoint, MaxCallsPerMinute: 20, MaxOutputTokens: 2048}
		body, err := json.Marshal(backend)
		if err != nil {
			t.Fatal("backend encoding failed")
		}
		_, err = f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.author_capability_backends(tenant_id,region,capability,deployment_id,deployment_revision,logical_model_key,provider_profile_key,provider_model_key,provider_identity,backend_json,active,is_current,valid_until,approval_operation_id,approval_hash) VALUES($1,$2,'ugc_text',$3,1,$4,$5,$6,$7,$8,true,true,$9,$10,$11)`, f.scope.TenantID, f.scope.Region, backend.Model.DeploymentID, selected.Key, selected.ProviderProfileKey, selected.ProviderModelKey, providerID, string(body), until, registry["auditOperationId"], registry["auditHash"])
		if err != nil {
			t.Fatal("capability backend registration failed")
		}
		if i == 0 {
			result.model, result.backend = selected, backend
		}
	}
	f.register()
	return result
}

func TestAuthorCapabilityProductionRegistry(t *testing.T) {
	fixture := newProductionAuthorRegistryFixture(t)
	f := fixture.execution
	k, err := f.within(func(ctx context.Context) error {
		service, e := f.store.ReadService(ctx, f.registration.ServiceKey, f.scope.Region, f.registration.Version)
		if e != nil {
			return e
		}
		if service.ExecutionKind != "production" || service.ConfigurationHash != f.registration.ConfigurationHash {
			t.Error("production service identity mismatch")
		}
		got, e := fixture.store.ReadAuthorCapabilityBackend(ctx, f.scope, fixture.model, "ugc_text")
		if e != nil {
			return e
		}
		if got.Model.DeploymentID != fixture.backend.Model.DeploymentID || got.Model.PhysicalBindingHash != fixture.backend.Model.PhysicalBindingHash {
			t.Error("backend identity mismatch")
		}
		_, e = fixture.store.ReadAuthorCapabilityInitialDeployment(ctx, f.scope, got.Model)
		return e
	})
	if k != platform.Committed || err != nil {
		t.Fatal("production registry verification failed")
	}
	k, err = f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.author_capability_backends SET active=active WHERE tenant_id=$1 AND region=$2 AND deployment_id=$3`, f.scope.TenantID, f.scope.Region, fixture.backend.Model.DeploymentID)
		return e
	})
	var pgErr *pgconn.PgError
	if k == platform.Committed || !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatal("Core backend update must be denied")
	}
	k, err = f.within(func(ctx context.Context) error {
		got, e := fixture.store.ReadAuthorCapabilityBackend(ctx, f.scope, fixture.model, "ugc_text")
		if e == nil && (got.Model.DeploymentID != fixture.backend.Model.DeploymentID || got.Model.PhysicalBindingHash != fixture.backend.Model.PhysicalBindingHash) {
			t.Error("backend changed after denied update")
		}
		return e
	})
	if k != platform.Committed || err != nil {
		t.Fatal("backend unavailable after denied update")
	}
}
