package facade

import (
	"context"
	"errors"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
)

func performanceQuoteRole(operation string) string {
	switch operation {
	case "createPerformanceRetailQuote", "readOriginalPerformanceRetailQuote":
		return "PLAYER"
	case "createAuthoringPerformanceRetailQuote", "readOriginalAuthoringPerformanceRetailQuote", "getAuthoringPerformanceAccountState", "getAuthoringPerformanceGenerationReadiness":
		return "AUTHOR"
	}
	return ""
}
func performanceQuotePublicError(err error) error {
	switch {
	case errors.Is(err, content.ErrNotFound):
		return PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
	case errors.Is(err, commerce.ErrPerformanceQuoteInvalid):
		return PublicFailure{422, "DREAMECHO_PERFORMANCE_QUOTE_INVALID", false}
	case errors.Is(err, commerce.ErrPerformanceQuoteConflict):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(err, commerce.ErrPerformanceQuoteReviewRequired):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_QUOTE_REVIEW_REQUIRED", false}
	case errors.Is(err, commerce.ErrPerformanceQuotaExhausted):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_QUOTA_EXHAUSTED", false}
	case errors.Is(err, commerce.ErrPerformanceQuotaUnsupported):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_QUOTA_CONFIGURATION_UNSUPPORTED", false}
	case errors.Is(err, commerce.ErrPerformanceQuoteUnavailable):
		return PublicFailure{503, "DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED", false}
	default:
		return performanceAccountPublicError(err)
	}
}
func (p *PublicCore) performanceQuoteReady() bool {
	return p != nil && p.config.PerformanceQuotes != nil && p.config.Identity != nil && p.config.UnitOfWork != nil && p.config.Validator != nil && p.config.Coordinator != nil && p.config.Coordinator.config.Store != nil && p.config.Coordinator.config.Authority != nil
}
func (p *PublicCore) performanceQuoteAdmission(ctx context.Context, r PublicRequest, scope Scope, lock bool) error {
	if err := p.config.Identity.AuthorizeInTransaction(ctx, r.Subject, performanceQuoteRole(r.OperationID), time.Now()); err != nil {
		return err
	}
	_, err := p.config.Coordinator.authority(ctx, scope, lock)
	return err
}
func chargeActor(r PublicRequest, intent string, scope Scope, purpose string) commerce.ChargeActor {
	return commerce.ChargeActor{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, Region: r.Subject.Region, RequiredRole: performanceQuoteRole(r.OperationID), SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, Intent: intent, PurposeKind: purpose, InstanceID: scope.InstanceID, BranchID: scope.BranchID}
}
func (p *PublicCore) performanceQuoteOriginalResponse(status int, original commerce.PerformanceQuoteOriginal) (PublicResponse, error) {
	if !original.Located {
		return p.performanceResponse(200, "PerformanceRetailQuoteOriginalReadResultV1", map[string]any{"kind": "not_located"}, "")
	}
	raw := original.Record.CanonicalResponseJSON
	if len(raw) == 0 || len(raw) > 65536 || p.config.Validator.Validate("#/$defs/PerformanceRetailQuoteOriginalReadResultV1", raw) != nil {
		return PublicResponse{}, commerce.ErrPerformanceQuoteUnavailable
	}
	return PublicResponse{Status: status, Body: append([]byte{}, raw...), Headers: map[string]string{"Cache-Control": "no-store"}}, nil
}

// A known rollback may have lost a race to a peer while waiting on a current
// source/branch lock. Inspect the exact original once under current authority.
// This is never called for unknown COMMIT knowledge and never creates work.
func (p *PublicCore) performanceQuoteKnownRollback(ctx context.Context, r PublicRequest, query commerce.PerformanceQuoteOriginalQuery, originalError error) (PublicResponse, error) {
	var response PublicResponse
	located := false
	scope := ownerScope(r.Subject)
	knowledge, err := p.config.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		if e := p.performanceQuoteAdmission(tx, r, scope, true); e != nil {
			return e
		}
		if query.OperationType != "" {
			original, e := p.config.PerformanceQuotes.InspectOriginal(tx, chargeActor(r, "quote_original", scope, ""), query)
			if e != nil {
				return e
			}
			if original.Located {
				response, e = p.performanceQuoteOriginalResponse(201, original)
				if e != nil {
					return e
				}
				located = true
			}
		}
		return p.performanceQuoteAdmission(tx, r, scope, false)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, performanceQuotePublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	if located {
		return response, nil
	}
	return PublicResponse{}, performanceQuotePublicError(originalError)
}

func (p *PublicCore) authoringPerformanceAccount(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.performanceQuoteReady() || !p.config.CustomerPerformance.ready() {
		return PublicResponse{}, commerce.ErrPerformanceQuoteUnavailable
	}
	scope := ownerScope(r.Subject)
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		if e := p.performanceQuoteAdmission(tx, r, scope, true); e != nil {
			return e
		}
		if e := p.config.CustomerPerformance.LockPublishedPolicyRead(tx, scope); e != nil {
			return e
		}
		inputs, e := p.config.PerformanceQuotes.ReadFundingInputs(tx, chargeActor(r, "account_view", scope, ""))
		if e != nil {
			return e
		}
		catalog, _, e := p.config.CustomerPerformance.Current(tx, scope)
		if e != nil {
			return e
		}
		response, e = p.customerPerformanceState(catalog, inputs.Account)
		if e != nil {
			return e
		}
		return p.performanceQuoteAdmission(tx, r, scope, false)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return p.performanceQuoteKnownRollback(ctx, r, commerce.PerformanceQuoteOriginalQuery{}, err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}

func (p *PublicCore) performanceQuote(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.performanceQuoteReady() {
		return PublicResponse{}, unavailable()
	}
	if r.OperationID == "getAuthoringPerformanceAccountState" {
		response, err := p.authoringPerformanceAccount(ctx, r)
		return response, performanceQuotePublicError(err)
	}
	service := p.config.PerformanceQuotes
	readOnly := r.OperationID == "readOriginalPerformanceRetailQuote" || r.OperationID == "readOriginalAuthoringPerformanceRetailQuote"
	var command commerce.PerformanceQuoteCommand
	var query commerce.PerformanceQuoteOriginalQuery
	var purpose performanceQuotePurpose
	var err error
	if readOnly {
		query, err = service.DecodeOriginal(r.Body)
	} else {
		family := "performance_quote.create"
		if performanceQuoteRole(r.OperationID) == "AUTHOR" {
			family = "authoring_performance_quote.create"
		}
		command, err = service.DecodeCreate(r.Body, r.IdempotencyKey, family)
		if err == nil {
			query = commerce.PerformanceQuoteOriginalQuery{OperationType: command.OperationType, TargetID: command.TargetID, IdempotencyKey: command.IdempotencyKey, RequestFingerprint: command.RequestFingerprint, OwnerScopeHash: command.Request.OwnerScopeHash}
			purpose, err = decodePerformanceQuotePurpose(command)
		}
	}
	if err != nil {
		return PublicResponse{}, performanceQuotePublicError(err)
	}
	actualOwnerHash, err := performanceScopeHash(r.Subject.TenantID, r.Subject.PrincipalID, r.Subject.Region)
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	if query.OwnerScopeHash != actualOwnerHash {
		return PublicResponse{}, performanceQuotePublicError(commerce.ErrPerformanceQuoteInvalid)
	}
	var response PublicResponse
	located := false
	scope := ownerScope(r.Subject)
	// Short owner-only inspection is complete before resolving a new real world
	// scope. No current_setting is changed and no nested transaction is used.
	knowledge, err := p.config.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		if e := p.performanceQuoteAdmission(tx, r, scope, true); e != nil {
			return e
		}
		original, e := service.InspectOriginal(tx, chargeActor(r, "quote_original", scope, ""), query)
		if e != nil {
			return e
		}
		located = original.Located
		if located || readOnly {
			status := 201
			if readOnly {
				status = 200
			}
			response, e = p.performanceQuoteOriginalResponse(status, original)
			if e != nil {
				return e
			}
		} else if performanceQuoteRole(r.OperationID) == "PLAYER" {
			if p.config.World == nil {
				return commerce.ErrPerformanceQuoteUnavailable
			}
			actual, e := p.config.World.LocateBranch(tx, owner(r.Subject), purpose.BranchID)
			if e != nil {
				return e
			}
			scope = Scope(actual)
		}
		return p.performanceQuoteAdmission(tx, r, ownerScope(r.Subject), false)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, performanceQuotePublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	if located || readOnly {
		return response, nil
	}
	actor := chargeActor(r, "quote_create", scope, purpose.Kind)
	knowledge, err = p.config.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		if e := p.performanceQuoteAdmission(tx, r, scope, true); e != nil {
			return e
		}
		original, e := service.InspectOriginal(tx, actor, query)
		if e != nil {
			return e
		}
		if original.Located {
			response, e = p.performanceQuoteOriginalResponse(201, original)
			if e != nil {
				return e
			}
			return p.performanceQuoteAdmission(tx, r, scope, false)
		}
		if !p.config.CustomerPerformance.ready() {
			return commerce.ErrPerformanceQuoteUnavailable
		}
		if e = p.config.CustomerPerformance.LockPublishedPolicyRead(tx, ownerScope(r.Subject)); e != nil {
			return e
		}
		funding, e := service.ReadFundingInputs(tx, actor)
		if e != nil {
			return e
		}
		catalog, source, e := p.config.CustomerPerformance.Current(tx, ownerScope(r.Subject))
		if e != nil {
			return e
		}
		approved, e := approvedPerformanceRetailQuote(catalog, source, funding, command.Request)
		if e != nil {
			return e
		}
		authority, e := p.config.Coordinator.authority(tx, scope, false)
		if e != nil {
			return e
		}
		approved.AuthorityGeneration = authority.Generation
		approved.AuthorityEvidenceHash = authority.EvidenceHash
		approved.AllowDevelopmentFixtureBenefits = p.config.PerformanceQuoteFixtureBenefits
		bindDeadline := func(limit time.Time) {
			if !limit.IsZero() && (approved.AdmissionValidUntil == nil || limit.Before(*approved.AdmissionValidUntil)) {
				copy := limit
				approved.AdmissionValidUntil = &copy
			}
		}
		bindDeadline(r.Subject.ExpiresAt)
		tail, cutoff, e := p.admitPerformanceQuotePurpose(tx, r, scope, purpose, command)
		if e != nil {
			return e
		}
		if cutoff != nil {
			bindDeadline(*cutoff)
		}
		written, e := service.IssueQuote(tx, actor, command, approved)
		if e != nil {
			return e
		}
		response, e = p.performanceQuoteOriginalResponse(201, commerce.PerformanceQuoteOriginal{Located: true, Record: commerce.PersistPerformanceQuote{CanonicalResponseJSON: written.CanonicalResponseJSON}})
		if e != nil {
			return e
		}
		if e = tail(tx); e != nil {
			return e
		}
		return p.performanceQuoteAdmission(tx, r, scope, false)
	})
	// Unknown knowledge precedes ALL probes, source reads and error mapping.
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return p.performanceQuoteKnownRollback(ctx, r, query, err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
