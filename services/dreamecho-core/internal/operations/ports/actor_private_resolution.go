package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type ActorPrivateResolutionStore interface {
	ReadActorPrivateResolutionOriginal(context.Context, domain.Scope, domain.Identity, string) (bool, error)
	ReadActorPrivateResolutionLookup(context.Context, domain.Scope, domain.Identity, string) (domain.ActorPrivateResolutionLookup, error)
	RecordActorPrivateResolution(context.Context, domain.Scope, domain.VerifiedActorPrivateResolution) error
}
type ActorPrivateResolutionReader interface {
	LookupActorPrivateResolution(context.Context, domain.ActorPrivateResolutionLookup) ([]byte, error)
}
