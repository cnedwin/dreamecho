package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
)

func generationAdoptionPublicError(e error) error {
	if errors.Is(e, content.ErrGenerationSourceErased) || errors.Is(e, content.ErrGenerationSourceUnavailable) || errors.Is(e, content.ErrGenerationSourceConflict) || errors.Is(e, content.ErrGenerationSourceNotFound) || errors.Is(e, commerce.ErrPerformanceOperationStateConflict) {
		return authorGenerationPublicError(e)
	}
	return contentPublicError(e)
}
func (p *PublicCore) generationAdoption(ctx context.Context, r PublicRequest, original bool) (PublicResponse, error) {
	if p == nil || p.config.GenerationAdoptions == nil || !p.authorGenerationReady() {
		return PublicResponse{}, unavailable()
	}
	scope := contentOwner(r)
	owner, e := content.GenerationSourceScopeHash(scope)
	if e != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var request content.GenerationAdoptionRequest
	var query content.GenerationAdoptionOriginalQuery
	if original {
		if len(r.Body) > 4096 || p.config.Validator.Validate("#/$defs/GenerationAdoptionOriginalQueryV1", r.Body) != nil || json.Unmarshal(r.Body, &query) != nil || query.OwnerScopeHash != owner {
			return PublicResponse{}, publicError(ErrInvalid)
		}
	} else {
		var fp string
		request, fp, e = p.config.GenerationAdoptions.Decode(r.Body)
		if e != nil || request.OwnerScopeHash != owner {
			return PublicResponse{}, publicError(ErrInvalid)
		}
		query = content.GenerationAdoptionOriginalQuery{OwnerScopeHash: owner, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp}
	}
	var response PublicResponse
	knowledge, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.authorGenerationAuthority(tx, r, true); e != nil {
			return e
		}
		deliver := func(saved content.StoredGenerationAdoption, status int) error {
			var e error
			response, e = p.contentResponse(status, "GenerationAdoptionOriginalResultV1", map[string]any{"kind": "located", "receipt": saved.Receipt}, "")
			if e != nil {
				return e
			}
			return p.authorGenerationAuthority(tx, r, false)
		}
		saved, e := p.config.GenerationAdoptions.Inspect(tx, scope, query)
		if e == nil {
			return deliver(saved, 200)
		}
		if !errors.Is(e, content.ErrNotFound) {
			return e
		}
		if original {
			response, e = p.contentResponse(200, "GenerationAdoptionOriginalResultV1", map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}, "")
			if e != nil {
				return e
			}
			return p.authorGenerationAuthority(tx, r, false)
		}
		if e = p.config.GenerationAdoptions.LockCommand(tx, scope, query.IdempotencyKey); e != nil {
			return e
		}
		if saved, e = p.config.GenerationAdoptions.Inspect(tx, scope, query); e == nil {
			return deliver(saved, 200)
		} else if !errors.Is(e, content.ErrNotFound) {
			return e
		}
		if p.config.GenerationSources == nil {
			return content.ErrGenerationSourceUnavailable
		}
		actor := content.GenerationSourceActor{Scope: scope, Purpose: "author_result_read", SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, SubjectExpiresAt: r.Subject.ExpiresAt.UTC().Format(time.RFC3339Nano)}
		if _, e = p.config.GenerationSources.LockGovernance(tx, actor, content.GenerationWriteLock); e != nil {
			return e
		}
		// Retain Gov -> source operation advisory before ReadCurrent pins control
		// FOR SHARE. Cancellation uses advisory -> control UPDATE in this order.
		if e = p.config.GenerationAdoptions.LockSourceOperation(tx, actor, request.Source); e != nil {
			return e
		}
		state, e := p.config.PerformanceOperations.ReadCurrent(tx, authorGenerationActor(r, "operation_current"), request.Source.OperationID)
		if e != nil {
			return e
		}
		if state.Body.Terminal == nil || state.Body.Status != "committed" {
			return commerce.ErrPerformanceOperationStateConflict
		}
		var purpose struct {
			Kind   string `json:"kind"`
			Editor struct {
				Kind             string `json:"kind"`
				CharacterAssetID string `json:"characterAssetId"`
				PackageID        string `json:"packageId"`
			} `json:"editor"`
		}
		task := state.Body.Admission.Body.Binding.Task
		if json.Unmarshal(task.Purpose, &purpose) != nil || purpose.Kind != "account_generation" || (request.Target.Kind == "character_asset" && (purpose.Editor.Kind != "character_asset" || purpose.Editor.CharacterAssetID != request.Target.CharacterAssetID)) || (request.Target.Kind == "world_draft" && (purpose.Editor.Kind != "world_draft" || purpose.Editor.PackageID != request.Target.PackageID)) || (request.Field == "tags" && task.Selection.Capability != "ugc_tags") || (request.Field != "tags" && task.Selection.Capability != "ugc_text") {
			return commerce.ErrPerformanceOperationStateConflict
		}
		var terminal commerce.PerformanceCommittedTerminalBody
		if json.Unmarshal(state.Body.Terminal.Body, &terminal) != nil || terminal.Kind != "committed" {
			return commerce.ErrPerformanceOperationStateConflict
		}
		ref := terminal.Result.Source
		sourceRef := content.GenerationSourceReference{OwnerScopeHash: ref.OwnerScopeHash, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ContentHash: ref.ContentHash}
		source, e := p.config.GenerationSources.Read(tx, actor, sourceRef)
		if e != nil {
			return e
		}
		q := authorGenerationResultQuery{OwnerScopeHash: request.Source.OwnerScopeHash, OperationID: request.Source.OperationID, AdmissionContentHash: request.Source.AdmissionContentHash, TerminalContentHash: request.Source.TerminalContentHash, ResultID: request.Source.ResultID, ResultContentHash: request.Source.ResultContentHash}
		// Reuse the governed result decoder, including accepted maxTags. Its result
		// is only a validated body candidate; Content owns the target revision write.
		if _, e = p.authorGenerationResultResponse(state, source, q); e != nil {
			return e
		}
		id, e := newPublicID("operation")
		if e != nil {
			return e
		}
		saved, e = p.config.GenerationAdoptions.Adopt(tx, content.GenerationAdoptionCommand{Actor: actor, OperationID: id, IdempotencyKey: query.IdempotencyKey, RequestFingerprint: query.RequestFingerprint, Request: request, ResultSource: sourceRef})
		if e != nil {
			return e
		}
		status := 201
		if saved.Replayed {
			status = 200
		}
		return deliver(saved, status)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, generationAdoptionPublicError(e)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
