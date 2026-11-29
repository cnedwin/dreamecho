package ports

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
)

// The store uses actual authenticated actor metadata. Public clients cannot
// supply a license-owner impersonation or a private sample/Memory URL.
type ProviderBuiltinVoiceRepository interface {
	BuiltinVoicePhysicalStatus(context.Context, domain.ProviderBuiltinVoiceActor, string, string) (domain.ProviderBuiltinVoicePhysicalStatus, error)
	RegisterBuiltinReviewer(context.Context, domain.ProviderBuiltinVoiceActor, domain.ProviderBuiltinVoiceReviewerRegistration, string) (domain.ProviderBuiltinVoiceReviewerReceipt, error)
	InspectBuiltinReviewer(context.Context, domain.ProviderBuiltinVoiceActor, domain.ProviderBuiltinVoiceCommandQuery) (domain.ProviderBuiltinVoiceReviewerReceipt, error)
	ListBuiltinReviewers(context.Context, domain.ProviderBuiltinVoiceActor) ([]domain.ProviderBuiltinVoiceReviewer, error)
	SubmitBuiltinVoice(context.Context, domain.ProviderBuiltinVoiceActor, domain.ProviderBuiltinVoiceSubmission, string) (domain.ProviderBuiltinVoiceCommand, error)
	ListBuiltinSubmissions(context.Context, domain.ProviderBuiltinVoiceActor, bool) ([]domain.ProviderBuiltinVoiceSubmissionSummary, error)
	ReadBuiltinReview(context.Context, domain.ProviderBuiltinVoiceActor, string, string) (domain.ProviderBuiltinVoiceReviewRecord, error)
	ListBuiltinReviewBackends(context.Context, domain.ProviderBuiltinVoiceActor) ([]domain.ProviderBuiltinVoiceReviewBackend, error)
	ReviewBuiltinVoice(context.Context, domain.ProviderBuiltinVoiceActor, domain.ProviderBuiltinVoiceReview, string) (domain.ProviderBuiltinVoiceCommand, error)
	ChangeBuiltinVoice(context.Context, domain.ProviderBuiltinVoiceActor, domain.ProviderBuiltinVoiceLifecycle, string) (domain.ProviderBuiltinVoiceCommand, error)
	InspectBuiltinVoiceCommand(context.Context, domain.ProviderBuiltinVoiceActor, domain.ProviderBuiltinVoiceCommandQuery) (domain.ProviderBuiltinVoiceCommand, error)
	ListBuiltinCatalog(context.Context, domain.ProviderBuiltinVoiceActor, domain.ProviderBuiltinVoiceCueWitness) ([]domain.ProviderBuiltinVoiceCatalogOption, error)
	BindBuiltinVoice(context.Context, domain.ProviderBuiltinVoiceActor, domain.ProviderBuiltinVoiceCueWitness, domain.ProviderBuiltinVoiceSelection, string, string) (domain.ProviderBuiltinVoiceBinding, error)
	InspectBuiltinBinding(context.Context, domain.ProviderBuiltinVoiceActor, domain.ProviderBuiltinVoiceCommandQuery) (domain.ProviderBuiltinVoiceBinding, error)
}
