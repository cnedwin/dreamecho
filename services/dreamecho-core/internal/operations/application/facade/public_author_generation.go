package facade

import (
	"context"
	"errors"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

// An installed Core coordinator admits work in the caller's transaction. It
// must retain current Content/control/executor/funding witnesses and schedule
// only durable work. The default has no coordinator and cannot reserve funds.
type PublicAuthorGenerationAdmitter interface {
	AdmitAuthorGeneration(context.Context, identity.Subject, commerce.CreateAuthoringPerformanceCommand) error
}

func authorGenerationActor(r PublicRequest, intent string) commerce.PerformanceOperationActor {
	return commerce.PerformanceOperationActor{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, Region: r.Subject.Region, RequiredRole: "AUTHOR", SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, SubjectExpiresAt: r.Subject.ExpiresAt.UTC().Format(time.RFC3339Nano), Intent: intent}
}
func authorGenerationPublicError(e error) error {
	switch {
	case errors.Is(e, commerce.ErrPerformanceOperationInvalid), errors.Is(e, content.ErrGenerationSourceInvalid):
		return PublicFailure{400, "DREAMECHO_REQUEST_INVALID", false}
	case errors.Is(e, commerce.ErrPerformanceOperationConflict):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(e, commerce.ErrPerformanceOperationStateConflict):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_OPERATION_STATE_CONFLICT", false}
	case errors.Is(e, commerce.ErrPerformanceOperationCapacity):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_OPERATION_CAPACITY_EXHAUSTED", false}
	case errors.Is(e, commerce.ErrPerformanceQuoteExpired):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_QUOTE_EXPIRED", false}
	case errors.Is(e, commerce.ErrPerformanceGenerationErased), errors.Is(e, content.ErrGenerationSourceErased):
		return PublicFailure{410, "DREAMECHO_GENERATION_SOURCE_ERASED", false}
	case errors.Is(e, content.ErrGenerationSourceNotFound):
		return PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
	case errors.Is(e, content.ErrGenerationSourceConflict):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_OPERATION_STATE_CONFLICT", false}
	case errors.Is(e, commerce.ErrPerformanceOperationUnavailable), errors.Is(e, content.ErrGenerationSourceUnavailable):
		return PublicFailure{503, "DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED", false}
	default:
		return performanceQuotePublicError(e)
	}
}
func (p *PublicCore) authorGenerationReady() bool {
	return p != nil && p.config.PerformanceOperations != nil && p.config.Identity != nil && p.config.UnitOfWork != nil && p.config.Validator != nil && p.config.Coordinator != nil && p.config.Coordinator.config.Store != nil && p.config.Coordinator.config.Authority != nil
}
func (p *PublicCore) authorGenerationAuthority(ctx context.Context, r PublicRequest, lock bool) error {
	if e := p.config.Identity.AuthorizeInTransaction(ctx, r.Subject, "AUTHOR", time.Now()); e != nil {
		return e
	}
	_, e := p.config.Coordinator.authority(ctx, ownerScope(r.Subject), lock)
	return e
}
func (p *PublicCore) authorGenerationRollbackError(ctx context.Context, r PublicRequest, original error) error {
	knowledge, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		return p.config.Identity.AuthorizeInTransaction(tx, r.Subject, "AUTHOR", time.Now())
	})
	if knowledge == Reconciling {
		return PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return publicError(e)
	}
	if knowledge != Committed {
		return unavailable()
	}
	return authorGenerationPublicError(original)
}
func (p *PublicCore) authorGenerationAdmissionResponse(status int, original commerce.StoredPerformanceAdmissionOriginal, readOnly bool) (PublicResponse, error) {
	if !original.Located {
		if !readOnly {
			return PublicResponse{}, commerce.ErrPerformanceOperationUnavailable
		}
		return p.performanceResponse(200, "PerformanceAdmissionOriginalReadResultV1", map[string]any{"kind": "not_located"}, "")
	}
	if original.Record == nil {
		return PublicResponse{}, commerce.ErrPerformanceOperationUnavailable
	}
	if readOnly {
		return p.performanceResponse(200, "PerformanceAdmissionOriginalReadResultV1", map[string]any{"kind": "located", "original": original.Record.Write}, "")
	}
	return p.performanceResponse(status, "PerformanceAdmissionWriteResultV1", original.Record.Write, "")
}
func (p *PublicCore) authorGenerationAdmission(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.authorGenerationReady() {
		return PublicResponse{}, authorGenerationPublicError(commerce.ErrPerformanceOperationUnavailable)
	}
	service := p.config.PerformanceOperations
	readOnly := r.OperationID == "readOriginalAuthoringPerformanceOperation"
	var command commerce.CreateAuthoringPerformanceCommand
	var query commerce.PerformanceAdmissionOriginalQuery
	var e error
	if readOnly {
		query, e = service.DecodeAdmissionOriginal(r.Body)
	} else {
		command, e = service.DecodeAccept(r.Body, r.IdempotencyKey)
	}
	if e != nil {
		return PublicResponse{}, authorGenerationPublicError(e)
	}
	intent := "operation_create"
	if readOnly {
		intent = "admission_original"
	}
	actor := authorGenerationActor(r, intent)
	actualOwner, e := commerce.PerformanceOperationScopeHash(actor)
	if e != nil {
		return PublicResponse{}, authorGenerationPublicError(e)
	}
	requestOwner := command.Request.OwnerScopeHash
	if readOnly {
		requestOwner = query.OwnerScopeHash
	}
	if requestOwner != actualOwner {
		return PublicResponse{}, authorGenerationPublicError(commerce.ErrPerformanceOperationInvalid)
	}
	var response PublicResponse
	uow := p.config.UnitOfWork
	if !readOnly && p.config.AuthorGenerationWriteUnitOfWork != nil {
		uow = p.config.AuthorGenerationWriteUnitOfWork
	}
	knowledge, e := uow.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.authorGenerationAuthority(tx, r, true); e != nil {
			return e
		}
		var original commerce.StoredPerformanceAdmissionOriginal
		var e error
		if readOnly {
			original, e = service.InspectAdmission(tx, actor, query)
		} else {
			original, e = service.FindAdmissionForCommand(tx, actor, command)
		}
		if e != nil {
			return e
		}
		if !readOnly && !original.Located {
			if p.config.AuthorGenerationAdmitter == nil {
				return commerce.ErrPerformanceOperationUnavailable
			}
			if e = p.config.AuthorGenerationAdmitter.AdmitAuthorGeneration(tx, r.Subject, command); e != nil {
				return e
			}
			original, e = service.FindAdmissionForCommand(tx, actor, command)
			if e != nil {
				return e
			}
			if !original.Located {
				return commerce.ErrPerformanceOperationUnavailable
			}
		}
		status := 202
		if readOnly {
			status = 200
		}
		response, e = p.authorGenerationAdmissionResponse(status, original, readOnly)
		if e != nil {
			return e
		}
		return p.authorGenerationAuthority(tx, r, false)
	})
	// Unknown COMMIT knowledge precedes error mapping and every recovery probe.
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, p.authorGenerationRollbackError(ctx, r, e)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}

func (p *PublicCore) authorGenerationRead(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.authorGenerationReady() {
		return PublicResponse{}, authorGenerationPublicError(commerce.ErrPerformanceOperationUnavailable)
	}
	service := p.config.PerformanceOperations
	intent := "operation_current"
	var query commerce.PerformanceTerminalOriginalQuery
	var e error
	if r.OperationID == "readOriginalAuthoringPerformanceTerminal" {
		intent = "terminal_original"
		query, e = service.DecodeTerminalOriginal(r.Body)
		if e != nil {
			return PublicResponse{}, authorGenerationPublicError(e)
		}
	}
	if r.OperationID == "getAuthoringPerformanceWallet" {
		intent = "wallet_view"
	}
	actor := authorGenerationActor(r, intent)
	var response PublicResponse
	knowledge, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.authorGenerationAuthority(tx, r, true); e != nil {
			return e
		}
		var e error
		switch r.OperationID {
		case "getAuthoringPerformanceWallet":
			wallet, err := service.ReadWallet(tx, actor)
			if err != nil {
				return err
			}
			response, e = p.performanceResponse(200, "PerformanceAuthorWalletV1", wallet, "")
		case "getAuthoringPerformanceOperationState":
			state, err := service.ReadCurrent(tx, actor, r.Parameters["operationId"])
			if err != nil {
				return err
			}
			response, e = p.performanceResponse(200, "PerformanceOperationStateV1", state, "")
		case "readOriginalAuthoringPerformanceTerminal":
			original, err := service.InspectTerminal(tx, actor, query)
			if err != nil {
				return err
			}
			if !original.Located {
				response, e = p.performanceResponse(200, "PerformanceTerminalOriginalReadResultV1", map[string]any{"kind": "not_located"}, "")
			} else {
				if original.Record == nil {
					return commerce.ErrPerformanceOperationUnavailable
				}
				response, e = p.performanceResponse(200, "PerformanceTerminalOriginalReadResultV1", map[string]any{"kind": "located", "terminal": original.Record.Terminal}, "")
			}
		default:
			return commerce.ErrPerformanceOperationInvalid
		}
		if e != nil {
			return e
		}
		return p.authorGenerationAuthority(tx, r, false)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, p.authorGenerationRollbackError(ctx, r, e)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
