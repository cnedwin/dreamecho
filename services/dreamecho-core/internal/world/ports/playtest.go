package ports

import (
	"context"
	"dreamecho.local/core/internal/world/domain"
)

type PlaytestRepository interface {
	CreatePlaytestWorld(context.Context, Scope, domain.PlaytestWorldCommand) (domain.PlaytestCreationReceipt, error)
	InspectPlaytestCreation(context.Context, OwnerScope, string, string, string) (domain.PlaytestCreationReceipt, error)
	ReadEntryBinding(context.Context, Scope) (domain.EntryBinding, error)
}
