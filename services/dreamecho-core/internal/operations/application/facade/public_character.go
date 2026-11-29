package facade

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	"encoding/json"
	"errors"
)

const characterRequestLimit = 131072

func characterMetadata(m content.CharacterMetadata) map[string]any {
	return map[string]any{"characterAssetId": m.CharacterAssetID, "revision": m.Revision, "contentHash": m.ContentHash, "etag": m.ETag, "status": m.Status, "createdAt": stamp(m.CreatedAt)}
}
func characterSnapshot(s content.CharacterSnapshot) map[string]any {
	if s.Availability == "erased" {
		out := map[string]any{"availability": "erased", "metadata": characterMetadata(s.Metadata), "erasedAt": stamp(s.ErasedAt)}
		if s.ErasureScope != "" && s.ErasureScope != "owner_body_hash" {
			out["erasureScope"] = s.ErasureScope
		}
		return out
	}
	return map[string]any{"availability": "available", "metadata": characterMetadata(s.Metadata), "definition": json.RawMessage(s.DefinitionJSON)}
}
func characterReceipt(r content.CharacterReceipt) map[string]any {
	var previous any
	if r.PreviousMetadata != nil {
		previous = characterMetadata(*r.PreviousMetadata)
	}
	return map[string]any{"operationId": r.OperationID, "operationType": r.OperationType, "targetId": r.TargetID, "idempotencyKey": r.IdempotencyKey, "requestFingerprint": r.RequestFingerprint, "previousMetadata": previous, "metadata": characterMetadata(r.Metadata), "createdAt": stamp(r.CreatedAt)}
}
func characterLocated(w content.CharacterWrite) map[string]any {
	return map[string]any{"kind": "located", "receipt": characterReceipt(w.Receipt), "snapshot": characterSnapshot(w.Snapshot)}
}
func characterHead(h content.CharacterHead) map[string]any {
	return map[string]any{"metadata": characterMetadata(h.Metadata), "headOperationId": h.HeadOperationID, "snapshot": characterSnapshot(h.Snapshot)}
}
func characterPublicError(err error) error {
	switch {
	case errors.Is(err, content.ErrCharacterCatalogLimit):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_CHARACTER_CATALOG_EXHAUSTED", false}, Details: map[string]any{"reason": "catalog_exhausted", "maximum": content.MaxRevision}}
	case errors.Is(err, content.ErrCharacterCursor):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_CHARACTER_CURSOR_INVALID", false}, Details: map[string]any{"reason": "cursor_invalid"}}
	case errors.Is(err, content.ErrCharacterArchived):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_CHARACTER_ASSET_ARCHIVED", false}, Details: map[string]any{"reason": "character_archived"}}
	case errors.Is(err, content.ErrCharacterTargetMismatch):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(err, content.ErrInvalid):
		return DetailedPublicFailure{PublicFailure: PublicFailure{422, "DREAMECHO_CHARACTER_ASSET_INVALID", false}, Details: map[string]any{"reason": "character_invalid"}}
	default:
		return contentPublicError(err)
	}
}
func (p *PublicCore) characterReady() bool {
	return p != nil && p.config.Characters != nil && p.config.Identity != nil && p.config.UnitOfWork != nil && p.config.Coordinator != nil && p.config.Coordinator.ready() && p.config.Validator != nil
}
func (p *PublicCore) readCharacterProjection(ctx context.Context, r PublicRequest, project func(context.Context) (PublicResponse, error)) (PublicResponse, error) {
	if !p.characterReady() {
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
		return PublicResponse{}, characterPublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
func (p *PublicCore) getCharacterAssetHead(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	return p.readCharacterProjection(ctx, r, func(tx context.Context) (PublicResponse, error) {
		h, err := p.config.Characters.GetHead(tx, contentOwner(r), r.Parameters["characterAssetId"])
		if err != nil {
			return PublicResponse{}, err
		}
		if h.Metadata != h.Snapshot.Metadata {
			return PublicResponse{}, content.ErrInvalid
		}
		return p.contentResponse(200, "CharacterAssetHead", characterHead(h), h.Metadata.ETag)
	})
}
func (p *PublicCore) readCharacterAssetRevision(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.characterReady() {
		return PublicResponse{}, unavailable()
	}
	raw, err := canonical(r.Body)
	if err != nil || p.config.Validator.Validate("#/$defs/CharacterAssetRevisionReadQuery", raw) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var q struct {
		CharacterAssetID string
		Revision         uint64
	}
	if json.Unmarshal(raw, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	return p.readCharacterProjection(ctx, r, func(tx context.Context) (PublicResponse, error) {
		s, err := p.config.Characters.GetVersion(tx, contentOwner(r), q.CharacterAssetID, q.Revision)
		if err != nil {
			return PublicResponse{}, err
		}
		return p.contentResponse(200, "CharacterAssetSnapshot", characterSnapshot(s), "")
	})
}
func (p *PublicCore) readCharacterAssetOriginal(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.characterReady() {
		return PublicResponse{}, unavailable()
	}
	raw, err := canonical(r.Body)
	if err != nil || p.config.Validator.Validate("#/$defs/CharacterAssetOriginalReadQuery", raw) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var q content.CharacterOriginalQuery
	if json.Unmarshal(raw, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	return p.readCharacterProjection(ctx, r, func(tx context.Context) (PublicResponse, error) {
		original, err := p.config.Characters.Inspect(tx, contentOwner(r), q)
		if errors.Is(err, content.ErrNotFound) || errors.Is(err, content.ErrCharacterTargetMismatch) {
			return p.contentResponse(200, "CharacterAssetOriginalReadResult", map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}, "")
		}
		if err != nil {
			return PublicResponse{}, err
		}
		return p.contentResponse(200, "CharacterAssetOriginalReadResult", characterLocated(original), "")
	})
}
func (p *PublicCore) listCharacterAssets(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.characterReady() {
		return PublicResponse{}, unavailable()
	}
	raw, err := canonical(r.Body)
	if err != nil || p.config.Validator.Validate("#/$defs/CharacterAssetListQuery", raw) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var q content.CharacterListQuery
	if json.Unmarshal(raw, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	return p.readCharacterProjection(ctx, r, func(tx context.Context) (PublicResponse, error) {
		page, err := p.config.Characters.List(tx, contentOwner(r), q)
		if err != nil {
			return PublicResponse{}, err
		}
		items := make([]any, 0, len(page.Items))
		for _, item := range page.Items {
			tags := append([]string{}, item.Tags...)
			items = append(items, map[string]any{"metadata": characterMetadata(item.Metadata), "displayName": item.DisplayName, "publicDescription": item.PublicDescription, "tags": tags})
		}
		var next any
		if page.NextCursor != "" {
			next = page.NextCursor
		}
		return p.contentResponse(200, "CharacterAssetList", map[string]any{"items": items, "watermark": page.Watermark, "nextCursor": next}, "")
	})
}
func (p *PublicCore) writeCharacterAsset(ctx context.Context, r PublicRequest, kind string) (PublicResponse, error) {
	if !p.characterReady() {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > characterRequestLimit {
		return PublicResponse{}, contentProblem("request_too_large", characterRequestLimit)
	}
	raw, err := canonical(r.Body)
	if err != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var decoded content.DecodedCharacter
	id, tag := r.Parameters["characterAssetId"], r.Parameters["If-Match"]
	switch kind {
	case "character.create":
		decoded, err = p.config.Characters.DecodeCreate(raw)
	case "character.update":
		decoded, err = p.config.Characters.DecodeUpdate(id, tag, raw)
	case "character.archive":
		decoded, err = p.config.Characters.DecodeArchive(id, tag, raw)
	default:
		return PublicResponse{}, publicError(ErrInvalid)
	}
	if err != nil {
		return PublicResponse{}, characterPublicError(err)
	}
	operationID, err := newPublicID("operation")
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	target := id
	if kind == "character.create" {
		target = "character-assets"
		id, err = newPublicID("characterasset")
		if err != nil {
			return PublicResponse{}, unavailable()
		}
	}
	query := content.CharacterOriginalQuery{OperationType: kind, TargetID: target, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: decoded.RequestFingerprint}
	command := content.CharacterCreateCommand{OperationID: operationID, CharacterAssetID: id, IdempotencyKey: r.IdempotencyKey, IfMatch: tag, RequestJSON: raw, SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if err := p.contentAuthorize(tx, r); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, true); err != nil {
			return err
		}
		if err := p.config.Characters.LockOwner(tx, contentOwner(r)); err != nil {
			return err
		}
		if err := p.config.Characters.LockKey(tx, contentOwner(r), r.IdempotencyKey); err != nil {
			return err
		}
		if err := p.contentAdmission(tx, r); err != nil {
			return err
		}
		original, err := p.config.Characters.Inspect(tx, contentOwner(r), query)
		if errors.Is(err, content.ErrNotFound) {
			switch kind {
			case "character.create":
				original, err = p.config.Characters.Create(tx, contentOwner(r), command)
			case "character.update":
				original, err = p.config.Characters.Update(tx, contentOwner(r), command)
			case "character.archive":
				original, err = p.config.Characters.Archive(tx, contentOwner(r), command)
			}
		}
		if err != nil {
			return err
		}
		receipt := original.Receipt
		m := receipt.Metadata
		if receipt.OperationType != kind || receipt.TargetID != target || receipt.IdempotencyKey != r.IdempotencyKey || receipt.RequestFingerprint != decoded.RequestFingerprint || m != original.Snapshot.Metadata || m.Validate() != nil || !receipt.CreatedAt.Equal(m.CreatedAt) {
			return content.ErrConflict
		}
		if kind == "character.create" {
			if receipt.PreviousMetadata != nil || m.Revision != 1 || m.Status != "active" || m.ContentHash != decoded.ContentHash {
				return content.ErrConflict
			}
		} else {
			before := receipt.PreviousMetadata
			if before == nil || before.Validate() != nil || before.CharacterAssetID != id || m.CharacterAssetID != id || before.Revision >= content.MaxRevision || m.Revision != before.Revision+1 || before.ETag != tag || before.Status != "active" {
				return content.ErrConflict
			}
			if kind == "character.update" && (m.Status != "active" || m.ContentHash != decoded.ContentHash) {
				return content.ErrConflict
			}
			if kind == "character.archive" && (m.Status != "archived" || m.ContentHash != before.ContentHash) {
				return content.ErrConflict
			}
		}
		if original.Snapshot.Availability == "erased" {
			response, err = p.contentResponse(410, "CharacterAssetCommittedErased", characterLocated(original), m.ETag)
		} else if original.Snapshot.Availability == "available" {
			for _, candidate := range []struct {
				ref   string
				value any
			}{{"CharacterAssetSnapshot", characterSnapshot(original.Snapshot)}, {"CharacterAssetHead", characterHead(content.CharacterHead{Metadata: m, HeadOperationID: receipt.OperationID, Snapshot: original.Snapshot})}, {"CharacterAssetOriginalReadResult", characterLocated(original)}} {
				if _, err = p.contentResponse(200, candidate.ref, candidate.value, ""); err != nil {
					return err
				}
			}
			status := 200
			if kind == "character.create" {
				status = 201
			}
			response, err = p.contentResponse(status, "CharacterAssetWriteResult", characterLocated(original), m.ETag)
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
		return PublicResponse{}, characterPublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
