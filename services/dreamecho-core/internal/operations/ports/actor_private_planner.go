package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
)

type ActorPrivateStageRecord struct {
	Scope                                                         domain.Scope
	Identity                                                      domain.Identity
	ActorCharacterID, Stage, PlanHash, DispatchID, ProviderCallID string
	ContextHash, ManifestHash, RequestHash                        string
	Fence, AuthorityGeneration                                    uint64
	State                                                         string
	OptionsHash, SelectedOptionID                                 string
}

// Store persists metadata only. Raw private model output and context remain
// governed Memory data, never unrestricted Operations logs or financial rows.
type ActorPrivatePlannerStore interface {
	ReadActorPrivateStage(context.Context, domain.Scope, string) (ActorPrivateStageRecord, error)
	PrepareActorPrivateStage(context.Context, ActorPrivateStageRecord) error
	BindActorPrivateStageRequest(context.Context, domain.Scope, string, string) error
	BindActorPrivateStageOptions(context.Context, domain.Scope, string, []domain.ActorPrivateOption) error
	RecordActorPrivateSelection(context.Context, domain.Scope, string, []byte) error
	TransitionActorPrivateStage(context.Context, domain.Scope, string, string, string) error
}

// Every implementation must use actual shared Core guarded transactions. The
// caller cannot substitute frontend/model assertions for authority evidence.
type ActorPrivateBoundary interface {
	ReadCurrentActorApproval(context.Context, domain.Scope, domain.Identity, string) (domain.ActorPrivateApproval, error)
	ReadPrivateContext(context.Context, domain.Scope, domain.Identity, domain.ActorPrivateApproval) (json.RawMessage, error)
	SealPublicCertificate(context.Context, domain.Scope, domain.Identity, domain.ActorPrivateApproval, domain.ActorPublicCertificate) error
	ReadFreshPublicContext(context.Context, domain.Scope, domain.Identity, domain.ActorPublicCertificate) (json.RawMessage, error)
}
