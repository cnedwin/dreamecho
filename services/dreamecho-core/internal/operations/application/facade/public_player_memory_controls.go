package facade

import (
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"encoding/json"
	"errors"
	"time"
)

// Dispatch is installed by the host's narrow public_core switch patch. The old
// unscoped correction/erasure operations remain unimplemented and fail closed.
func (p *PublicCore) executePlayerMemoryControl(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if p == nil || p.config.Identity == nil || p.config.Memory == nil || p.config.Validator == nil || p.config.UnitOfWork == nil || p.config.Coordinator == nil {
		return PublicResponse{}, unavailable()
	}
	scope := Scope{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, Region: r.Subject.Region, InstanceID: r.Parameters["instanceId"], BranchID: r.Parameters["branchId"]}
	id := r.Parameters["memoryId"]
	requestRef, responseRef := "", ""
	status := 200
	switch r.OperationID {
	case "readPlayerMemorySource":
		requestRef, responseRef = "PlayerMemorySourceQueryV1", "PlayerMemorySourceResultV1"
	case "controlPlayerMemory":
		requestRef, responseRef = "PlayerMemoryControlRequestV1", "PlayerMemoryControlReceiptV1"
		status = 201
	case "readPlayerMemoryControlOriginal":
		requestRef, responseRef = "PlayerMemoryControlOriginalQueryV1", "PlayerMemoryControlOriginalResultV1"
	default:
		return PublicResponse{}, unavailable()
	}
	limit := 8192
	if r.OperationID == "controlPlayerMemory" {
		limit = 65536
	}
	if len(r.Body) == 0 || len(r.Body) > limit || p.config.Validator.Validate("#/$defs/"+requestRef, r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	raw, e := canonical(r.Body)
	if e != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var result any
	k, e := p.config.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		admit := func() error {
			if e := p.config.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now()); e != nil {
				return e
			}
			return p.contentAuthority(tx, r, false)
		}
		if e := admit(); e != nil {
			return e
		}
		if e := p.contentAuthority(tx, r, r.OperationID == "controlPlayerMemory"); e != nil {
			return e
		}
		switch r.OperationID {
		case "readPlayerMemorySource":
			var q memory.PlayerMemorySourceQuery
			if json.Unmarshal(raw, &q) != nil {
				return ErrInvalid
			}
			v, e := p.config.Memory.ReadPlayerMemorySource(tx, memoryScope(scope), id, q)
			if e != nil {
				return e
			}
			if v.Kind == "available" && v.ExpiresAt != nil {
				authorityUntil, e := p.config.Identity.AuthorizedUntilInTransaction(tx, r.Subject, "PLAYER", time.Now())
				if e != nil {
					return e
				}
				if authorityUntil.Before(*v.ExpiresAt) {
					expires := authorityUntil.UTC()
					v.ExpiresAt = &expires
				}
				if !v.ExpiresAt.After(time.Now()) {
					v = memory.PlayerMemorySourceResult{Kind: "unavailable", MemoryID: id, ObserverID: q.ObserverID, Reason: "not_available"}
				}
			}
			result = v
		case "readPlayerMemoryControlOriginal":
			var q memory.PlayerMemoryControlOriginalQuery
			if json.Unmarshal(raw, &q) != nil {
				return ErrInvalid
			}
			v, e := p.config.Memory.InspectPlayerMemoryControl(tx, memoryScope(scope), id, q)
			if errors.Is(e, memory.ErrNotFound) {
				result = map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}
			} else if e != nil {
				return e
			} else {
				result = map[string]any{"kind": "located", "receipt": v}
			}
		case "controlPlayerMemory":
			fp, e := memory.PlayerMemoryControlFingerprint(memoryScope(scope), id, raw)
			if e != nil {
				return e
			}
			op, e := newPublicID("operation")
			if e != nil {
				return e
			}
			v, e := p.config.Memory.ApplyPlayerMemoryControl(tx, memoryScope(scope), memory.PlayerMemoryControlCommand{MemoryID: id, OperationID: op, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp, RequestJSON: raw, SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, SubjectExpiresAt: r.Subject.ExpiresAt})
			if e != nil {
				return e
			}
			result = v
		}
		b, e := json.Marshal(result)
		if e != nil {
			return e
		}
		if len(b) > 1048576 || p.config.Validator.Validate("#/$defs/"+responseRef, b) != nil {
			return ErrInconsistent
		}
		if e := admit(); e != nil {
			return e
		}
		if v, ok := result.(memory.PlayerMemorySourceResult); ok && v.Kind == "available" && v.ExpiresAt != nil && !v.ExpiresAt.After(time.Now()) {
			result = memory.PlayerMemorySourceResult{Kind: "unavailable", MemoryID: id, ObserverID: v.ObserverID, Reason: "not_available"}
		}
		return nil
	})
	// Even read-only COMMIT acknowledgement loss withholds all captured bodies.
	if k == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		switch {
		case errors.Is(e, memory.ErrConflict):
			return PublicResponse{}, PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
		case errors.Is(e, memory.ErrNotFound):
			return PublicResponse{}, PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
		case errors.Is(e, memory.ErrInvalid):
			return PublicResponse{}, publicError(ErrInvalid)
		case errors.Is(e, memory.ErrBudget), errors.Is(e, memory.ErrLineageCapacity):
			return PublicResponse{}, PublicFailure{422, "DREAMECHO_MEMORY_LINEAGE_LIMIT", false}
		case errors.Is(e, memory.ErrBlocked):
			return PublicResponse{}, PublicFailure{422, "DREAMECHO_MEMORY_SOURCE_REVOKED", false}
		default:
			return PublicResponse{}, publicError(e)
		}
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if v, ok := result.(memory.PlayerMemorySourceResult); ok && v.Kind == "available" && (v.ExpiresAt == nil || !v.ExpiresAt.After(time.Now())) {
		result = memory.PlayerMemorySourceResult{Kind: "unavailable", MemoryID: id, ObserverID: v.ObserverID, Reason: "not_available"}
	}
	body, e := json.Marshal(result)
	if e != nil {
		return PublicResponse{}, unavailable()
	}
	return PublicResponse{Status: status, Body: body, Headers: map[string]string{"Cache-Control": "no-store"}}, nil
}
