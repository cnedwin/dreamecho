package ports

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
)

type DevelopmentAuthorInitializer interface {
	InitializeDevelopmentAuthorSession(context.Context, domain.Session, string) error
}
type DevelopmentAuthorVerifier interface {
	VerifyDevelopmentAuthorSession(context.Context, domain.Session, string) error
}
