package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"encoding/json"
	"errors"
)

func (p *PublicCore) readActionQuote(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.UnitOfWork == nil || c.Commerce == nil || c.Validator == nil || c.Validator.Validate("#/$defs/ActionQuoteReadQuery", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var q struct{ BranchID, IdempotencyKey, RequestFingerprint string }
	if json.Unmarshal(r.Body, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	scope, e := p.locateBranch(ctx, r, q.BranchID)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	var receipt commerce.QuoteReceipt
	_, e = c.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		var e error
		receipt, e = c.Commerce.InspectOriginalQuote(tx, commerceScope(scope), q.IdempotencyKey, q.RequestFingerprint)
		return e
	})
	if errors.Is(e, commerce.ErrNotFound) {
		return jsonResponse(200, map[string]any{"kind": "not_located", "resultIsNoncommitProof": false})
	}
	if errors.Is(e, commerce.ErrConflict) {
		return PublicResponse{}, PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	}
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	raw, e := actionQuoteJSON(receipt.Quote)
	if e != nil {
		return PublicResponse{}, e
	}
	return jsonResponse(200, map[string]any{"kind": "located", "branchId": scope.BranchID, "idempotencyKey": q.IdempotencyKey, "requestFingerprint": q.RequestFingerprint, "result": json.RawMessage(raw)})
}
