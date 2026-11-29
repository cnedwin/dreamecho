package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type ActorPrivateCastAdmission struct {
	Scope             domain.Scope
	Identity          domain.Identity
	QuoteID, PlanHash string
}
type ActorPrivateCastBudgetStore interface {
	ReadActorPrivateCastQuote(context.Context, domain.Scope, string) (domain.ActorPrivateCastPlan, string, error)
	FreezeActorPrivateCastQuote(context.Context, domain.Scope, domain.ActorPrivateCastPlan) (string, error)
	BindActorPrivateCastAdmission(context.Context, ActorPrivateCastAdmission) error
	ReadActorPrivateAcceptedCast(context.Context, domain.Scope, domain.Identity) (domain.ActorPrivateCastPlan, string, error)
}
