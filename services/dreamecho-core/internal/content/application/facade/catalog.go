package facade

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type DraftListQuery = domain.DraftListQuery
type DraftSummary = domain.DraftSummary
type DraftPage = domain.DraftPage

var ErrDraftCatalogCursor = domain.ErrDraftCatalogCursor
var ErrDraftCatalogUnavailable = domain.ErrDraftCatalogUnavailable

type DraftCatalogService struct {
	store   ports.DraftCatalogStore
	cursors ports.DraftCatalogCursorCodec
}

func NewDraftCatalogService(s ports.DraftCatalogStore, c ports.DraftCatalogCursorCodec) *DraftCatalogService {
	return &DraftCatalogService{s, c}
}
func (s *DraftCatalogService) ListDrafts(ctx context.Context, scope Scope, q DraftListQuery) (DraftPage, error) {
	if s == nil || s.store == nil || s.cursors == nil {
		return DraftPage{}, ErrDraftCatalogUnavailable
	}
	if scope.Validate() != nil || q.Limit < 1 || q.Limit > 32 || len(q.Cursor) > 4096 {
		return DraftPage{}, ErrInvalid
	}
	scan := domain.DraftCatalogScan{Query: q}
	if q.Cursor != "" {
		var e error
		scan.Position, e = s.cursors.Decode(scope, q, q.Cursor)
		if e != nil {
			return DraftPage{}, e
		}
		scan.Initialized = true
	}
	page, e := s.store.ListDraftCatalog(ctx, scope, scan)
	if e != nil {
		return DraftPage{}, e
	}
	out := DraftPage{Items: page.Items, Watermark: page.Watermark}
	if page.HasMore {
		out.NextCursor, e = s.cursors.Encode(scope, q, page.Last)
		if e != nil {
			return DraftPage{}, e
		}
	}
	// Owner-lock and query waits must not renew an already expired continuation.
	// Recheck the exact incoming cursor before any page or new cursor is exposed.
	if q.Cursor != "" {
		if _, e = s.cursors.Decode(scope, q, q.Cursor); e != nil {
			return DraftPage{}, e
		}
	}
	return out, nil
}
