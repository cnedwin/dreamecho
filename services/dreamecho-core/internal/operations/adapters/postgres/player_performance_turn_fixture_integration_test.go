//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func configurePlayerRetailTurnHTTP(t *testing.T, c *core.PublicCoreConfig) {
	configureRetailQuoteHTTP(t, c)
	c.PlayerRetailTurns = core.NewPlayerRetailTurnService(c.CustomerPerformance, c.PerformanceQuotes, commerce.NewPlayerTurnService(commerceDB.NewPlayerTurnStore(), c.PerformanceQuotes, loadHTTPValidator(t)), loadHTTPValidator(t))
}

type playerRetailFixture struct {
	op, player                *httpFixture
	scope                     core.Scope
	definition, policy, quote map[string]any
	input                     []byte
}

// Uses a real OPERATOR-published policy, real PLAYER membership/grant, actual
// world creation and public retail quotation. Credits are explicitly local test
// funding; no provider, synthetic quote record or AUTHOR operation is used.
func newPlayerRetailFixture(t *testing.T, namespace string, configure ...func(*core.PublicCoreConfig, core.Config)) *playerRetailFixture {
	return newPlayerRetailFixtureWithQuota(t, namespace, false, configure...)
}

func newPlayerRetailFixtureWithQuota(t *testing.T, namespace string, allowFree bool, configure ...func(*core.PublicCoreConfig, core.Config)) *playerRetailFixture {
	t.Helper()
	op, _, raw := realPolicyHTTP(t, namespace, func(c *core.PublicCoreConfig) { configureRetailQuoteHTTP(t, c) })
	var request map[string]any
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("policy fixture")
	}
	definition := request["definition"].(map[string]any)
	for _, entry := range definition["offers"].([]any) {
		offer := entry.(map[string]any)
		if offer["capability"] == "chat_text" {
			offer["fixedDiamondUnits"] = "7"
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
	player := realHTTPUsingRole(t, op.fixture, 19, identityDomain.Player, func(c *core.PublicCoreConfig) {
		configurePlayerRetailTurnHTTP(t, c)
		for _, fn := range configure {
			fn(c, op.config)
		}
	})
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
	task := map[string]any{"purpose": map[string]any{"kind": "world_turn", "branchId": scope.BranchID, "expectedWorldRevision": 0, "locale": "en-US"}, "selection": map[string]any{"capability": "chat_text", "modeKey": "quick_chat", "offerKey": "chat_text_quick_chat_offer"}, "quantity": 1, "inputHash": digest(string(input)), "inputCanonicalBytes": len(input), "parameters": map[string]any{"kind": "text", "maxOutputTokens": 128}}
	quoteRequest, _ := json.Marshal(map[string]any{"ownerScopeHash": state["ownerScopeHash"], "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "task": task})
	before := retailFinancialCounts(t, player)
	quote := decodeContentHTTP(t, player.call("POST", "/api/dreamecho/v1/performance-quotes", string(quoteRequest), "player_retail_quote_01"), 201)
	if before != retailFinancialCounts(t, player) {
		t.Fatal("real PLAYER quote reserved money or quota")
	}
	price := quote["quote"].(map[string]any)["terms"].(map[string]any)["price"].(map[string]any)
	expectedKind, expectedUnits := "diamonds", "7"
	if allowFree {
		expectedKind, expectedUnits = "free_allowance", "0"
	}
	if price["chargeKind"] != expectedKind || price["chargeUnits"] != expectedUnits {
		t.Fatal("fixture requires actual reviewed paid quote", price)
	}
	return &playerRetailFixture{op, player, scope, definition, policy, quote, input}
}

func (p *playerRetailFixture) logicalRoute(t *testing.T) []byte {
	t.Helper()
	var offer, route, model map[string]any
	task := p.quote["quote"].(map[string]any)["terms"].(map[string]any)["task"].(map[string]any)
	selection := task["selection"].(map[string]any)
	for _, v := range p.definition["offers"].([]any) {
		m := v.(map[string]any)
		if m["key"] == selection["offerKey"] {
			offer = m
			break
		}
	}
	if offer == nil {
		t.Fatal("actual offer")
	}
	for _, v := range p.definition["routes"].([]any) {
		m := v.(map[string]any)
		if m["key"] == offer["routeKey"] {
			route = m
			break
		}
	}
	if route == nil {
		t.Fatal("actual route")
	}
	for _, v := range p.definition["models"].([]any) {
		m := v.(map[string]any)
		if m["key"] == route["primaryModelKey"] {
			model = m
			break
		}
	}
	if model == nil {
		t.Fatal("actual model")
	}
	metadata := policyMetadata(p.policy)
	return []byte(performanceCanonical(t, map[string]any{"schemaVersion": "1", "sourcePolicy": map[string]any{"policyId": metadata["policyId"], "revision": metadata["revision"], "contentHash": metadata["contentHash"]}, "selection": selection, "route": route, "model": model, "effectiveMaxOutputTokens": 128}))
}

func (p *playerRetailFixture) request(t *testing.T, quote map[string]any, label string) []byte {
	t.Helper()
	q := quote["quote"].(map[string]any)
	metadata := q["metadata"].(map[string]any)
	terms := q["terms"].(map[string]any)
	var input map[string]any
	if json.Unmarshal(p.input, &input) != nil {
		t.Fatal("actual input")
	}
	body := map[string]any{"clientMessageId": p.op.id("clientmsg", label), "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "performance_quote", "quoteId": metadata["quoteId"], "quoteTag": metadata["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": digest(performanceCanonical(t, terms["task"]))}, "intent": input["intent"], "locale": "en-US"}
	raw, _ := json.Marshal(body)
	if loadHTTPValidator(t).Validate("#/$defs/CreateTurnRequest", raw) != nil {
		t.Fatal("actual request violates approved D0")
	}
	return raw
}

func (p *playerRetailFixture) newWorld(t *testing.T, label string) core.Scope {
	t.Helper()
	scope := p.scope
	scope.InstanceID = p.op.id("instance", label)
	scope.BranchID = p.op.id("branch", label)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CreateWorldInstanceRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	var request struct {
		PublishedContentVersion string `json:"publishedContentVersion"`
	}
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("actual World source")
	}
	fp, e := world.CreationFingerprint(raw)
	if e != nil {
		t.Fatal(e)
	}
	k, e := p.op.config.UnitOfWork.Within(context.Background(), scope, func(ctx context.Context) error {
		_, e := p.op.config.World.CreateWorld(ctx, world.OwnerScope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, world.CreateWorldCommand{IdempotencyKey: label, RequestFingerprint: fp, InstanceID: scope.InstanceID, RootBranchID: scope.BranchID, PublishedContentVersion: request.PublishedContentVersion, Locale: "en-US", RequestJSON: raw, CompatibilityJSON: []byte(`{}`), Setup: world.SetupCommand{DevelopmentFixture: true, State: world.WorldState{SceneID: p.op.id("scene", label), PresentCharacterIDs: []string{p.op.id("character", "player-a"), p.op.id("character", "player-b")}}}})
		if e != nil {
			return e
		}
		return p.op.config.Memory.InitializeGovernance(ctx, memory.Scope(scope))
	})
	if e != nil || k != core.Committed {
		t.Fatal("independent actual World", k, e)
	}
	return scope
}

func (p *playerRetailFixture) issueQuote(t *testing.T, scope core.Scope, key string) map[string]any {
	t.Helper()
	state := decodeContentHTTP(t, p.player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	task := map[string]any{"purpose": map[string]any{"kind": "world_turn", "branchId": scope.BranchID, "expectedWorldRevision": 0, "locale": "en-US"}, "selection": map[string]any{"capability": "chat_text", "modeKey": "quick_chat", "offerKey": "chat_text_quick_chat_offer"}, "quantity": 1, "inputHash": digest(string(p.input)), "inputCanonicalBytes": len(p.input), "parameters": map[string]any{"kind": "text", "maxOutputTokens": 128}}
	raw, _ := json.Marshal(map[string]any{"ownerScopeHash": state["ownerScopeHash"], "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "task": task})
	before := retailFinancialCounts(t, p.player)
	reply := decodeContentHTTP(t, p.player.call("POST", "/api/dreamecho/v1/performance-quotes", string(raw), key), 201)
	if before != retailFinancialCounts(t, p.player) {
		t.Fatal("quote took the final quota or wallet slot")
	}
	return reply
}
