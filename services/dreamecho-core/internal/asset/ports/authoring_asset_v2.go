package ports

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
)

// Optional interface: old media imports never become an author-origin fallback.
type AuthoringRepository interface {
	InspectAuthoringUpload(context.Context, domain.Owner, string, string, string) (domain.AuthoringReceipt, error)
	RegisterAuthoringUpload(context.Context, domain.AuthoringUpload, domain.AuthoringVersion, domain.AuthoringReceipt) (domain.AuthoringReceipt, error)
	ReadAuthoringAsset(context.Context, domain.Owner, string, uint64) (domain.AuthoringVersion, error)
	ListAuthoringAssets(context.Context, domain.Owner, domain.AuthoringQuery) (domain.AuthoringPage, error)
	BindAuthoringAsset(context.Context, domain.Owner, domain.AuthoringBinding) error
	ShareAuthoringAsset(context.Context, domain.Owner, domain.AuthoringShare) error
	SubmitAuthoringReview(context.Context, domain.Owner, domain.AuthoringReviewTicket, uint64, uint64) error
	ReadAuthoringReview(context.Context, domain.Owner, string) (domain.AuthoringReviewRecord, error)
	DecideAuthoringReview(context.Context, domain.Owner, domain.AuthoringReview, uint64, uint64) error
	InspectAuthoringMutation(context.Context, domain.Owner, domain.AuthoringMutationQuery) (domain.AuthoringMutationOriginal, error)
}
