package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type PrivatePersonaRepository interface {
	StagePrivatePersona(context.Context, domain.Scope, domain.PrivatePersonaStage) error
	CommitPrivatePersonas(context.Context, domain.Scope, domain.PrivatePersonaBinding) error
	ReadCommittedPrivatePersonas(context.Context, domain.Scope, domain.PrivatePersonaBinding) ([]domain.PrivatePersonaRecord, error)
}
