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
	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

func configureAuthorGenerationHTTP(t *testing.T, c *core.PublicCoreConfig) {
	t.Helper()
	v := loadHTTPValidator(t)
	c.PerformanceOperations = commerce.NewPerformanceOperationService(commerceDB.NewPerformanceOperationStore(), v, commerce.PerformanceOperationOptions{})
	c.GenerationSources = content.NewGenerationSourceService(contentDB.NewGenerationStore(), v)
	cursor, e := definition.NewCharacterCursorCodec(make([]byte, 32), 15*time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	c.Characters = content.NewCharacterService(contentDB.NewStore(), definition.NewDecoder(v), cursor)
}
func authorGenerationSavedQuote(t *testing.T, h *httpFixture) ([]byte, map[string]any) {
	t.Helper()
	character, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CreateCharacterAssetRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	receipt := characterHTTPReceipt(t, h.call("POST", "/api/dreamecho/v1/character-assets", string(character), "generation_saved_character_01"), 201)
	meta := characterMeta(receipt)
	input := map[string]any{"kind": "author_instruction", "instruction": "Synthetic fixture: refine the public introduction.", "referenceSources": []any{}}
	inputJSON, _ := json.Marshal(input)
	canonical, e := jsoncanonicalizer.Transform(inputJSON)
	if e != nil {
		t.Fatal(e)
	}
	inputHash, e := wire.CanonicalHash(canonical)
	if e != nil {
		t.Fatal(e)
	}
	var request map[string]any
	if json.Unmarshal(retailScratchRequest(t, h), &request) != nil {
		t.Fatal("quote fixture")
	}
	task := request["task"].(map[string]any)
	task["purpose"].(map[string]any)["editor"] = map[string]any{"kind": "character_asset", "characterAssetId": meta["characterAssetId"], "revision": meta["revision"], "contentHash": meta["contentHash"], "editorDraftKey": "generation_actual_editor_01", "editGeneration": 0}
	task["inputHash"] = inputHash
	task["inputCanonicalBytes"] = len(canonical)
	raw, _ := json.Marshal(request)
	if e = loadHTTPValidator(t).Validate("#/$defs/CreatePerformanceRetailQuoteRequest", raw); e != nil {
		t.Fatal("actualsavedquote fixture", e)
	}
	quoteWrite := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "generation_saved_quote_02"), 201)
	quote := quoteWrite["quote"].(map[string]any)
	terms := quote["terms"].(map[string]any)
	metadata := quote["metadata"].(map[string]any)
	taskJSON, _ := json.Marshal(terms["task"])
	taskHash, e := wire.CanonicalHash(taskJSON)
	if e != nil {
		t.Fatal(e)
	}
	accept, _ := json.Marshal(map[string]any{"ownerScopeHash": request["ownerScopeHash"], "acceptance": map[string]any{"kind": "performance_quote", "quoteId": metadata["quoteId"], "quoteTag": metadata["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": taskHash}, "input": input})
	if e = loadHTTPValidator(t).Validate("#/$defs/CreateAuthoringPerformanceOperationRequestV1", accept); e != nil {
		t.Fatal("actual bounded accept", e)
	}
	return accept, quoteWrite
}
func TestAuthorGenerationHTTPUnconfiguredExecutorRejectsBeforeAnyHoldOrSource(t *testing.T) {
	_, author, _, _ := retailAuthorHTTP(t, "generation-default-no-executor", func(c *core.PublicCoreConfig) { configureAuthorGenerationHTTP(t, c) })
	accept, _ := authorGenerationSavedQuote(t, author)
	before := authorGenerationReadinessCounts(t, author)
	moneyBefore := retailFinancialCounts(t, author)
	response := author.call("POST", "/api/dreamecho/v1/authoring-performance-operations", string(accept), "generation_unconfigured_accept_03")
	problem := decodeContentHTTP(t, response, 503)
	if problem["errorCode"] != "DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED" || problem["retryable"] != false {
		t.Fatal("unconfigured execution claimed work", problem)
	}
	after := authorGenerationReadinessCounts(t, author)
	for table, count := range before {
		if after[table] != count {
			t.Fatal("unready admission wrote state", table, count, after[table])
		}
	}
	if after := retailFinancialCounts(t, author); after != moneyBefore {
		t.Fatal("unready admission reserved money/usage", moneyBefore, after)
	}
}
func TestAuthorGenerationHTTPWalletReadUsesActualSingleWalletAndNeverCreatesIt(t *testing.T) {
	_, author, _, _ := retailAuthorHTTP(t, "generation-wallet-read", func(c *core.PublicCoreConfig) { configureAuthorGenerationHTTP(t, c) })
	var accounts, clocks int
	if e := author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.accounts WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.wallet_clocks WHERE tenant_id=$1)`, author.scope.TenantID).Scan(&accounts, &clocks); e != nil {
		t.Fatal(e)
	}
	response := author.call("GET", "/api/dreamecho/v1/authoring-performance-wallet", "", "")
	value := decodeContentHTTP(t, response, 200)
	if value["kind"] != "existing" && value["kind"] != "absent" {
		t.Fatal("closed wallet", value)
	}
	if response.Header().Get("ETag") != "" || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("wallet framing")
	}
	var afterAccounts, afterClocks int
	if e := author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.accounts WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.wallet_clocks WHERE tenant_id=$1)`, author.scope.TenantID).Scan(&afterAccounts, &afterClocks); e != nil || accounts != afterAccounts || clocks != afterClocks {
		t.Fatal("GET created wallet or clock", accounts, afterAccounts, clocks, afterClocks, e)
	}
}
func TestAuthorGenerationHTTPMissingOriginalsRemainReadOnlyAbsence(t *testing.T) {
	_, author, _, _ := retailAuthorHTTP(t, "generation-missing-originals", func(c *core.PublicCoreConfig) { configureAuthorGenerationHTTP(t, c) })
	account := decodeContentHTTP(t, author.call("GET", "/api/dreamecho/v1/authoring-performance-account", "", ""), 200)["body"].(map[string]any)
	owner := account["ownerScopeHash"]
	op := author.id("perfop", "missing")
	hash := digest("synthetic missing receipt identity")
	before := authorGenerationReadinessCounts(t, author)
	moneyBefore := retailFinancialCounts(t, author)
	for _, row := range []struct {
		path  string
		query map[string]any
	}{
		{"authoring-performance-operation-original-read-queries", map[string]any{"operationType": "authoring_performance_operation.create", "targetId": "authoring-performance-operations", "ownerScopeHash": owner, "idempotencyKey": "generation_missing_original_01", "requestFingerprint": hash}},
		{"authoring-performance-operation-terminal-read-queries", map[string]any{"ownerScopeHash": owner, "operationId": op, "admissionContentHash": hash, "admissionRequestFingerprint": hash}},
		{"authoring-performance-cancellation-original-read-queries", map[string]any{"operationType": "authoring_performance_operation.cancel", "targetId": op, "ownerScopeHash": owner, "idempotencyKey": "generation_missing_cancel_02", "requestFingerprint": hash}},
	} {
		raw, _ := json.Marshal(row.query)
		response := author.call("POST", "/api/dreamecho/v1/"+row.path, string(raw), "")
		value := decodeContentHTTP(t, response, 200)
		if value["kind"] != "not_located" || len(value) != 1 || response.Header().Get("ETag") != "" {
			t.Fatal("absence invented operation or receipt", row.path, value)
		}
	}
	if response := author.call("GET", "/api/dreamecho/v1/authoring-performance-operations/"+op, "", ""); response.Code != 404 {
		t.Fatal("missing current operation not404", response.Code, response.Body.String())
	}
	after := authorGenerationReadinessCounts(t, author)
	for table, count := range before {
		if after[table] != count {
			t.Fatal("original read created state", table, count, after[table])
		}
	}
	if after := retailFinancialCounts(t, author); after != moneyBefore {
		t.Fatal("absence changed money/quota/dispatch", moneyBefore, after)
	}
}
