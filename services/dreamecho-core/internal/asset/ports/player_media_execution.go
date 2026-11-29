package ports

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
)

// An object adapter must durably seal metadata after verified byte persistence.
// Recover never sends another provider call. An incomplete stage stays unknown.
type GeneratedObjectStore interface {
	StageGenerated(context.Context, domain.GeneratedStage, []byte, []byte) (domain.GeneratedStage, error)
	RecoverGenerated(context.Context, domain.GeneratedStage, []byte) (domain.GeneratedStage, error)
	ReleaseGenerated(context.Context, domain.GeneratedStage) error
	AcknowledgeGenerated(context.Context, domain.GeneratedStage) error
}
type GeneratedRepository interface {
	CommitGenerated(context.Context, domain.GeneratedCommit) (domain.ImportReceipt, string, error)
}
