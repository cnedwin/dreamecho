package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type DirectorPublicSourceReader interface {
	ReadDirectorPublicSource(context.Context, domain.Scope, domain.DirectorSourceCommand) (domain.DirectorPublicSource, error)
}
