package ports

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"time"
)

type DevelopmentAccountVerifier interface {
	VerifyDevelopmentSession(context.Context, domain.AcceptedJobAuthorization, string, time.Time) error
}
