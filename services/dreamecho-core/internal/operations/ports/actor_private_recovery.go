package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type ActorPrivateOriginalRecoveryStatus struct{ HasAcceptedCast, HasConsumedCalls, HasUnresolvedCalls bool }
type ActorPrivateOriginalRecoveryStore interface {
	ReadActorPrivateOriginalRecovery(context.Context, domain.Scope, domain.Identity) (ActorPrivateOriginalRecoveryStatus, error)
}
