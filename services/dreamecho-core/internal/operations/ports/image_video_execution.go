package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
)

type ImageVideoRegistryReader interface {
	ReadImageVideoBackend(context.Context, domain.Scope, domain.PerformanceModelV1, string) (domain.ImageVideoBackend, error)
}
type ImageVideoExecutionStore interface {
	ImageVideoRegistryReader
	StoreFrozenQuote(context.Context, domain.ImageVideoFrozenQuote) error
	ReadFrozenQuote(context.Context, domain.Scope, string) (domain.ImageVideoFrozenQuote, error)
	InspectOriginal(context.Context, domain.Scope, domain.ImageVideoOriginalQuery) (domain.ImageVideoOriginal, error)
	AppendTask(context.Context, domain.ImageVideoTask) error
	ReadTask(context.Context, domain.Scope, string) (domain.ImageVideoTask, error)
	Claim(context.Context, domain.ImageVideoClaim) (domain.ImageVideoTask, error)
	LockExecution(context.Context, domain.ImageVideoTask) (domain.CapabilityExecutionSnapshot, error)
	ConsumeExecution(context.Context, domain.CapabilityExecutionDispatch, domain.CapabilityHealthState) (bool, error)
	ObserveExecution(context.Context, domain.ImageVideoTask, domain.CapabilityExecutionObservation) error
	ResolveExecutionHealth(context.Context, domain.ImageVideoTask, string, domain.CapabilityHealthState) error
	RegisterProviderJob(context.Context, domain.ImageVideoTask, domain.CapabilityProviderJob) error
	RecordStageIntent(context.Context, domain.ImageVideoTask, domain.ImageVideoStageIntent) error
	RegisterProducedAsset(context.Context, domain.ImageVideoTask, domain.ImageVideoProducedAsset) error
	CompleteProducedAsset(context.Context, domain.ImageVideoTask, domain.ImageVideoProducedAsset, uint64) error
	ReadProducedAsset(context.Context, domain.Scope, string) (domain.ImageVideoTask, domain.ImageVideoProducedAsset, error)
	ReadProducedOperation(context.Context, domain.Scope, string) (domain.ImageVideoTask, domain.ImageVideoProducedAsset, error)
	PendingStageErasures(context.Context, domain.Scope, uint32) ([]domain.ImageVideoStageIntent, error)
	RequestStageErasure(context.Context, domain.ImageVideoTask, string) error
	RecordStageErasure(context.Context, domain.Scope, domain.ImageVideoStageIntent, json.RawMessage) error
	ExcludeBusinessResult(context.Context, domain.ImageVideoTask, string) (domain.ImageVideoResultExclusion, error)
	CompleteAborted(context.Context, domain.ImageVideoTask, string) error
	Discover(context.Context, uint32) ([]domain.ImageVideoClaim, error)
	DiscoverErasureScopes(context.Context, string, uint32) ([]domain.Scope, error)
	PendingStage(context.Context, domain.ImageVideoTask) (*domain.ImageVideoStageIntent, error)
	YieldTask(context.Context, domain.ImageVideoTask) error
	AdoptProduced(context.Context, domain.Scope, json.RawMessage, string, string, domain.ImageVideoAdoptionRequest) (domain.ImageVideoAdoptionReceipt, error)
	InspectAdoption(context.Context, domain.Scope, domain.ImageVideoOriginalQuery) (domain.ImageVideoAdoptionOriginal, error)
	ReadAdoptionHead(context.Context, domain.Scope, domain.ImageVideoAdoptionHeadQuery) (domain.ImageVideoAdoptionHead, error)
	ReadAdoptedReceipt(context.Context, domain.Scope, domain.ImageVideoAdoptionHeadQuery) (*domain.ImageVideoAdoptionReceipt, error)
	MarkReconciling(context.Context, domain.ImageVideoTask) error
}
