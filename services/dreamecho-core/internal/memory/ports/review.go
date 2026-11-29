package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type ReviewRepository interface {
	ListRecords(context.Context, domain.Scope, domain.RecordPageQuery) (domain.RecordPage, error)
}
