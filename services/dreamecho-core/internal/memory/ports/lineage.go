package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

// LineageRepository uses only the caller's existing scoped transaction.
type LineageRepository interface {
	ReserveLineage(context.Context, domain.Scope, domain.LineagePlan) (domain.LineageReservation, error)
	InspectLineage(context.Context, domain.Scope, domain.LineagePlanIdentity) (domain.LineageReservation, error)
	CloseLineage(context.Context, domain.Scope, domain.LineageCloseCommand) error
}
