package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// All methods use the caller's actual guarded World UOW. No hidden transaction,
// AUTHOR operation, new wallet or provider permission is manufactured here.
type PlayerTextExecutionStore interface {
	ReadPlayerTextAuthorization(context.Context, domain.Scope, string) (domain.PlayerTextRuntimeAuthorization, error)
	BindPlayerTextDispatch(context.Context, domain.Scope, domain.PlayerTextDispatchRecord) error
	AppendPlayerTextObservation(context.Context, domain.Scope, domain.PlayerTextObservationRecord) error
}
