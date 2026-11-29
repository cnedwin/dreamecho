package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// DispatchStore is optional on Store. Its adapter owns only operations tables.
type DispatchStore interface {
	DispatchBudget(context.Context, domain.Scope, domain.Identity) (domain.DispatchBudget, error)
	ConsumeDispatch(context.Context, domain.Scope, domain.DispatchSpec) (domain.DispatchConsumption, error)
	FinalizeDispatch(context.Context, domain.Scope, domain.DispatchOutcome) error
}
