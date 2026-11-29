package ports

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
)

type AcceptedJobMembershipReader interface {
	AuthorizeAcceptedJob(context.Context, domain.AcceptedJobAuthorization) error
}
