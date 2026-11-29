//go:build integration

package postgres_test

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAuthenticatedReadonlyOriginalCreationAndQuote(t *testing.T) {
	f := newFixture(t, true)
	h := realHTTP(t, f)
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	request, e := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/CreateWorldInstanceRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	response, e := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/CreateWorldInstanceResponse.json"))
	if e != nil {
		t.Fatal(e)
	}
	var input struct{ PublishedContentVersion, Locale string }
	json.Unmarshal(request, &input)
	var sample struct{ Compatibility json.RawMessage }
	json.Unmarshal(response, &sample)
	fingerprint, e := world.CreationFingerprint(request)
	if e != nil {
		t.Fatal(e)
	}
	owner := world.OwnerScope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}
	scope := f.scope
	scope.InstanceID = f.id("instance", "receipt-read")
	scope.BranchID = f.id("branch", "receipt-read")
	key := "dreamecho-world-original-read"
	var created world.CreationReceipt
	knowledge, e := f.config.UnitOfWork.Within(context.Background(), scope, func(ctx context.Context) error {
		var e error
		created, e = f.config.World.CreateWorld(ctx, owner, world.CreateWorldCommand{IdempotencyKey: key, RequestFingerprint: fingerprint, InstanceID: scope.InstanceID, RootBranchID: scope.BranchID, PublishedContentVersion: input.PublishedContentVersion, Locale: input.Locale, RequestJSON: request, CompatibilityJSON: sample.Compatibility, Setup: world.SetupCommand{DevelopmentFixture: true, State: world.WorldState{SceneID: f.id("scene", "receipt-read"), PresentCharacterIDs: []string{f.id("character", "a"), f.id("character", "b")}}}})
		return e
	})
	if e != nil || knowledge != core.Committed {
		t.Fatal(e)
	}
	q := map[string]any{"idempotencyKey": key, "requestFingerprint": fingerprint}
	raw, _ := json.Marshal(q)
	read := decodeHTTP(t, h.call("POST", "/api/dreamecho/v1/world-creation-read-queries", string(raw), ""))
	if read["kind"] != "located" || read["requestFingerprint"] != fingerprint || read["result"].(map[string]any)["instance"].(map[string]any)["instanceId"] != created.Instance.InstanceID {
		t.Fatal("wrong original world receipt")
	}
	q["requestFingerprint"] = digest("different request")
	raw, _ = json.Marshal(q)
	if w := h.call("POST", "/api/dreamecho/v1/world-creation-read-queries", string(raw), ""); w.Code != 409 {
		t.Fatal("changed original fingerprint did not conflict", w.Code)
	}
	q["requestFingerprint"] = fingerprint
	q["idempotencyKey"] = "dreamecho-world-never-located"
	raw, _ = json.Marshal(q)
	missing := decodeHTTP(t, h.call("POST", "/api/dreamecho/v1/world-creation-read-queries", string(raw), ""))
	if missing["kind"] != "not_located" || missing["resultIsNoncommitProof"] != false {
		t.Fatal("missing receipt became noncommit proof")
	}
	quoteRequest, _ := json.Marshal(map[string]any{"action": map[string]any{"branchId": scope.BranchID, "expectedWorldRevision": 0, "intent": map[string]any{"type": "say", "text": "original quotation"}}})
	quoteFP, _ := commerce.QuoteRequestFingerprint(quoteRequest)
	actionFP, _ := commerce.QuoteActionFingerprint(quoteRequest)
	quoteKey := "dreamecho-quote-original-read"
	past := time.Now().UTC().Add(-time.Hour)
	var quote commerce.QuoteReceipt
	knowledge, e = f.config.UnitOfWork.Within(context.Background(), scope, func(ctx context.Context) error {
		var e error
		quote, e = f.config.Commerce.IssueOriginalQuote(ctx, commerce.Scope(scope), commerce.QuoteIssue{IdempotencyKey: quoteKey, RequestFingerprint: quoteFP, RequestJSON: quoteRequest, Binding: commerce.ActionBinding{ActionType: "TURN", TargetID: scope.BranchID, ActionFingerprint: actionFP}, Price: commerce.PinnedPrice{Currency: "CREDIT", Version: digest("original-price"), Units: 1, ExpiresAt: past.Add(time.Minute)}, Now: past})
		return e
	})
	if e != nil || knowledge != core.Committed {
		t.Fatal(e)
	}
	// Withdrawal of fresh generation authority must not erase exact metadata.
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, "UPDATE dreamecho_operations.authority_continuity SET ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
		return e
	})
	quoteQuery := map[string]any{"branchId": scope.BranchID, "idempotencyKey": quoteKey, "requestFingerprint": quoteFP}
	raw, _ = json.Marshal(quoteQuery)
	read = decodeHTTP(t, h.call("POST", "/api/dreamecho/v1/action-quote-read-queries", string(raw), ""))
	result := read["result"].(map[string]any)
	if read["kind"] != "located" || result["quoteId"] != quote.Quote.ID || result["creditUnits"] != "1" || result["reservesFunds"] != false {
		t.Fatal("original quote was changed")
	}
	at, e := time.Parse(time.RFC3339Nano, result["expiresAt"].(string))
	if e != nil || !at.Equal(quote.Quote.ExpiresAt) || at.After(time.Now()) {
		t.Fatal("readonly recovery refreshed expired quotation", e)
	}
	quoteQuery["requestFingerprint"] = digest("different quote")
	raw, _ = json.Marshal(quoteQuery)
	if w := h.call("POST", "/api/dreamecho/v1/action-quote-read-queries", string(raw), ""); w.Code != 409 {
		t.Fatal("quote fingerprint mismatch admitted", w.Code)
	}
}
