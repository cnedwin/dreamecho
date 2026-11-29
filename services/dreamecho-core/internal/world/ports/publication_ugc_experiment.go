package ports

import (
	"context"
	"dreamecho.local/core/internal/world/domain"
)

type ApprovedExperimentRepository interface {
	CreateApprovedExperimentWorld(context.Context, Scope, domain.ApprovedExperimentWorldCommand) (domain.ApprovedExperimentWorldReceipt, error)
	InspectApprovedExperimentWorld(context.Context, OwnerScope, string, string) (domain.ApprovedExperimentWorldReceipt, error)
	ReadApprovedExperimentEntry(context.Context, Scope) (domain.EntryBinding, error)
}
