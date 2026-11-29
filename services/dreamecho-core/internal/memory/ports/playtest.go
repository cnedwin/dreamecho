package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type PlaytestRepository interface {
	CreatePlaytestIngress(context.Context, domain.Scope, domain.PlaytestIngressCommand) (domain.PlaytestIngress, error)
	ReadPlaytestIngress(context.Context, domain.Scope) (domain.PlaytestIngress, error)
}
