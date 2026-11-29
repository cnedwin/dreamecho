package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type ApprovedExperimentCommandLocker interface {
	LockApprovedExperimentCreation(context.Context, domain.Scope, string) error
}
