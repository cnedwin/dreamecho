package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type UnitOfWork interface {
	Within(context.Context, domain.Scope, func(context.Context) error) (domain.Knowledge, error)
}

// AuthorityVerifier is independent of the restored authority row. Missing
// verification denies writes and negative conclusions by default.
type AuthorityVerifier interface {
	Verify(context.Context, domain.Scope, domain.Authority) (domain.AuthorityEvidence, error)
}
type Store interface {
	Authority(context.Context, domain.Scope, bool) (domain.Authority, error)
	RegisterAccepted(context.Context, domain.AcceptedWork) error
	Locate(context.Context, domain.Scope, string) (domain.Location, error)
	AppendEvent(context.Context, domain.Scope, domain.Identity, domain.Event) error
	Events(context.Context, domain.Scope, domain.Identity, uint64) ([]domain.Event, error)
	RecordDecision(context.Context, domain.Scope, domain.Decision) error
	FinishJobs(context.Context, domain.Scope, domain.Identity) error
	RegisterPreparedSource(context.Context, domain.Scope, domain.PreparedSource) error
	PreparedSource(context.Context, domain.Scope, domain.Identity, string) (domain.PreparedSource, error)
	PendingWork(context.Context, domain.Scope) ([]domain.PendingWork, error)
}
