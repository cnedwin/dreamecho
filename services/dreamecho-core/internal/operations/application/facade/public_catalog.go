package facade

import (
	"context"
	"encoding/json"
	"errors"

	content "dreamecho.local/core/internal/content/application/facade"
)

// The directory projects current authorized summaries; its cursor freezes only
// the monotonic creation set. It does not prove or replay a business write.
func (p *PublicCore) listContentPackages(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if p == nil || p.config.DraftCatalog == nil || p.config.Identity == nil || p.config.UnitOfWork == nil || p.config.Coordinator == nil || !p.config.Coordinator.ready() || p.config.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	raw, err := canonical(r.Body)
	if err != nil || p.config.Validator.Validate("#/$defs/ContentPackageListQuery", raw) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query content.DraftListQuery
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
		page, err := p.config.DraftCatalog.ListDrafts(tx, contentOwner(r), query)
		if err != nil {
			return err
		}
		items := make([]any, 0, len(page.Items))
		for _, item := range page.Items {
			items = append(items, map[string]any{"metadata": revisionMetadata(item.Metadata), "title": item.Title, "updatedAt": stamp(item.UpdatedAt)})
		}
		var cursor any
		if page.NextCursor != "" {
			cursor = page.NextCursor
		}
		response, err = p.contentResponse(200, "ContentPackageList", map[string]any{"items": items, "watermark": page.Watermark, "nextCursor": cursor}, "")
		if err != nil {
			return err
		}
		return p.contentAdmission(tx, r)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if errors.Is(err, content.ErrDraftCatalogCursor) {
		return PublicResponse{}, DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_CONTENT_CURSOR_INVALID", false}, Details: map[string]any{"reason": "content_cursor_invalid"}}
	}
	if err != nil {
		return PublicResponse{}, contentPublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
