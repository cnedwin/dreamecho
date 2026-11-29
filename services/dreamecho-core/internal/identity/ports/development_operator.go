package ports

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
)

type DevelopmentOperatorInitializer interface {
	InitializeDevelopmentOperatorSession(context.Context, domain.Session, string) error
}
type DevelopmentOperatorVerifier interface {
	VerifyDevelopmentOperatorSession(context.Context, domain.Session, string) error
}
