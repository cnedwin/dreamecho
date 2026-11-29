package ports

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
)

// Every method requires the caller's actual guarded World UOW. These methods
// neither create a transaction nor authorize provider execution. Fresh calls
// follow source/S1/account -> World branch/turn -> common funding G -> retail
// quote -> complete sorted quota windows -> old wallet/accounts -> reservation.
type PlayerTurnStore interface {
	ReadPlayerTurnQuote(context.Context, domain.PlayerTurnActor, string) (domain.PersistPerformanceQuote, error)
	InspectPlayerTurnAdmission(context.Context, domain.PlayerTurnActor, domain.PlayerTurnIdentity) (domain.PlayerTurnAdmission, error)
	LockPlayerTurnFunding(context.Context, domain.PlayerTurnActor, string) (domain.PlayerTurnFundingLock, error)
	AppendPlayerTurnAdmission(context.Context, domain.PlayerTurnCommand, domain.PlayerTurnFundingLock) (domain.PlayerTurnAdmission, error)
}
