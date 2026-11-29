package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type TerminalStore interface {
	RegisterTerminal(context.Context, domain.Scope, domain.TerminalMetadata) error
	TerminalMetadata(context.Context, domain.Scope, domain.Identity) (domain.TerminalMetadata, error)
}
