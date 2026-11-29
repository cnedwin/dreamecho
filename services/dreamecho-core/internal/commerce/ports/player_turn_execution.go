package ports

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
)

// This owner-scoped original reader returns immutable funding metadata only.
// It does not re-price, re-buy or authorize a worker, source or physical send.
// It deliberately accepts no fresh browser subject, preference or quote expiry.
type PlayerTurnExecutionStore interface {
	ReadPlayerTurnExecutionSnapshot(context.Context, domain.PlayerTurnScope, domain.PlayerTurnIdentity) (domain.PlayerTurnAdmission, error)
}
