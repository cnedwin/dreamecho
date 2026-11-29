package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type PlayerMemoryControlRepository interface {
	ReadPlayerMemorySource(context.Context, domain.Scope, string, domain.PlayerMemorySourceQuery) (domain.PlayerMemorySourceResult, error)
	InspectPlayerMemoryControl(context.Context, domain.Scope, string, domain.PlayerMemoryControlOriginalQuery) (domain.PlayerMemoryControlReceipt, error)
	ApplyPlayerMemoryControl(context.Context, domain.Scope, domain.PlayerMemoryControlCommand, domain.PlayerMemoryControlRequest) (domain.PlayerMemoryControlReceipt, error)
}
