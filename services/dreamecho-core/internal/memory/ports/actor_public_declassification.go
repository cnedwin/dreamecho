package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type ActorPrivatePlanningRepository interface {
	LockActorPrivatePlanningGovernance(context.Context, domain.Scope, string, string) (domain.Governance, error)
	CompileActorPrivatePlanning(context.Context, domain.Scope, domain.ActorPrivateContextCommand) (domain.CompiledContext, error)
	SealActorPublicDeclassification(context.Context, domain.Scope, domain.ActorPublicDeclassification) (domain.SourceRef, error)
	ReadActorPublicDeclassification(context.Context, domain.Scope, string) (domain.SourceContent, error)
}
