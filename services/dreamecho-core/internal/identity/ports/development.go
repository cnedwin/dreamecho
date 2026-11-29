package ports

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
)

type DevelopmentInitializer interface {
	InitializeDevelopmentSession(context.Context, domain.Session, string) error
}
