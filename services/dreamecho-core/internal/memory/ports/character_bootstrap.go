package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

// Implementations consume actual immutable saved Content and the captured
// entry admission. They must not reacquire grant locks after World/Memory locks.
type CharacterBootstrapAuthority interface {
	ReadCharacterBootstrapConfiguration(context.Context, domain.Scope, string) (domain.ApprovedCharacterBootstrap, error)
}

type CharacterBootstrapRepository interface {
	InstallCharacterBootstrap(context.Context, domain.Scope, domain.ApprovedCharacterBootstrap) (domain.CharacterBootstrapProjection, error)
	ReadCharacterBootstrap(context.Context, domain.Scope, string) (domain.CharacterBootstrapProjection, error)
}
