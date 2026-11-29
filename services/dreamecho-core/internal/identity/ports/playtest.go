package ports

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"time"
)

type PlaytestRepository interface {
	LockPlaytestReadBarrier(context.Context, domain.PlaytestScope) error
	LockPlaytestInitialization(context.Context, domain.PlaytestScope) (domain.PlaytestPairAssignment, time.Time, error)
	InitializePlaytestWitness(context.Context, domain.PlaytestScope, domain.Role) (domain.PlaytestParticipantWitness, time.Time, error)
	ReadPlaytestWitness(context.Context, domain.PlaytestScope) (domain.PlaytestParticipantWitness, time.Time, error)
	ReadPlaytestPair(context.Context, domain.PlaytestScope) (domain.PlaytestPairWitness, error)
}
