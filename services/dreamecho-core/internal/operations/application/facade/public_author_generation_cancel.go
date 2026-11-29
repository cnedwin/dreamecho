package facade

import (
	"context"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

// An installed coordinator may prove exclusion of an actual assigned worker.
// User intent alone never supplies a negative proof or releases a reservation.
type PublicAuthorGenerationCanceller interface {
	CancelAuthorGeneration(context.Context, identity.Subject, commerce.PerformanceCancellationCommand) error
}

func (p *PublicCore) authorGenerationCancellationResponse(original commerce.StoredPerformanceCancellationOriginal, readOnly bool) (PublicResponse, error) {
	if !original.Located {
		if !readOnly {
			return PublicResponse{}, commerce.ErrPerformanceOperationUnavailable
		}
		return p.performanceResponse(200, "PerformanceCancellationOriginalReadResultV1", map[string]any{"kind": "not_located"}, "")
	}
	if original.Write == nil {
		return PublicResponse{}, commerce.ErrPerformanceOperationUnavailable
	}
	if readOnly {
		return p.performanceResponse(200, "PerformanceCancellationOriginalReadResultV1", map[string]any{"kind": "located", "original": *original.Write}, "")
	}
	return p.performanceResponse(200, "PerformanceCancellationWriteResultV1", *original.Write, "")
}
func (p *PublicCore) authorGenerationCancellation(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.authorGenerationReady() {
		return PublicResponse{}, authorGenerationPublicError(commerce.ErrPerformanceOperationUnavailable)
	}
	service := p.config.PerformanceOperations
	readOnly := r.OperationID == "readOriginalAuthoringPerformanceCancellation"
	var command commerce.PerformanceCancellationCommand
	var query commerce.PerformanceCancellationOriginalQuery
	var e error
	intent := "cancellation_create"
	if readOnly {
		intent = "cancellation_original"
		query, e = service.DecodeCancellationOriginal(r.Body)
	} else {
		command, e = service.DecodeCancellation(r.Body, r.Parameters["operationId"], r.IdempotencyKey)
		if e == nil {
			query = commerce.PerformanceCancellationOriginalQuery{OperationType: "authoring_performance_operation.cancel", TargetID: command.OperationID, OwnerScopeHash: command.Request.OwnerScopeHash, IdempotencyKey: command.IdempotencyKey, RequestFingerprint: command.RequestFingerprint}
		}
	}
	if e != nil {
		return PublicResponse{}, authorGenerationPublicError(e)
	}
	actor := authorGenerationActor(r, intent)
	owner, e := commerce.PerformanceOperationScopeHash(actor)
	if e != nil || query.OwnerScopeHash != owner {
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
		original, e := service.InspectCancellation(tx, actor, query)
		if e != nil {
			return e
		}
		if !readOnly && !original.Located {
			state, e := service.ReadCancellationCurrent(tx, actor, command.OperationID)
			if e != nil {
				return e
			}
			if state.Body.Admission.Metadata.ContentHash != command.Request.AdmissionContentHash {
				return commerce.ErrPerformanceOperationStateConflict
			}
			if state.Body.Terminal != nil {
				fingerprint, e := commerce.PerformanceAdmissionFingerprint(state.Body.Admission.Body.Binding)
				if e != nil {
					return e
				}
				terminal, e := service.InspectTerminal(tx, actor, commerce.PerformanceTerminalOriginalQuery{OwnerScopeHash: owner, OperationID: command.OperationID, AdmissionContentHash: command.Request.AdmissionContentHash, AdmissionRequestFingerprint: fingerprint})
				if e != nil {
					return e
				}
				if !terminal.Located || terminal.Record == nil || terminal.Record.Terminal.Metadata.ContentHash != state.Body.Terminal.Metadata.ContentHash {
					return commerce.ErrPerformanceOperationUnavailable
				}
				if _, e = service.Cancel(tx, actor, command, commerce.ApprovedPerformanceCancellation{ExistingTerminal: terminal.Record}); e != nil {
					return e
				}
			} else {
				if state.Body.Status == "prepared" || state.Body.Status == "reconciling" {
					return commerce.ErrPerformanceOperationStateConflict
				}
				if p.config.AuthorGenerationCanceller == nil {
					return commerce.ErrPerformanceOperationUnavailable
				}
				if e = p.config.AuthorGenerationCanceller.CancelAuthorGeneration(tx, r.Subject, command); e != nil {
					return e
				}
			}
			original, e = service.InspectCancellation(tx, actor, query)
			if e != nil {
				return e
			}
			if !original.Located {
				return commerce.ErrPerformanceOperationUnavailable
			}
		}
		response, e = p.authorGenerationCancellationResponse(original, readOnly)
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
