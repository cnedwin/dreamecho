package facade

import (
	"context"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"errors"
)

func worldCreationPublicError(e error) error {
	if errors.Is(e, world.ErrConflict) {
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	}
	return publicError(e)
}

func (p *PublicCore) readWorldCreation(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.UnitOfWork == nil || c.World == nil || c.Validator == nil || c.Validator.Validate("#/$defs/WorldCreationReadQuery", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var q struct{ IdempotencyKey, RequestFingerprint string }
	if json.Unmarshal(r.Body, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var receipt world.CreationReceipt
	_, e := c.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		var e error
		receipt, e = c.World.InspectCreation(tx, owner(r.Subject), q.IdempotencyKey, q.RequestFingerprint)
		return e
	})
	if errors.Is(e, world.ErrNotFound) {
		return jsonResponse(200, map[string]any{"kind": "not_located", "resultIsNoncommitProof": false})
	}
	if errors.Is(e, world.ErrConflict) {
		return PublicResponse{}, PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	}
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	return jsonResponse(200, map[string]any{"kind": "located", "idempotencyKey": q.IdempotencyKey, "requestFingerprint": q.RequestFingerprint, "result": map[string]any{"instance": worldInstanceJSON(receipt.Instance), "compatibility": json.RawMessage(receipt.CompatibilityJSON)}})
}
