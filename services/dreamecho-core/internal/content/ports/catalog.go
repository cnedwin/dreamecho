package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

type DraftCatalogStore interface {
	ListDraftCatalog(context.Context, domain.Scope, domain.DraftCatalogScan) (domain.DraftCatalogScanPage, error)
}
type DraftCatalogCursorCodec interface {
	Encode(domain.Scope, domain.DraftListQuery, domain.DraftCatalogPosition) (string, error)
	Decode(domain.Scope, domain.DraftListQuery, string) (domain.DraftCatalogPosition, error)
}
