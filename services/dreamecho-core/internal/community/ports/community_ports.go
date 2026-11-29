package ports

import (
	"context"
	"dreamecho.local/core/internal/community/domain"
)

type Knowledge string

const (
	Committed    Knowledge = "COMMITTED"
	NotCommitted Knowledge = "KNOWN_NOT_COMMITTED"
	Reconciling  Knowledge = "RECONCILING"
)

type UnitOfWork interface {
	WithinCommunity(context.Context, domain.Actor, func(context.Context) error) (Knowledge, error)
}
type Store interface {
	Execute(context.Context, domain.Actor, string, string, string, domain.Command) (domain.Result, error)
	Read(context.Context, domain.Actor, domain.Query, *domain.Position) (domain.ReadPage, error)
	Original(context.Context, domain.Actor, string) (domain.Result, error)
}
type CursorCodec interface {
	Encode(domain.Actor, domain.Query, domain.Position) (string, error)
	Decode(domain.Actor, domain.Query, string) (domain.Position, error)
}
