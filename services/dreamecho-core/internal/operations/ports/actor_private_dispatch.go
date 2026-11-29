package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"time"
)

type ActorPrivateDispatchStore interface {
	ActorPrivatePlannerStore
	ActorPrivateCastBudgetStore
	ReadActorPrivateRuntimeRoute(context.Context, domain.Scope, string, string) (domain.ActorPrivateRuntimeRoute, error)
	ReadActorPrivateQuoteRuntimeRoute(context.Context, domain.Scope, string, string) (domain.ActorPrivateRuntimeRoute, error)
	ReadActorPrivateStageOptions(context.Context, domain.Scope, string) ([]domain.ActorPrivateOption, error)
	ReadActorPrivatePolicyBinding(context.Context, domain.Scope, string, string) (domain.ActorPrivatePolicyBinding, error)
	ConsumeActorPrivateDispatch(context.Context, domain.ActorPrivateDispatchConsumption) (time.Time, error)
	RecordActorPrivateDispatchOutcome(context.Context, domain.ActorPrivateOutcomeRecord) error
}
