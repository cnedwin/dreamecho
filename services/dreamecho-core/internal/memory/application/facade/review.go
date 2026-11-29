package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type RecordPageQuery = domain.RecordPageQuery
type RecordPage = domain.RecordPage

func (s *Service) ListRecords(ctx context.Context, v Scope, c RecordPageQuery) (RecordPage, error) {
	if !s.ready(v) || !typedID(c.ObserverID, "character") || c.Limit < 1 || c.Limit > 100 || len(c.Cursor) > 2048 || (c.Layer != "" && c.Layer != "L4") || (c.RequireComplete && (c.Layer != "L4" || c.Cursor != "")) {
		return RecordPage{}, ErrInvalid
	}
	r, ok := s.repository.(ports.ReviewRepository)
	if !ok {
		return RecordPage{}, ErrInvalid
	}
	return r.ListRecords(ctx, v, c)
}
