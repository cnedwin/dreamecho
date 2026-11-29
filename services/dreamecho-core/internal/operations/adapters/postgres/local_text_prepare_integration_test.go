//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	memory "dreamecho.local/core/internal/memory/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5/pgxpool"
)

type localTextPrepareDocument struct {
	AuthorizationID         string `json:"authorizationId"`
	PhysicalBindingHash     string `json:"physicalBindingHash"`
	ProviderIdentity        string `json:"providerIdentity"`
	ProviderProfileKey      string `json:"providerProfileKey"`
	ProviderModelKey        string `json:"providerModelKey"`
	ExecutionLogin          string `json:"executionLogin"`
	WorkerID                string `json:"workerId"`
	WriterID                string `json:"writerId"`
	AuthorityIdentityHash   string `json:"authorityIdentityHash"`
	MaxOutputTokens         uint64 `json:"maxOutputTokens"`
	SupplierCurrency        string `json:"supplierCurrency"`
	SupplierUpperBoundMinor uint64 `json:"supplierUpperBoundMinor"`
}
type localTextPrepareManifest struct {
	SchemaVersion   string         `json:"schemaVersion"`
	Namespace       string         `json:"namespace"`
	AuditLogin      string         `json:"auditLogin"`
	CoreLogin       string         `json:"coreLogin"`
	LogicalModelKey string         `json:"logicalModelKey"`
	Registry        map[string]any `json:"registry"`
	Authorization   struct {
		AuthorizationID      string                   `json:"authorizationId"`
		Revision             uint64                   `json:"revision"`
		ConfigurationHash    string                   `json:"configurationHash"`
		IsCurrent            bool                     `json:"isCurrent"`
		Active               bool                     `json:"active"`
		AuthorizationVersion uint64                   `json:"authorizationVersion"`
		Document             localTextPrepareDocument `json:"document"`
	} `json:"authorization"`
	QuoteMaxOutputTokens         uint64 `json:"quoteMaxOutputTokens"`
	MaxActors                    uint64 `json:"maxActors"`
	TotalSupplierUpperBoundMinor uint64 `json:"totalSupplierUpperBoundMinor"`
	RetailDiamondUnits           string `json:"retailDiamondUnits"`
}

func localTextCoreLoginValid(login, audit, execution string) bool {
	return regexp.MustCompile(`^de_[a-z0-9_]{1,60}$`).MatchString(login) && login != audit && login != execution
}

func TestLocalTextCoreLoginIsolation(t *testing.T) {
	for _, tc := range []struct {
		login, audit, execution string
		want                    bool
	}{
		{"de_fixture_core", "audit", "de_execution", true},
		{"de_fixture_core", "de_fixture_core", "de_execution", false},
		{"de_fixture_core", "audit", "de_fixture_core", false},
		{"postgres", "audit", "de_execution", false},
	} {
		if got := localTextCoreLoginValid(tc.login, tc.audit, tc.execution); got != tc.want {
			t.Fatalf("unexpected login isolation result: %v", got)
		}
	}
}

// This probe accepts one explicit JSON environment variable and never creates,
// alters, grants or drops roles. The parent prepares the owned scratch DB.
func TestLocalTextExistingHTTPLoginProbe(t *testing.T) {
	raw := os.Getenv("DREAMECHO_LOCAL_TEXT_LOGIN_PROBE")
	if raw == "" {
		t.Skip("explicit scratch login probe required")
	}
	var input struct{ DSN, CoreLogin, PrivilegedLogin, NonCoreLogin, AuditLogin, Nonce string }
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || !localTextCoreLoginValid(input.CoreLogin, input.AuditLogin, "") || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(input.Nonce) {
		t.Fatal("invalid probe input")
	}
	cfg, err := pgxpool.ParseConfig(input.DSN)
	if err != nil || (cfg.ConnConfig.Host != "127.0.0.1" && cfg.ConnConfig.Host != "::1") || !regexp.MustCompile(`^dreamecho_d1_text_prepare_[0-9a-f]{32}$`).MatchString(cfg.ConnConfig.Database) {
		t.Fatal("literal loopback owned scratch required")
	}
	admin, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal("scratch connection unavailable")
	}
	defer admin.Close()
	ctx := context.Background()
	var db, login, nonce string
	var oid, owner, markedOID, markedOwner uint32
	var consumed bool
	if err = admin.QueryRow(ctx, `SELECT current_database(),session_user,d.oid,d.datdba FROM pg_database d WHERE d.datname=current_database()`).Scan(&db, &login, &oid, &owner); err != nil || db != cfg.ConnConfig.Database || login != input.AuditLogin {
		t.Fatal("scratch audit identity mismatch")
	}
	if err = admin.QueryRow(ctx, `SELECT database_oid,owner_oid,nonce,consumed FROM dreamecho_fixture_control.text_owner WHERE (SELECT count(*) FROM dreamecho_fixture_control.text_owner)=1`).Scan(&markedOID, &markedOwner, &nonce, &consumed); err != nil || markedOID != oid || markedOwner != owner || nonce != input.Nonce || consumed {
		t.Fatal("scratch ownership proof mismatch")
	}
	if input.CoreLogin == input.PrivilegedLogin || input.CoreLogin == input.NonCoreLogin || input.PrivilegedLogin == input.NonCoreLogin || input.NonCoreLogin == input.AuditLogin {
		t.Fatal("distinct probe identities required")
	}
	for _, tc := range []struct {
		name             string
		core, privileged bool
	}{{input.CoreLogin, true, false}, {input.NonCoreLogin, false, false}, {input.PrivilegedLogin, false, true}, {input.AuditLogin, false, true}} {
		var canLogin, coreMember, privileged bool
		err = admin.QueryRow(ctx, `SELECT rolcanlogin,pg_has_role(oid,'dreamecho_core','MEMBER'),rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole OR rolreplication FROM pg_roles WHERE rolname=$1`, tc.name).Scan(&canLogin, &coreMember, &privileged)
		if err != nil || !canLogin || (tc.core && (!coreMember || privileged)) || (!tc.core && !tc.privileged && (coreMember || privileged)) || (tc.privileged && !privileged) {
			t.Fatal("probe role precondition failed")
		}
	}
	var before, after string
	if admin.QueryRow(ctx, `SELECT string_agg(oid::text||':'||rolname,',' ORDER BY oid) FROM pg_roles`).Scan(&before) != nil {
		t.Fatal("role inventory unavailable")
	}
	pool, err := existingHTTPLoginPool(input.DSN, input.CoreLogin)
	if err != nil {
		t.Fatal("safe existing Core login rejected")
	}
	pool.Close()
	t.Setenv("DREAMECHO_CORE_TEST_DATABASE_URL", input.DSN)
	f := &fixture{t: t, scope: core.Scope{TenantID: typed("tenant", t.Name()), PrincipalID: typed("principal", t.Name()), Region: "coordinator-integration"}}
	for _, role := range []identityDomain.Role{identityDomain.Operator, identityDomain.Player} {
		h := realHTTPWithExistingLogin(t, f, 19, role, nil, input.CoreLogin)
		if h.login != input.CoreLogin || h.handler == nil || h.token == "" {
			t.Fatal("existing login HTTP constructor failed")
		}
	}
	for _, role := range []string{input.PrivilegedLogin, input.NonCoreLogin, input.AuditLogin} {
		probeConfig := cfg.Copy()
		probeConfig.ConnConfig.User, probeConfig.ConnConfig.Password = role, ""
		rawPool, connectErr := pgxpool.NewWithConfig(ctx, probeConfig)
		if connectErr != nil {
			t.Fatal("negative probe login unavailable")
		}
		var actual string
		connectErr = rawPool.QueryRow(ctx, "SELECT session_user").Scan(&actual)
		rawPool.Close()
		if connectErr != nil || actual != role {
			t.Fatal("negative probe login must authenticate independently")
		}
		p, e := existingHTTPLoginPool(input.DSN, role)
		if p != nil {
			p.Close()
		}
		if e == nil {
			t.Fatal("unsafe login accepted")
		}
	}
	if admin.QueryRow(ctx, `SELECT string_agg(oid::text||':'||rolname,',' ORDER BY oid) FROM pg_roles`).Scan(&after) != nil || before != after {
		t.Fatal("cluster roles changed")
	}
}

// This test is an explicit preparation entry, not an automatic model test.
// It creates no worker, dispatch, observation, publication or validation report.
func TestPrepareLocalPlayerTextRegistrationAndQuote(t *testing.T) {
	if os.Getenv("DREAMECHO_LOCAL_TEXT_PREPARE_ENABLED") != "1" {
		t.Skip("default disabled: owned scratch preparation only")
	}
	// realPolicyHTTP currently creates cluster-wide LOGIN roles; an interrupted
	// test can leave them behind. Refuse before opening or changing a database.
	t.Fatal("disabled: quote fixture creates cluster LOGIN roles")
	path, receipt, nonce := os.Getenv("DREAMECHO_LOCAL_TEXT_PREPARE_MANIFEST"), os.Getenv("DREAMECHO_LOCAL_TEXT_PREPARE_RECEIPT"), os.Getenv("DREAMECHO_LOCAL_TEXT_PREPARE_NONCE")
	if !filepath.IsAbs(path) || !filepath.IsAbs(receipt) || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(nonce) {
		t.Fatal("explicit owned preparation input required")
	}
	raw, e := os.ReadFile(path)
	if e != nil || len(raw) > 65536 {
		t.Fatal("bounded manifest required")
	}
	if _, e = wire.CanonicalHash(raw); e != nil {
		t.Fatal("strict canonical manifest required")
	}
	var m localTextPrepareManifest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&m) != nil || m.SchemaVersion != "1" || !regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`).MatchString(m.Namespace) {
		t.Fatal("closed manifest required")
	}
	workRoot, rootErr := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "..", "work"))
	rel, relErr := filepath.Rel(workRoot, receipt)
	if rootErr != nil || relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		t.Fatal("receipt must be inside workspace work directory")
	}
	a, d := m.Authorization, m.Authorization.Document
	if !localTextCoreLoginValid(m.CoreLogin, m.AuditLogin, d.ExecutionLogin) {
		t.Fatal("independent explicit Core login required")
	}
	if m.LogicalModelKey != "chat_text_quick_chat_model" || a.Revision != 1 || a.AuthorizationVersion != 1 || !a.Active || !a.IsCurrent || a.AuthorizationID != d.AuthorizationID || d.ProviderModelKey != "deepseek-flash" || d.MaxOutputTokens < 1 || d.MaxOutputTokens > 32768 || m.QuoteMaxOutputTokens < 1 || m.QuoteMaxOutputTokens > d.MaxOutputTokens || d.SupplierUpperBoundMinor < 1 || d.SupplierUpperBoundMinor > 9007199254740991 || m.MaxActors < 1 || m.MaxActors > 3 || d.SupplierUpperBoundMinor > 9007199254740991/m.MaxActors || m.TotalSupplierUpperBoundMinor < d.SupplierUpperBoundMinor*m.MaxActors || m.TotalSupplierUpperBoundMinor > 9007199254740991 {
		t.Fatal("explicit bounded model/price terms required")
	}
	if !regexp.MustCompile(`^[A-Z]{3,8}$`).MatchString(d.SupplierCurrency) || !regexp.MustCompile(`^http-text:[0-9a-f]{64}$`).MatchString(d.ProviderIdentity) {
		t.Fatal("explicit provider identity/currency required")
	}
	units, e := strconv.ParseUint(m.RetailDiamondUnits, 10, 64)
	if e != nil || units < 1 || units > 7 || strconv.FormatUint(units, 10) != m.RetailDiamondUnits {
		t.Fatal("explicit local-only retail price bound required")
	}
	expectedTenant := typed("tenant", t.Name()+m.Namespace)
	r := m.Registry
	if r["active"] != true || r["isCurrent"] != true || performanceCanonical(t, r["capabilities"]) != `["chat_text"]` {
		t.Fatal("current local text capability required")
	}
	if r["tenantId"] != expectedTenant || r["region"] != "coordinator-integration" || r["executionLogin"] != d.ExecutionLogin || r["providerProfileKey"] != d.ProviderProfileKey || r["providerModelKey"] != d.ProviderModelKey || r["physicalBindingHash"] != d.PhysicalBindingHash || r["workerId"] != d.WorkerID || r["writerId"] != d.WriterID || r["authorityIdentityHash"] != d.AuthorityIdentityHash || r["deploymentKind"] != "protocol_fixture" {
		t.Fatal("manifest scope/identity binding mismatch")
	}
	ref, ok := r["reference"].(map[string]any)
	if !ok {
		t.Fatal("deployment reference required")
	}
	expected := routingCopy(t, r)
	routingRegistryHash(t, expected)
	if performanceCanonical(t, expected) != performanceCanonical(t, r) {
		t.Fatal("supplied physical/configuration hashes do not match canonical registry")
	}
	document := performanceCanonical(t, d)
	if performanceHash(document) != a.ConfigurationHash {
		t.Fatal("authorization hash mismatch")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal("scratch connection unavailable")
	}
	defer admin.Close()
	cfg := admin.Config().ConnConfig
	if cfg.Host != "127.0.0.1" && cfg.Host != "::1" || !regexp.MustCompile(`^dreamecho_d1_text_prepare_[0-9a-f]{32}$`).MatchString(cfg.Database) {
		t.Fatal("owned literal loopback scratch database required")
	}
	var database, login, markedNonce, markedHash string
	var oid, owner, markedOID, markedOwner uint32
	var consumed, audited, safe bool
	e = admin.QueryRow(ctx, `SELECT current_database(),session_user,d.oid,d.datdba,dreamecho_operations.routing_infrastructure_admin() FROM pg_database d WHERE d.datname=current_database()`).Scan(&database, &login, &oid, &owner, &audited)
	if e != nil || database != cfg.Database || login != m.AuditLogin || !audited {
		t.Fatal("audited scratch owner identity required")
	}
	e = admin.QueryRow(ctx, `SELECT database_oid,owner_oid,nonce,manifest_hash,consumed FROM dreamecho_fixture_control.text_owner WHERE (SELECT count(*) FROM dreamecho_fixture_control.text_owner)=1`).Scan(&markedOID, &markedOwner, &markedNonce, &markedHash, &consumed)
	if e != nil || consumed || oid != markedOID || owner != markedOwner || nonce != markedNonce || markedHash != digest(string(raw)) {
		t.Fatal("fresh database ownership proof mismatch")
	}
	if e = admin.QueryRow(ctx, `SELECT dreamecho_operations.author_execution_login_safe($1,false)`, d.ExecutionLogin).Scan(&safe); e != nil || !safe {
		t.Fatal("preexisting independent nonprivileged Core execution LOGIN required")
	}
	var count int
	e = admin.QueryRow(ctx, `SELECT (SELECT count(*)FROM dreamecho_operations.player_text_runtime_authorizations)+(SELECT count(*)FROM dreamecho_operations.performance_provider_deployments)+(SELECT count(*)FROM dreamecho_commerce.performance_retail_quotes)+(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations)+(SELECT count(*)FROM dreamecho_content.publication_ugc_validation_reports)`).Scan(&count)
	if e != nil || count != 0 {
		t.Fatal("scratch business/registration tables must be empty")
	}
	tx, e := admin.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	claim, e := tx.Exec(ctx, `UPDATE dreamecho_fixture_control.text_owner SET consumed=true WHERE NOT consumed AND nonce=$1`, nonce)
	if e != nil || claim.RowsAffected() != 1 {
		t.Fatal("ownership claim failed")
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_provider_deployments(tenant_id,region,deployment_id,revision,configuration_hash,physical_binding_hash,authorization_version,is_current,active,execution_login,deployment_kind,capabilities,max_in_flight,registry_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, r["tenantId"], r["region"], ref["deploymentId"], ref["revision"], ref["configurationHash"], r["physicalBindingHash"], r["authorizationVersion"], r["isCurrent"], r["active"], r["executionLogin"], r["deploymentKind"], r["capabilities"], r["maxInFlight"], performanceCanonical(t, r))
	if e != nil {
		t.Fatal("audited deployment registration rejected", e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.player_text_runtime_authorizations(tenant_id,region,authorization_id,revision,configuration_hash,physical_binding_hash,is_current,active,authorization_version,execution_login,worker_id,writer_id,authority_identity_hash,provider_identity,provider_profile_key,provider_model_key,max_output_tokens,supplier_currency,supplier_upper_bound_minor,authorization_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`, r["tenantId"], r["region"], a.AuthorizationID, a.Revision, a.ConfigurationHash, d.PhysicalBindingHash, a.IsCurrent, a.Active, a.AuthorizationVersion, d.ExecutionLogin, d.WorkerID, d.WriterID, d.AuthorityIdentityHash, d.ProviderIdentity, d.ProviderProfileKey, d.ProviderModelKey, d.MaxOutputTokens, d.SupplierCurrency, d.SupplierUpperBoundMinor, document)
	if e != nil {
		t.Fatal("audited text authorization rejected", e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	p := newLocalTextPrepareQuote(t, m)
	// A real independent execution connection must see only its own registration.
	ec := admin.Config().Copy()
	ec.ConnConfig.User = d.ExecutionLogin
	ec.ConnConfig.Password = ""
	execution, e := pgxpool.NewWithConfig(ctx, ec)
	if e != nil {
		t.Fatal("independent execution connection required")
	}
	defer execution.Close()
	manager, e := platform.NewManager(execution, platform.Options{})
	if e != nil {
		t.Fatal(e)
	}
	_, e = manager.Within(ctx, platform.Scope{TenantID: p.scope.TenantID, PrincipalID: p.scope.PrincipalID, Region: p.scope.Region, InstanceID: p.scope.InstanceID, BranchID: p.scope.BranchID}, func(c context.Context) error {
		got, err := adapter.NewStore().ReadPlayerTextAuthorization(c, p.scope, a.AuthorizationID)
		if err != nil || got.ProviderIdentity != d.ProviderIdentity || got.PhysicalBindingHash != d.PhysicalBindingHash || got.Reference.ConfigurationHash != a.ConfigurationHash || got.SupplierUpperBoundMinor != d.SupplierUpperBoundMinor {
			return fmt.Errorf("assigned registration read failed")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	e = admin.QueryRow(ctx, `SELECT (SELECT count(*)FROM dreamecho_operations.dispatch_authorizations)+(SELECT count(*)FROM dreamecho_operations.player_text_dispatch_bindings)+(SELECT count(*)FROM dreamecho_operations.player_text_runtime_observations)+(SELECT count(*)FROM dreamecho_content.publication_ugc_validation_reports)`).Scan(&count)
	if e != nil || count != 0 {
		t.Fatal("preparation created execution/review evidence")
	}
	var quotes int
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes`).Scan(&quotes); e != nil || quotes != 1 {
		t.Fatal("exactly one actual Core quote expected")
	}
	output := map[string]any{"status": "PREPARED_NO_WORKER_NO_SEND", "database": database, "databaseOid": oid, "ownerOid": owner, "manifestHash": markedHash, "fixtureOnly": true, "registrationConfigurationHash": a.ConfigurationHash, "physicalBindingHash": d.PhysicalBindingHash, "providerIdentity": d.ProviderIdentity, "logicalModelKey": m.LogicalModelKey, "supplierCurrency": d.SupplierCurrency, "perCallSupplierUpperBoundMinor": d.SupplierUpperBoundMinor, "maxActors": m.MaxActors, "totalSupplierUpperBoundMinor": m.TotalSupplierUpperBoundMinor, "quote": p.quote, "executionEvidenceRows": 0}
	body, e := json.MarshalIndent(output, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	file, e := os.OpenFile(receipt, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal("new receipt required")
	}
	defer file.Close()
	if _, e = file.Write(body); e != nil {
		t.Fatal(e)
	}
}

func newLocalTextPrepareQuote(t *testing.T, m localTextPrepareManifest) *playerRetailFixture {
	namespace, allowFree := m.Namespace, false
	var configure []func(*core.PublicCoreConfig, core.Config)
	t.Helper()
	f := newScopedFixture(t, false, namespace)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,19,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'OPERATOR',1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "policy"), time.Now().Add(time.Hour))
		return err
	})
	service := core.NewPerformancePolicyCatalogService(adapter.NewPerformancePolicyCatalogStore(), loadHTTPValidator(t))
	op := realHTTPWithExistingLogin(t, f, 19, identityDomain.Operator, func(c *core.PublicCoreConfig) {
		c.PerformancePolicies = service
		configureRetailQuoteHTTP(t, c)
	}, m.CoreLogin)
	raw, readErr := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/PerformancePolicyCreateRequest.json"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	var request map[string]any
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("policy fixture")
	}
	definition := request["definition"].(map[string]any)
	found := false
	for _, entry := range definition["models"].([]any) {
		model := entry.(map[string]any)
		if model["key"] == m.LogicalModelKey {
			model["providerProfileKey"], model["providerModelKey"] = m.Authorization.Document.ProviderProfileKey, m.Authorization.Document.ProviderModelKey
			model["providerCostCurrency"], model["providerCostUpperBound"] = m.Authorization.Document.SupplierCurrency, strconv.FormatUint(m.Authorization.Document.SupplierUpperBoundMinor, 10)
			model["maxOutputTokens"] = m.Authorization.Document.MaxOutputTokens
			found = true
		}
	}
	if !found {
		t.Fatal("explicit fixture logical model missing")
	}
	for _, entry := range definition["offers"].([]any) {
		offer := entry.(map[string]any)
		if offer["capability"] == "chat_text" {
			offer["fixedDiamondUnits"] = m.RetailDiamondUnits
			offer["quotaPolicyKeys"] = []any{"player_turn_text_limits"}
			offer["userSelectable"] = true
		}
	}
	for _, entry := range definition["subscriptions"].([]any) {
		entry.(map[string]any)["quotaPolicyKeys"] = []any{}
	}
	hardLimit, freeLimit := 1, 0
	if allowFree {
		hardLimit, freeLimit = 3, 1
	}
	definition["quotaPolicies"] = append(definition["quotaPolicies"].([]any), map[string]any{"key": "player_turn_text_limits", "capability": "chat_text", "scope": "account_capability", "modeKey": nil, "offerKey": nil, "dailyHardLimit": hardLimit, "monthlyHardLimit": hardLimit, "dailyFreeLimit": freeLimit, "monthlyFreeLimit": freeLimit})
	raw, _ = json.Marshal(request)
	policy := policyProof(t, op.call("POST", "/api/dreamecho/v1/performance-policies", string(raw), "player_retail_policy_01"), 201)
	op.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'PLAYER',1,$5)`, op.scope.TenantID, op.scope.PrincipalID, op.scope.Region, op.id("membership", "player-retail"), time.Now().Add(time.Hour))
		return e
	})
	player := realHTTPWithExistingLogin(t, op.fixture, 19, identityDomain.Player, func(c *core.PublicCoreConfig) {
		configurePlayerRetailTurnHTTP(t, c)
		for _, fn := range configure {
			fn(c, op.config)
		}
	}, m.CoreLogin)
	scope := op.scope
	scope.InstanceID = op.id("instance", "player-retail-world")
	scope.BranchID = op.id("branch", "player-retail-world")
	worldRequest, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CreateWorldInstanceRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	var worldBody struct {
		PublishedContentVersion string `json:"publishedContentVersion"`
	}
	if json.Unmarshal(worldRequest, &worldBody) != nil || worldBody.PublishedContentVersion == "" {
		t.Fatal("actual World request version")
	}
	fp, e := world.CreationFingerprint(worldRequest)
	if e != nil {
		t.Fatal(e)
	}
	k, e := op.config.UnitOfWork.Within(context.Background(), scope, func(ctx context.Context) error {
		_, e := op.config.World.CreateWorld(ctx, world.OwnerScope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, world.CreateWorldCommand{IdempotencyKey: "player_retail_world_create_01", RequestFingerprint: fp, InstanceID: scope.InstanceID, RootBranchID: scope.BranchID, PublishedContentVersion: worldBody.PublishedContentVersion, Locale: "en-US", RequestJSON: worldRequest, CompatibilityJSON: []byte(`{}`), Setup: world.SetupCommand{DevelopmentFixture: true, State: world.WorldState{SceneID: op.id("scene", "player-retail"), PresentCharacterIDs: []string{op.id("character", "player-a"), op.id("character", "player-b")}}}})
		if e != nil {
			return e
		}
		if e = op.config.Memory.InitializeGovernance(ctx, memory.Scope(scope)); e != nil {
			return e
		}
		_, e = op.config.Commerce.SeedDevelopmentCredits(ctx, commerce.Scope(scope), "CREDIT", "player-retail-fixture-wallet", 7)
		return e
	})
	if e != nil || k != core.Committed {
		t.Fatal("actual World/funding fixture", k, e)
	}
	issuer := decodeContentHTTP(t, op.call("GET", "/api/dreamecho/v1/performance-account-issuer-context", "", ""), 200)
	now := time.Now().UTC()
	grant, _ := json.Marshal(map[string]any{"targetPrincipalId": scope.PrincipalID, "subscriptionOfferKey": "all_modes_monthly", "validFrom": now.Add(-time.Second).Format(time.RFC3339Nano), "validUntil": now.Add(time.Hour).Format(time.RFC3339Nano), "origin": "operations_grant", "issuerScopeHash": issuer["issuerScopeHash"]})
	decodeContentHTTP(t, contentRevisionCall(op, "POST", "/api/dreamecho/v1/account-entitlement-grants", grant, "player_retail_modes_01", policyMetadata(policy)["etag"].(string)), 201)
	state := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	input := []byte(performanceCanonical(t, map[string]any{"schemaVersion": "1", "intent": map[string]any{"type": "say", "text": "One reviewed mode choice"}, "locale": "en-US"}))
	if loadHTTPValidator(t).Validate("#/$defs/PerformancePlayerTurnInputV1", input) != nil {
		t.Fatal("typed PLAYER input")
	}
	task := map[string]any{"purpose": map[string]any{"kind": "world_turn", "branchId": scope.BranchID, "expectedWorldRevision": 0, "locale": "en-US"}, "selection": map[string]any{"capability": "chat_text", "modeKey": "quick_chat", "offerKey": "chat_text_quick_chat_offer"}, "quantity": 1, "inputHash": digest(string(input)), "inputCanonicalBytes": len(input), "parameters": map[string]any{"kind": "text", "maxOutputTokens": m.QuoteMaxOutputTokens}}
	quoteRequest, _ := json.Marshal(map[string]any{"ownerScopeHash": state["ownerScopeHash"], "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "task": task})
	before := retailFinancialCounts(t, player)
	quote := decodeContentHTTP(t, player.call("POST", "/api/dreamecho/v1/performance-quotes", string(quoteRequest), "player_retail_quote_01"), 201)
	if before != retailFinancialCounts(t, player) {
		t.Fatal("real PLAYER quote reserved money or quota")
	}
	price := quote["quote"].(map[string]any)["terms"].(map[string]any)["price"].(map[string]any)
	expectedKind, expectedUnits := "diamonds", m.RetailDiamondUnits
	if allowFree {
		expectedKind, expectedUnits = "free_allowance", "0"
	}
	if price["chargeKind"] != expectedKind || price["chargeUnits"] != expectedUnits {
		t.Fatal("fixture requires actual reviewed paid quote", price)
	}
	return &playerRetailFixture{op, player, scope, definition, policy, quote, input}
}
