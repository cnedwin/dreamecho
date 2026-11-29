package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type AuthorRuntimeStore interface {
	ReadAuthorRuntimeDeployment(context.Context, domain.RoutingDeploymentLookup) (domain.AuthorRuntimeDeployment, error)
	ConsumeAuthorRuntime(context.Context, domain.AuthorRuntimeConsumption) (bool, error)
	RecordAuthorRuntimeObservation(context.Context, domain.AuthorRuntimeObservationCommand) error
}
