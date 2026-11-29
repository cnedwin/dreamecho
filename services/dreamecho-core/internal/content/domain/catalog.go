package domain

import (
	"errors"
	"time"
)

var ErrDraftCatalogCursor = errors.New("invalid private draft catalog cursor")
var ErrDraftCatalogUnavailable = errors.New("private draft catalog is not configured")

type DraftListQuery struct {
	Limit  uint64
	Cursor string
}
type DraftSummary struct {
	Metadata  RevisionMetadata
	Title     string
	UpdatedAt time.Time
}
type DraftPage struct {
	Items      []DraftSummary
	Watermark  uint64
	NextCursor string
}
type DraftCatalogPosition struct {
	Watermark, LastOrdinal uint64
	LastPackageID          string
}
type DraftCatalogScan struct {
	Query       DraftListQuery
	Position    DraftCatalogPosition
	Initialized bool
}
type DraftCatalogScanPage struct {
	Items     []DraftSummary
	Watermark uint64
	Last      DraftCatalogPosition
	HasMore   bool
}
