package facade

import (
	"context"
	"encoding/json"
	"errors"

	content "dreamecho.local/core/internal/content/application/facade"
)

func revisionMetadata(m content.RevisionMetadata) map[string]any {
	return map[string]any{"packageId": m.PackageID, "draftId": m.DraftID, "revision": m.Revision, "contentHash": m.ContentHash, "etag": m.ETag, "locale": m.Locale}
}
func revisionSnapshot(s content.RevisionSnapshot) map[string]any {
	if s.Availability == "erased" {
		return map[string]any{"availability": "erased", "erasureScope": s.ErasureScope, "metadata": revisionMetadata(s.Metadata), "erasedAt": stamp(s.ErasedAt)}
	}
	return map[string]any{"availability": "available", "metadata": revisionMetadata(s.Metadata), "definition": json.RawMessage(s.DefinitionJSON)}
}
func revisionHead(h content.DraftHead) map[string]any {
	return map[string]any{"metadata": revisionMetadata(h.Metadata), "headOperationId": h.HeadOperationID, "snapshot": revisionSnapshot(h.Snapshot)}
}
func revisionReceipt(r content.UpdateReceipt) map[string]any {
	return map[string]any{"operationId": r.OperationID, "operationType": "package.update", "targetId": r.Metadata.PackageID, "idempotencyKey": r.IdempotencyKey, "requestFingerprint": r.RequestFingerprint, "previousMetadata": revisionMetadata(r.PreviousMetadata), "metadata": revisionMetadata(r.Metadata), "createdAt": stamp(r.CreatedAt)}
}
func revisionLocated(u content.Update) map[string]any {
	return map[string]any{"kind": "located", "receipt": revisionReceipt(u.Receipt), "snapshot": revisionSnapshot(u.Snapshot)}
}

func (p *PublicCore) readContentProjection(ctx context.Context, r PublicRequest, project func(context.Context) (PublicResponse, error)) (PublicResponse, error) {
	if !p.contentReady() {
		return PublicResponse{}, unavailable()
	}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if err := p.contentAuthorize(tx, r); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, false); err != nil {
			return err
		}
		var err error
		response, err = project(tx)
		if err != nil {
			return err
		}
		return p.contentAdmission(tx, r)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, contentPublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
func (p *PublicCore) getContentDraftHead(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	return p.readContentProjection(ctx, r, func(tx context.Context) (PublicResponse, error) {
		head, err := p.config.Content.GetHead(tx, contentOwner(r), r.Parameters["packageId"])
		if err != nil {
			return PublicResponse{}, err
		}
		if head.Metadata != head.Snapshot.Metadata {
			return PublicResponse{}, content.ErrInvalid
		}
		return p.contentResponse(200, "ContentDraftHead", revisionHead(head), head.Metadata.ETag)
	})
}
func (p *PublicCore) readContentDraftRevision(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.contentReady() {
		return PublicResponse{}, unavailable()
	}
	raw, err := canonical(r.Body)
	if err != nil || p.config.Validator.Validate("#/$defs/ContentDraftRevisionReadQuery", raw) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query struct {
		PackageID string
		Revision  uint64
	}
	if json.Unmarshal(raw, &query) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	return p.readContentProjection(ctx, r, func(tx context.Context) (PublicResponse, error) {
		snapshot, err := p.config.Content.ReadRevision(tx, contentOwner(r), query.PackageID, query.Revision)
		if err != nil {
			return PublicResponse{}, err
		}
		return p.contentResponse(200, "ContentRevisionSnapshot", revisionSnapshot(snapshot), "")
	})
}
func (p *PublicCore) readContentDraftUpdate(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.contentReady() {
		return PublicResponse{}, unavailable()
	}
	raw, err := canonical(r.Body)
	if err != nil || p.config.Validator.Validate("#/$defs/ContentDraftUpdateReadQuery", raw) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query struct{ PackageID, IdempotencyKey, RequestFingerprint string }
	if json.Unmarshal(raw, &query) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	return p.readContentProjection(ctx, r, func(tx context.Context) (PublicResponse, error) {
		original, err := p.config.Content.InspectUpdate(tx, contentOwner(r), query.PackageID, query.IdempotencyKey, query.RequestFingerprint)
		if errors.Is(err, content.ErrNotFound) || errors.Is(err, content.ErrUpdateTargetMismatch) {
			return p.contentResponse(200, "ContentDraftUpdateReadResult", map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}, "")
		}
		if err != nil {
			return PublicResponse{}, err
		}
		return p.contentResponse(200, "ContentDraftUpdateReadResult", revisionLocated(original), "")
	})
}

func (p *PublicCore) updateContentDraft(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.contentReady() {
		return PublicResponse{}, unavailable()
	}
	if !content.WithinWorldSourceRequestBudget(r.Body) {
		return PublicResponse{}, contentProblem("request_too_large", contentRequestLimit)
	}
	raw, err := canonical(r.Body)
	if err != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var bounds struct{ Definition json.RawMessage }
	if json.Unmarshal(raw, &bounds) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	if len(bounds.Definition) > contentDefinitionLimit {
		return PublicResponse{}, contentProblem("definition_too_large", contentDefinitionLimit)
	}
	id, tag := r.Parameters["packageId"], r.Parameters["If-Match"]
	decoded, err := p.config.Content.DecodeUpdate(id, tag, raw)
	if err != nil {
		return PublicResponse{}, contentPublicError(err)
	}
	operationID, err := newPublicID("operation")
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if err := p.contentAuthorize(tx, r); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, true); err != nil {
			return err
		}
		if err := p.config.Content.LockUpdateKey(tx, contentOwner(r), r.IdempotencyKey); err != nil {
			return err
		}
		if err := p.contentAdmission(tx, r); err != nil {
			return err
		}
		original, err := p.config.Content.InspectUpdate(tx, contentOwner(r), id, r.IdempotencyKey, decoded.RequestFingerprint)
		if errors.Is(err, content.ErrNotFound) {
			original, err = p.config.Content.Update(tx, contentOwner(r), content.UpdateCommand{OperationID: operationID, PackageID: id, IdempotencyKey: r.IdempotencyKey, IfMatch: tag, RequestJSON: raw, SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion})
		}
		if err != nil {
			return err
		}
		receipt := original.Receipt
		if receipt.Metadata != original.Snapshot.Metadata || receipt.Metadata.PackageID != id || receipt.PreviousMetadata.PackageID != id || receipt.Metadata.DraftID != receipt.PreviousMetadata.DraftID || receipt.PreviousMetadata.Revision >= content.MaxRevision || receipt.Metadata.Revision != receipt.PreviousMetadata.Revision+1 || receipt.IdempotencyKey != r.IdempotencyKey || receipt.RequestFingerprint != decoded.RequestFingerprint || receipt.PreviousMetadata.ETag != tag {
			return content.ErrConflict
		}
		if original.Snapshot.Availability == "erased" {
			response, err = p.contentResponse(410, "ContentDraftUpdateErased", revisionLocated(original), receipt.Metadata.ETag)
		} else if original.Snapshot.Availability == "available" {
			// Every representation must fit while the original transaction can
			// still roll back. A head response is preflighted at this revision;
			// replay never moves the actual current head backwards.
			for _, candidate := range []struct {
				ref   string
				value any
			}{
				{"ContentRevisionSnapshot", revisionSnapshot(original.Snapshot)},
				{"ContentDraftHead", revisionHead(content.DraftHead{Metadata: receipt.Metadata, HeadOperationID: receipt.OperationID, Snapshot: original.Snapshot})},
				{"ContentDraftUpdateReadResult", revisionLocated(original)},
			} {
				if _, err = p.contentResponse(200, candidate.ref, candidate.value, ""); err != nil {
					return err
				}
			}
			response, err = p.contentResponse(200, "ContentDraftUpdateLocated", revisionLocated(original), receipt.Metadata.ETag)
		} else {
			return content.ErrInvalid
		}
		if err != nil {
			return err
		}
		return p.contentAdmission(tx, r)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, contentPublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
