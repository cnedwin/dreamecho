//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	commerceDomain "dreamecho.local/core/internal/commerce/domain"
	commercePorts "dreamecho.local/core/internal/commerce/ports"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func configureRetailQuoteHTTP(t *testing.T, c *core.PublicCoreConfig) {
	configurePerformanceAccountHTTP(t, c)
	c.PerformanceQuotes = commerce.NewPerformanceQuoteService(commerceDB.NewPerformanceQuoteStore(), loadHTTPValidator(t), commerce.PerformanceQuoteOptions{})
}

func retailAuthorHTTP(t *testing.T, namespace string, configure func(*core.PublicCoreConfig)) (*httpFixture, *httpFixture, []byte, map[string]any) {
	t.Helper()
	op, _, body := realPolicyHTTP(t, namespace, func(c *core.PublicCoreConfig) { configureRetailQuoteHTTP(t, c) })
	op.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'AUTHOR',1,$5)`, op.scope.TenantID, op.scope.PrincipalID, op.scope.Region, op.id("membership", "retail-author"), time.Now().Add(time.Hour))
		return e
	})
	var request map[string]any
	if json.Unmarshal(body, &request) != nil {
		t.Fatal("policy fixture")
	}
	definition := request["definition"].(map[string]any)
	for _, raw := range definition["offers"].([]any) {
		offer := raw.(map[string]any)
		if offer["key"] == "ugc_text_standard_offer" {
			offer["userSelectable"] = true
			offer["fixedDiamondUnits"] = "7"
			offer["quotaPolicyKeys"] = []any{"retail_text_limits"}
		}
	}
	definition["quotaPolicies"] = append(definition["quotaPolicies"].([]any), map[string]any{"key": "retail_text_limits", "capability": "ugc_text", "scope": "account_capability", "modeKey": nil, "offerKey": nil, "dailyHardLimit": 2, "monthlyHardLimit": 3, "dailyFreeLimit": 1, "monthlyFreeLimit": 1})
	body, _ = json.Marshal(request)
	policy := policyProof(t, op.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "retail_policy_create_01"), 201)
	author := realHTTPUsingRole(t, op.fixture, 19, identityDomain.Author, func(c *core.PublicCoreConfig) {
		configureRetailQuoteHTTP(t, c)
		if configure != nil {
			configure(c)
		}
	})
	return op, author, body, policy
}

func retailScratchRequest(t *testing.T, h *httpFixture) []byte {
	t.Helper()
	state := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/authoring-performance-account", "", ""), 200)["body"].(map[string]any)
	raw, e := json.Marshal(map[string]any{"ownerScopeHash": state["ownerScopeHash"], "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "task": map[string]any{"purpose": map[string]any{"kind": "account_generation", "editor": map[string]any{"kind": "scratch", "editorDraftKey": "retail_scratch_editor_01", "editGeneration": 0, "contentHash": digest("synthetic editor version")}, "locale": "en-US"}, "selection": map[string]any{"capability": "ugc_text", "modeKey": nil, "offerKey": "ugc_text_standard_offer"}, "quantity": 1, "inputHash": digest("synthetic typed input identity"), "inputCanonicalBytes": 32, "parameters": map[string]any{"kind": "text", "maxOutputTokens": 1024}}})
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

func retailOriginalQuery(t *testing.T, result map[string]any) []byte {
	t.Helper()
	receipt := result["receipt"].(map[string]any)
	query := map[string]any{}
	for _, key := range []string{"operationType", "targetId", "idempotencyKey", "requestFingerprint", "ownerScopeHash"} {
		query[key] = receipt[key]
	}
	raw, e := json.Marshal(query)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

func retailFinancialCounts(t *testing.T, h *httpFixture) [7]int {
	t.Helper()
	var counts [7]int
	err := h.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.account_holds WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.reservations WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.ledger_entries WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.dispatch_bindings WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_interaction.turns WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.action_quotes WHERE tenant_id=$1)`, h.scope.TenantID).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6])
	if err != nil {
		t.Fatal(err)
	}
	return counts
}

func TestPerformanceRetailQuoteHTTPAuthorOnlyFreeQuoteNoFundingAndExactHistoricalOriginal(t *testing.T) {
	op, author, policyBody, policy := retailAuthorHTTP(t, "retail-author-original", nil)
	if w := author.call("GET", "/api/dreamecho/v1/performance-account", "", ""); w.Code != 403 {
		t.Fatal("AUTHOR reached PLAYER API", w.Code, w.Body.String())
	}
	raw := retailScratchRequest(t, author)
	before := retailFinancialCounts(t, author)
	first := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "retail_author_original_01")
	value := decodeContentHTTP(t, first, 201)
	quote := value["quote"].(map[string]any)
	price := quote["terms"].(map[string]any)["price"].(map[string]any)
	if price["retailBaseUnits"] != "7" || price["chargeUnits"] != "0" || price["chargeKind"] != "free_allowance" || quote["reservesFunds"] != false || quote["reservesQuota"] != false || quote["authorizesExecution"] != false || first.Header().Get("ETag") != "" {
		t.Fatal("quote claimed funding or wrong retail", value)
	}
	for _, secret := range []string{"providerProfileKey", "providerModelKey", "sourcePolicy", "providerCostUpperBound", "privateHash", "issuerPrincipalId"} {
		if strings.Contains(first.Body.String(), `"`+secret+`"`) {
			t.Fatal("private source leaked", secret)
		}
	}
	var changed map[string]any
	_ = json.Unmarshal(policyBody, &changed)
	for _, rawOffer := range changed["definition"].(map[string]any)["offers"].([]any) {
		o := rawOffer.(map[string]any)
		if o["key"] == "ugc_text_standard_offer" {
			o["enabled"] = false
		}
	}
	changedRaw, _ := json.Marshal(changed)
	meta := policyMetadata(policy)
	policyProof(t, contentRevisionCall(op, "PUT", "/api/dreamecho/v1/performance-policies/"+meta["policyId"].(string), changedRaw, "retail_disable_offer_02", meta["etag"].(string)), 200)
	query := retailOriginalQuery(t, value)
	read := author.call("POST", "/api/dreamecho/v1/authoring-performance-quote-original-read-queries", string(query), "")
	if read.Code != 200 || read.Body.String() != first.Body.String() {
		t.Fatal("current policy replaced original", read.Code, read.Body.String())
	}
	replay := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "retail_author_original_01")
	if replay.Code != 201 || replay.Body.String() != first.Body.String() {
		t.Fatal("replay recalculated quote", replay.Code, replay.Body.String())
	}
	denied := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "retail_stale_catalog_03")
	if denied.Code != 409 || !strings.Contains(denied.Body.String(), "DREAMECHO_PERFORMANCE_QUOTE_REVIEW_REQUIRED") {
		t.Fatal("stale quote silently updated", denied.Code, denied.Body.String())
	}
	if after := retailFinancialCounts(t, author); after != before {
		t.Fatal("quote changed money/usage/dispatch", before, after)
	}
}

type retailUnavailableUsageStore struct {
	commercePorts.PerformanceQuoteStore
	unavailable bool
}

func (s *retailUnavailableUsageStore) ReadPerformanceQuotaUsage(ctx context.Context, actor commercePorts.ChargeActor, windows []commerceDomain.PerformanceQuotaWindowKey) ([]commerceDomain.PerformanceQuotaUsage, error) {
	if s.unavailable {
		return nil, commerce.ErrPerformanceQuoteUnavailable
	}
	return s.PerformanceQuoteStore.ReadPerformanceQuotaUsage(ctx, actor, windows)
}

func TestPerformanceRetailQuoteHTTPMissingUsageBackendFailsClosedButOriginalStillReads(t *testing.T) {
	store := &retailUnavailableUsageStore{PerformanceQuoteStore: commerceDB.NewPerformanceQuoteStore()}
	_, author, _, _ := retailAuthorHTTP(t, "retail-reader-failure", func(c *core.PublicCoreConfig) {
		c.PerformanceQuotes = commerce.NewPerformanceQuoteService(store, loadHTTPValidator(t), commerce.PerformanceQuoteOptions{})
	})
	raw := retailScratchRequest(t, author)
	first := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "retail_reader_original_01")
	value := decodeContentHTTP(t, first, 201)
	store.unavailable = true
	query := retailOriginalQuery(t, value)
	read := author.call("POST", "/api/dreamecho/v1/authoring-performance-quote-original-read-queries", string(query), "")
	if read.Code != 200 || read.Body.String() != first.Body.String() {
		t.Fatal("original required usage backend", read.Code, read.Body.String())
	}
	fresh := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "retail_reader_unavailable_02")
	if fresh.Code != 503 || !strings.Contains(fresh.Body.String(), "DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED") {
		t.Fatal("missing reader treated as zero", fresh.Code, fresh.Body.String())
	}
}

func TestPerformanceRetailQuoteHTTPTwentyConcurrentSameKeysCreateOneQuote(t *testing.T) {
	_, author, _, _ := retailAuthorHTTP(t, "retail-concurrent-original", nil)
	raw := retailScratchRequest(t, author)
	before := retailFinancialCounts(t, author)
	type result struct {
		status int
		body   string
	}
	results := make(chan result, 20)
	var group sync.WaitGroup
	for n := 0; n < 20; n++ {
		group.Add(1)
		go func() {
			defer group.Done()
			w := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "retail_concurrent_original_01")
			results <- result{w.Code, w.Body.String()}
		}()
	}
	group.Wait()
	close(results)
	first := ""
	for r := range results {
		if r.status != 201 {
			t.Fatal("concurrent quote failure", r.status, r.body)
		}
		if first == "" {
			first = r.body
		} else if r.body != first {
			t.Fatal("same key minted distinct quotes")
		}
	}
	var quotes, commands int
	if err := author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_retail_quote_commands WHERE tenant_id=$1)`, author.scope.TenantID).Scan(&quotes, &commands); err != nil || quotes != 1 || commands != 1 {
		t.Fatal(quotes, commands, err)
	}
	if after := retailFinancialCounts(t, author); after != before {
		t.Fatal("concurrent quote reserved funds or usage", before, after)
	}
}

func TestPerformanceRetailQuoteHTTPPlayerResolvesActualWorldAndCannotReuseAuthorFamily(t *testing.T) {
	op, author, _, policy := retailAuthorHTTP(t, "retail-world-role-family", nil)
	op.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'PLAYER',1,$5)`, op.scope.TenantID, op.scope.PrincipalID, op.scope.Region, op.id("membership", "retail-player"), time.Now().Add(time.Hour))
		return err
	})
	player := realHTTPUsingRole(t, op.fixture, 19, identityDomain.Player, func(c *core.PublicCoreConfig) { configureRetailQuoteHTTP(t, c) })
	actualScope := op.scope
	actualScope.InstanceID = op.id("instance", "retail-discoverable")
	actualScope.BranchID = op.id("branch", "retail-discoverable")
	worldRequest, worldRequestErr := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CreateWorldInstanceRequest.json"))
	if worldRequestErr != nil || loadHTTPValidator(t).Validate("#/$defs/CreateWorldInstanceRequest", worldRequest) != nil {
		t.Fatal("world contract fixture", worldRequestErr)
	}
	worldFingerprint, worldRequestErr := world.CreationFingerprint(worldRequest)
	if worldRequestErr != nil {
		t.Fatal(worldRequestErr)
	}
	knowledge, worldErr := op.config.UnitOfWork.Within(context.Background(), actualScope, func(ctx context.Context) error {
		_, err := op.config.World.CreateWorld(ctx, world.OwnerScope{TenantID: actualScope.TenantID, PrincipalID: actualScope.PrincipalID, Region: actualScope.Region}, world.CreateWorldCommand{IdempotencyKey: "retail_discoverable_world_01", RequestFingerprint: worldFingerprint, InstanceID: actualScope.InstanceID, RootBranchID: actualScope.BranchID, PublishedContentVersion: "sha256:" + strings.Repeat("a", 64), Locale: "en-US", RequestJSON: worldRequest, CompatibilityJSON: []byte(`{}`), Setup: world.SetupCommand{DevelopmentFixture: true, State: world.WorldState{SceneID: op.id("scene", "retail"), PresentCharacterIDs: []string{op.id("character", "retail-a"), op.id("character", "retail-b")}}}})
		if err != nil {
			return err
		}
		return op.config.Memory.InitializeGovernance(ctx, memory.Scope(actualScope))
	})
	if worldErr != nil || knowledge != core.Committed {
		t.Fatal("real world discovery setup", knowledge, worldErr)
	}
	issuer := decodeContentHTTP(t, op.call("GET", "/api/dreamecho/v1/performance-account-issuer-context", "", ""), 200)
	now := time.Now().UTC()
	grantRaw, _ := json.Marshal(map[string]any{"targetPrincipalId": op.scope.PrincipalID, "subscriptionOfferKey": "all_modes_monthly", "validFrom": now.Add(-time.Second).Format(time.RFC3339Nano), "validUntil": now.Add(time.Hour).Format(time.RFC3339Nano), "origin": "operations_grant", "issuerScopeHash": issuer["issuerScopeHash"]})
	decodeContentHTTP(t, contentRevisionCall(op, "POST", "/api/dreamecho/v1/account-entitlement-grants", grantRaw, "retail_world_modes_01", policyMetadata(policy)["etag"].(string)), 201)
	state := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	request := map[string]any{"ownerScopeHash": state["ownerScopeHash"], "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "task": map[string]any{"purpose": map[string]any{"kind": "world_turn", "branchId": actualScope.BranchID, "expectedWorldRevision": 0, "locale": "en-US"}, "selection": map[string]any{"capability": "chat_text", "modeKey": "quick_chat", "offerKey": "chat_text_quick_chat_offer"}, "quantity": 1, "inputHash": digest("world input metadata"), "inputCanonicalBytes": 24, "parameters": map[string]any{"kind": "text", "maxOutputTokens": 1024}}}
	raw, _ := json.Marshal(request)
	before := retailFinancialCounts(t, player)
	first := player.call("POST", "/api/dreamecho/v1/performance-quotes", string(raw), "retail_shared_role_key_02")
	value := decodeContentHTTP(t, first, 201)
	terms := value["quote"].(map[string]any)["terms"].(map[string]any)
	if terms["task"].(map[string]any)["purpose"].(map[string]any)["branchId"] != actualScope.BranchID || terms["price"].(map[string]any)["retailBaseUnits"] != "9007199254740993" {
		t.Fatal("scope/price changed", value)
	}
	query := retailOriginalQuery(t, value)
	read := player.call("POST", "/api/dreamecho/v1/performance-quote-original-read-queries", string(query), "")
	if read.Code != 200 || read.Body.String() != first.Body.String() {
		t.Fatal("world original required fabricated world scope", read.Code, read.Body.String())
	}
	authorRaw := retailScratchRequest(t, author)
	conflict := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(authorRaw), "retail_shared_role_key_02")
	if conflict.Code != 409 || !strings.Contains(conflict.Body.String(), "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT") {
		t.Fatal("cross-role same key created another original", conflict.Code, conflict.Body.String())
	}
	request["task"].(map[string]any)["purpose"].(map[string]any)["branchId"] = op.id("branch", "not-owned")
	foreign, _ := json.Marshal(request)
	denied := player.call("POST", "/api/dreamecho/v1/performance-quotes", string(foreign), "retail_foreign_branch_03")
	if denied.Code != 404 {
		t.Fatal("unowned branch priced", denied.Code, denied.Body.String())
	}
	if after := retailFinancialCounts(t, player); after != before {
		t.Fatal("world quote changed money/world/usage", before, after)
	}
}
