package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type ApprovedExperimentRepository interface {
	CreateApprovedExperimentIngress(context.Context, domain.Scope, domain.ApprovedExperimentIngressCommand) (domain.ApprovedExperimentIngress, error)
	ReadApprovedExperimentIngress(context.Context, domain.Scope) (domain.ApprovedExperimentIngress, error)
}
