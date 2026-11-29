package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

type Decoder interface {
	DecodeCreate([]byte) (domain.DecodedCreate, error)
}
type Store interface {
	LockCreationKey(context.Context, domain.Scope, string) error
	InspectCreation(context.Context, domain.Scope, string, string) (domain.Creation, error)
	CreateSnapshot(context.Context, domain.Scope, domain.PersistCreation) (domain.Creation, error)
	GetSnapshot(context.Context, domain.Scope, string) (domain.Snapshot, error)
	EraseSnapshot(context.Context, domain.Scope, domain.ErasureCommand) (domain.ErasureResult, error)
}
