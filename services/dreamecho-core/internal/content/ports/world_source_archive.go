package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

// Exact current AUTHOR world-source export purpose only; no Runtime/AI read.
type WorldSourceArchiveStore interface {
	ReadWorldSourceArchive(context.Context, domain.Scope, domain.WorldSourceArchiveQuery) (domain.WorldSourceArchiveSnapshot, error)
	EraseWorldSourceArchive(context.Context, domain.Scope, domain.WorldSourceArchiveErasureCommand) (domain.WorldSourceArchiveErasure, error)
}
type WorldSourceArchiveValidator interface{ Validate(string, []byte) error }
