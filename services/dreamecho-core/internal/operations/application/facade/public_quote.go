package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"encoding/json"
	"errors"
	"time"
)

type QuoteIssuer struct {
	commerce *commerce.Service
	policy   PricePolicy
	now      func() time.Time
}

func NewQuoteIssuer(c *commerce.Service, p PricePolicy, now func() time.Time) *QuoteIssuer {
	if now == nil {
		now = time.Now
	}
	return &QuoteIssuer{c, p, now}
}
func (q *QuoteIssuer) InspectQuote(ctx context.Context, scope Scope, key string, raw []byte) ([]byte, error) {
	if q == nil || q.commerce == nil {
		return nil, unavailable()
	}
	fingerprint, e := commerce.QuoteRequestFingerprint(raw)
	if e != nil {
		return nil, e
	}
	original, e := q.commerce.InspectOriginalQuote(ctx, commerceScope(scope), key, fingerprint)
	if e != nil {
		return nil, e
	}
	return actionQuoteJSON(original.Quote)
}
func (q *QuoteIssuer) IssueQuote(ctx context.Context, scope Scope, key string, raw []byte) ([]byte, error) {
	if q == nil || q.commerce == nil || q.policy == nil {
		return nil, unavailable()
	}
	fingerprint, e := commerce.QuoteRequestFingerprint(raw)
	if e != nil {
		return nil, e
	}
	var body struct {
		Action json.RawMessage `json:"action"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return nil, ErrInvalid
	}
	original, e := q.commerce.InspectOriginalQuote(ctx, commerceScope(scope), key, fingerprint)
	if e == nil {
		return actionQuoteJSON(original.Quote)
	}
	if !errors.Is(e, commerce.ErrNotFound) {
		return nil, e
	}
	var action struct {
		BranchID string          `json:"branchId"`
		Intent   json.RawMessage `json:"intent"`
	}
	if json.Unmarshal(body.Action, &action) != nil || action.BranchID != scope.BranchID {
		return nil, ErrInvalid
	}
	intent, e := decodeIntent(action.Intent)
	if e != nil {
		return nil, e
	}
	price, e := q.policy.Price(ctx, scope, intent, body.Action)
	if e != nil {
		return nil, e
	}
	// A server-free-rule admission has its own contract. The quote-confirmation
	// path uses a priced policy, which may explicitly quote zero credit units.
	if price.Free {
		return nil, ErrPricePolicy
	}
	now := q.now().UTC()
	receipt, e := q.commerce.IssueOriginalQuote(ctx, commerceScope(scope), commerce.QuoteIssue{IdempotencyKey: key, RequestFingerprint: fingerprint, RequestJSON: raw, Binding: price.Binding, Price: commerce.PinnedPrice{Currency: price.Currency, Version: price.Version, Units: price.Units, ExpiresAt: now.Add(2 * time.Minute)}, Now: now})
	if e != nil {
		return nil, e
	}
	return actionQuoteJSON(receipt.Quote)
}
func actionQuoteJSON(q commerce.Quote) ([]byte, error) {
	return json.Marshal(map[string]any{"quoteId": q.ID, "principalId": q.Scope.PrincipalID, "actionFingerprint": q.Binding.ActionFingerprint, "creditUnits": q.Units.String(), "priceVersion": q.PriceVersion, "issuedAt": q.IssuedAt.UTC().Format("2006-01-02T15:04:05.000000Z"), "expiresAt": q.ExpiresAt.UTC().Format("2006-01-02T15:04:05.000000Z"), "reservesFunds": false})
}
