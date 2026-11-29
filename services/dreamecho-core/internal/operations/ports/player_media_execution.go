package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"time"
)

// Metadata only, in the actual caller's Core UoW. A consumed original never
// returns a new send permit; unknown consumption retains physical occupancy.
type PlayerMediaExecutionStore interface {
	ReadClock(context.Context) (time.Time, error)
	ReadVoice(context.Context, domain.Scope, string, string) (domain.PlayerMediaVoice, error)
	ListVoices(context.Context, domain.Scope, string) ([]domain.PlayerMediaVoiceOption, error)
	RegisterVoice(context.Context, domain.PlayerMediaVoiceReviewer, domain.PlayerMediaVoiceReview) error
	ReadSidecarAsset(context.Context, domain.Scope, string, string, string, uint64) (domain.PlayerMediaSidecar, error)
	ReadRegistry(context.Context, domain.Scope, string) (domain.PlayerMediaRegistry, error)
	InspectOriginal(context.Context, domain.Scope, domain.PlayerMediaOriginalQuery) (domain.PlayerMediaOriginal, error)
	InspectSourceOriginal(context.Context, domain.Scope, domain.PlayerMediaSelector) (domain.PlayerMediaOriginal, error)
	AppendTask(context.Context, domain.PlayerMediaTask) (domain.PlayerMediaTask, error)
	ReadTask(context.Context, domain.Scope, string) (domain.PlayerMediaTask, error)
	Claim(context.Context, domain.PlayerMediaClaim) (domain.PlayerMediaTask, error)
	Consume(context.Context, domain.PlayerMediaConsumption) (bool, error)
	Observe(context.Context, domain.PlayerMediaTask, domain.PlayerMediaObservation) error
	MarkReconciling(context.Context, domain.PlayerMediaTask) error
	Publish(context.Context, domain.PlayerMediaTask, domain.PlayerMediaSidecar) error
	FinishAborted(context.Context, domain.PlayerMediaTask, string) error
	Discover(context.Context, uint32) ([]domain.PlayerMediaClaim, error)
	ExcludeUnconsumed(context.Context, domain.PlayerMediaTask, string) (domain.PlayerMediaExclusion, error)
	RecordStage(context.Context, domain.PlayerMediaTask, domain.PlayerMediaStageRecord) error
	PendingStageErasures(context.Context, uint32) ([]domain.PlayerMediaStageErasure, error)
	AcknowledgeStageErasure(context.Context, domain.PlayerMediaTask, domain.PlayerMediaStageRecord) error
}
