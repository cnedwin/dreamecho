package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
)

const contentRequestLimit = 1048576
const contentDefinitionLimit = 983040

func contentProblem(reason string, limit int) error {
	details := map[string]any{"reason": reason}
	if limit > 0 {
		details["limitBytes"] = limit
	}
	return DetailedPublicFailure{PublicFailure: PublicFailure{422, "DREAMECHO_CONTENT_DRAFT_INVALID", false}, Details: details}
}
func contentPublicError(err error) error {
	var detailed DetailedPublicFailure
	if errors.As(err, &detailed) {
		return detailed
	}
	switch {
	case errors.Is(err, content.ErrPreconditionRequired):
		return PublicFailure{428, "DREAMECHO_OPERATION_PRECONDITION_REQUIRED", false}
	case errors.Is(err, content.ErrETagConflict):
		return DetailedPublicFailure{PublicFailure: PublicFailure{412, "DREAMECHO_CONTENT_ETAG_CONFLICT", false}, Details: map[string]any{"reason": "etag_conflict"}}
	case errors.Is(err, content.ErrRevisionLimit):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_CONTENT_REVISION_EXHAUSTED", false}, Details: map[string]any{"reason": "revision_exhausted", "maxRevision": content.MaxRevision}}
	case errors.Is(err, content.ErrSuppressed):
		return DetailedPublicFailure{PublicFailure: PublicFailure{422, "DREAMECHO_CONTENT_SUPPRESSED", false}, Details: map[string]any{"reason": "content_suppressed"}}
	case errors.Is(err, content.ErrUnsupportedDraft):
		return contentProblem("unsupported_draft_feature", 0)
	case errors.Is(err, content.ErrInvalid):
		return contentProblem("draft_invalid", 0)
	case errors.Is(err, content.ErrConflict):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(err, content.ErrNotFound):
		return PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
	default:
		return publicError(err)
	}
}
func contentOwner(r PublicRequest) content.Scope {
	return content.Scope{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, Region: r.Subject.Region}
}
func (p *PublicCore) contentReady() bool {
	return p != nil && p.config.Content != nil && p.config.Identity != nil && p.config.UnitOfWork != nil && p.config.Coordinator != nil && p.config.Coordinator.ready() && p.config.Validator != nil
}
func (p *PublicCore) contentAuthorize(ctx context.Context, r PublicRequest) error {
	return p.config.Identity.AuthorizeInTransaction(ctx, r.Subject, "AUTHOR", time.Now())
}
func (p *PublicCore) contentAdmission(ctx context.Context, r PublicRequest) error {
	if err := p.contentAuthorize(ctx, r); err != nil {
		return err
	}
	// Reenter the already-held account authority after content locks and body
	// serialization. SHARE locks cannot prevent a proof's passive expiry.
	return p.contentAuthority(ctx, r, false)
}
func (p *PublicCore) contentAuthority(ctx context.Context, r PublicRequest, lock bool) error {
	_, err := p.config.Coordinator.authority(ctx, ownerScope(r.Subject), lock)
	if errors.Is(err, ErrNotFound) {
		return ErrAuthority
	}
	return err
}
func contentMetadata(m content.Metadata) map[string]any {
	return map[string]any{"packageId": m.PackageID, "draftId": m.DraftID, "revision": m.Revision, "contentHash": m.ContentHash, "etag": m.ETag, "locale": m.Locale}
}
func contentPackage(s content.Snapshot) map[string]any {
	return map[string]any{"packageId": s.Metadata.PackageID, "draftId": s.Metadata.DraftID, "revision": s.Metadata.Revision, "contentHash": s.Metadata.ContentHash, "etag": s.Metadata.ETag, "status": "draft", "definition": json.RawMessage(s.DefinitionJSON)}
}
func contentSnapshot(s content.Snapshot) map[string]any {
	if s.Availability == "erased" {
		return map[string]any{"availability": "erased", "erasureScope": s.ErasureScope, "metadata": contentMetadata(s.Metadata), "erasedAt": stamp(s.ErasedAt)}
	}
	return map[string]any{"availability": "available", "package": contentPackage(s), "locale": s.Metadata.Locale}
}
func contentReceipt(c content.CreationReceipt) map[string]any {
	return map[string]any{"operationId": c.OperationID, "operationType": "package.create", "targetId": "content-packages", "idempotencyKey": c.IdempotencyKey, "requestFingerprint": c.RequestFingerprint, "metadata": contentMetadata(c.Metadata), "createdAt": stamp(c.CreatedAt)}
}
func contentLocated(c content.Creation) map[string]any {
	return map[string]any{"kind": "located", "receipt": contentReceipt(c.Receipt), "snapshot": contentSnapshot(c.Snapshot)}
}
func (p *PublicCore) contentResponse(status int, ref string, value any, etag string) (PublicResponse, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	raw, err = canonical(raw)
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	if len(raw) > contentRequestLimit {
		return PublicResponse{}, contentProblem("response_too_large", contentRequestLimit)
	}
	if p.config.Validator.Validate("#/$defs/"+ref, raw) != nil {
		return PublicResponse{}, unavailable()
	}
	headers := map[string]string{"Cache-Control": "no-store"}
	if etag != "" {
		headers["ETag"] = etag
	}
	return PublicResponse{Status: status, Body: raw, Headers: headers}, nil
}

func (p *PublicCore) createContentPackage(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.contentReady() {
		return PublicResponse{}, unavailable()
	}
	if !content.WithinWorldSourceRequestBudget(r.Body) {
		return PublicResponse{}, contentProblem("request_too_large", contentRequestLimit)
	}
	canonicalRequest, err := canonical(r.Body)
	if err != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var bounds struct{ Definition json.RawMessage }
	if json.Unmarshal(canonicalRequest, &bounds) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	if len(bounds.Definition) > contentDefinitionLimit {
		return PublicResponse{}, contentProblem("definition_too_large", contentDefinitionLimit)
	}
	decoded, err := p.config.Content.DecodeCreate(canonicalRequest)
	if err != nil {
		return PublicResponse{}, contentPublicError(err)
	}
	operationID, err := newPublicID("operation")
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	packageID, err := newPublicID("package")
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	draftID, err := newPublicID("draft")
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
		if err := p.config.Content.LockCreationKey(tx, contentOwner(r), r.IdempotencyKey); err != nil {
			return err
		}
		if err := p.contentAdmission(tx, r); err != nil {
			return err
		}
		original, err := p.config.Content.InspectCreation(tx, contentOwner(r), r.IdempotencyKey, decoded.RequestFingerprint)
		if errors.Is(err, content.ErrNotFound) {
			original, err = p.config.Content.Create(tx, contentOwner(r), content.CreateCommand{OperationID: operationID, PackageID: packageID, DraftID: draftID, IdempotencyKey: r.IdempotencyKey, RequestJSON: canonicalRequest, SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion})
		}
		if err != nil {
			return err
		}
		if original.Receipt.RequestFingerprint != decoded.RequestFingerprint || original.Receipt.Metadata != original.Snapshot.Metadata {
			return content.ErrConflict
		}
		if original.Snapshot.Availability == "erased" {
			response, err = p.contentResponse(410, "ContentPackageCreationErased", contentLocated(original), original.Snapshot.Metadata.ETag)
		} else if original.Snapshot.Availability == "available" {
			// Preflight every read envelope while writes can still roll back. No
			// immutable snapshot may commit with a response it cannot deliver.
			if _, err = p.contentResponse(200, "ContentDraftSnapshot", contentSnapshot(original.Snapshot), ""); err != nil {
				return err
			}
			if _, err = p.contentResponse(200, "ContentPackageCreationReadResult", contentLocated(original), ""); err != nil {
				return err
			}
			response, err = p.contentResponse(201, "ContentPackage", contentPackage(original.Snapshot), original.Snapshot.Metadata.ETag)
		} else {
			return ErrInvalid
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

func (p *PublicCore) getContentPackage(ctx context.Context, r PublicRequest) (PublicResponse, error) {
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
		snapshot, err := p.config.Content.GetSnapshot(tx, contentOwner(r), r.Parameters["packageId"])
		if err != nil {
			return err
		}
		response, err = p.contentResponse(200, "ContentDraftSnapshot", contentSnapshot(snapshot), snapshot.Metadata.ETag)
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
func (p *PublicCore) readContentPackageCreation(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.contentReady() {
		return PublicResponse{}, unavailable()
	}
	raw, err := canonical(r.Body)
	if err != nil || p.config.Validator.Validate("#/$defs/ContentPackageCreationReadQuery", raw) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query struct{ IdempotencyKey, RequestFingerprint string }
	if json.Unmarshal(raw, &query) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if err := p.contentAuthorize(tx, r); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, false); err != nil {
			return err
		}
		original, err := p.config.Content.InspectCreation(tx, contentOwner(r), query.IdempotencyKey, query.RequestFingerprint)
		if errors.Is(err, content.ErrNotFound) {
			response, err = p.contentResponse(200, "ContentPackageCreationReadResult", map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}, "")
		} else if err == nil {
			response, err = p.contentResponse(200, "ContentPackageCreationReadResult", contentLocated(original), original.Snapshot.Metadata.ETag)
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
