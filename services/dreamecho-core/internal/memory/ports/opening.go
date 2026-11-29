package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type InitialOpeningRepository interface {
	ReadInitialOpeningEvidence(context.Context, domain.Scope) (domain.InitialOpeningEvidence, error)
}
