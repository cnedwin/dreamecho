package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"dreamecho.local/core/internal/operations/domain"
)

func performancePublicError(err error) error {
	switch {
	case errors.Is(err, domain.ErrPerformancePolicyInvalid), errors.Is(err, domain.ErrPerformancePolicyBudget):
		return PublicFailure{422, "DREAMECHO_PERFORMANCE_POLICY_INVALID", false}
	case errors.Is(err, domain.ErrPerformancePolicyConflict):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(err, domain.ErrPerformancePolicyAlreadyExists):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_POLICY_ALREADY_EXISTS", false}
	case errors.Is(err, domain.ErrPerformancePolicyETagConflict):
		return PublicFailure{412, "DREAMECHO_PERFORMANCE_POLICY_ETAG_CONFLICT", false}
	case errors.Is(err, domain.ErrPerformancePolicyRevisionExhausted):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_POLICY_REVISION_EXHAUSTED", false}
	case errors.Is(err, domain.ErrPerformancePolicyNotFound):
		return PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
	default:
		return publicError(err)
	}
}
func (p *PublicCore) performanceReady() bool {
	return p != nil && p.config.PerformancePolicies.ready() && p.config.Identity != nil && p.config.UnitOfWork != nil && p.config.Validator != nil && p.config.Coordinator != nil && p.config.Coordinator.ready()
}
func (p *PublicCore) performanceAdmission(ctx context.Context, r PublicRequest, lock bool) error {
	if err := p.config.Identity.AuthorizeInTransaction(ctx, r.Subject, "OPERATOR", time.Now()); err != nil {
		return err
	}
	// Reuse the existing current writer/restore-continuity proof on owner scope.
	return p.contentAuthority(ctx, r, lock)
}
func performanceLocated(v domain.PerformancePolicyWrite) any {
	return map[string]any{"kind": "located", "receipt": v.Receipt, "snapshot": v.Snapshot}
}
func (p *PublicCore) performanceResponse(status int, name string, value any, tag string) (PublicResponse, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	raw, err = canonical(raw)
	if err != nil || len(raw) > domain.MaxPerformancePolicyResponseBytes || p.config.Validator.Validate("#/$defs/"+name, raw) != nil {
		return PublicResponse{}, unavailable()
	}
	headers := map[string]string{"Cache-Control": "no-store"}
	if tag != "" {
		headers["ETag"] = tag
	}
	return PublicResponse{Status: status, Body: raw, Headers: headers}, nil
}

// A late authority failure may present as a storage closure error. Only a known
// rollback permits one fresh identity-only probe under the original Subject.
func (p *PublicCore) performanceRolledBackError(ctx context.Context, r PublicRequest, err error) error {
	knowledge, check := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		return p.config.Identity.AuthorizeInTransaction(tx, r.Subject, "OPERATOR", time.Now())
	})
	if knowledge == Reconciling {
		return unavailable()
	}
	if check != nil {
		return publicError(check)
	}
	if knowledge != Committed {
		return unavailable()
	}
	return performancePublicError(err)
}
func (p *PublicCore) writePerformancePolicy(ctx context.Context, r PublicRequest, kind string) (PublicResponse, error) {
	if !p.performanceReady() {
		return PublicResponse{}, unavailable()
	}
	service := p.config.PerformancePolicies
	id := r.Parameters["policyId"]
	tag := r.Parameters["If-Match"]
	var decoded domain.DecodedPerformancePolicy
	var err error
	if kind == domain.PerformancePolicyCreate {
		decoded, err = service.DecodeCreate(r.Body)
	} else {
		decoded, err = service.DecodeUpdate(id, tag, r.Body)
	}
	if err != nil {
		return PublicResponse{}, performancePublicError(err)
	}
	target := id
	if kind == domain.PerformancePolicyCreate {
		target = "performance-policies"
	}
	query := domain.PerformancePolicyOriginalQuery{OperationType: kind, TargetID: target, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: decoded.RequestFingerprint}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if err := p.performanceAdmission(tx, r, true); err != nil {
			return err
		}
		if err := service.LockCatalog(tx, ownerScope(r.Subject), r.Subject.SessionEpoch, r.Subject.AuthorizationVersion); err != nil {
			return err
		}
		if err := p.performanceAdmission(tx, r, false); err != nil {
			return err
		}
		original, err := service.InspectOriginal(tx, ownerScope(r.Subject), query)
		if errors.Is(err, domain.ErrPerformancePolicyNotFound) {
			operationID, e := newPublicID("operation")
			if e != nil {
				return unavailable()
			}
			if kind == domain.PerformancePolicyCreate {
				id, e = newPublicID("policy")
				if e != nil {
					return unavailable()
				}
			}
			c := domain.PerformancePolicyCommand{OperationID: operationID, PolicyID: id, IdempotencyKey: r.IdempotencyKey, IfMatch: tag, RequestJSON: decoded.CanonicalRequestJSON, SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion}
			if kind == domain.PerformancePolicyCreate {
				original, err = service.Create(tx, ownerScope(r.Subject), c)
			} else {
				original, err = service.Update(tx, ownerScope(r.Subject), c)
			}
		}
		if err != nil {
			return err
		}
		// Preflight all immutable public envelopes before a publication can commit.
		for _, candidate := range []struct {
			name  string
			value any
		}{{"PerformancePolicySnapshotV1", original.Snapshot}, {"PerformancePolicyOriginalReadResultV1", performanceLocated(original)}} {
			if _, err = p.performanceResponse(200, candidate.name, candidate.value, ""); err != nil {
				return err
			}
		}
		status := 200
		if kind == domain.PerformancePolicyCreate {
			status = 201
		}
		response, err = p.performanceResponse(status, "PerformancePolicyWriteResultV1", performanceLocated(original), original.Snapshot.Metadata.ETag)
		if err != nil {
			return err
		}
		return p.performanceAdmission(tx, r, false)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, p.performanceRolledBackError(ctx, r, err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
func (p *PublicCore) readPerformancePolicy(ctx context.Context, r PublicRequest, original bool) (PublicResponse, error) {
	if !p.performanceReady() {
		return PublicResponse{}, unavailable()
	}
	var query domain.PerformancePolicyOriginalQuery
	if original && (p.config.Validator.Validate("#/$defs/PerformancePolicyOriginalReadQueryV1", r.Body) != nil || json.Unmarshal(r.Body, &query) != nil) {
		return PublicResponse{}, performancePublicError(domain.ErrPerformancePolicyInvalid)
	}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if err := p.performanceAdmission(tx, r, false); err != nil {
			return err
		}
		var err error
		if original {
			var result domain.PerformancePolicyWrite
			result, err = p.config.PerformancePolicies.InspectOriginal(tx, ownerScope(r.Subject), query)
			if errors.Is(err, domain.ErrPerformancePolicyNotFound) {
				response, err = p.performanceResponse(200, "PerformancePolicyOriginalReadResultV1", map[string]any{"kind": "not_located"}, "")
			} else if err == nil {
				response, err = p.performanceResponse(200, "PerformancePolicyOriginalReadResultV1", performanceLocated(result), "")
			}
		} else {
			var result domain.PerformancePolicySnapshot
			result, err = p.config.PerformancePolicies.Current(tx, ownerScope(r.Subject))
			if err == nil {
				response, err = p.performanceResponse(200, "PerformancePolicySnapshotV1", result, result.Metadata.ETag)
			}
		}
		if err != nil {
			return err
		}
		return p.performanceAdmission(tx, r, false)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, p.performanceRolledBackError(ctx, r, err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
