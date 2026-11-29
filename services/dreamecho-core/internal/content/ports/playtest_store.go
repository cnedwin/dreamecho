package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"time"
)

type PlaytestStore interface {
	PlaytestTransactionIdentity(context.Context) (any, error)
	LockPlaytestGrantKey(context.Context, domain.Scope, string) error
	InspectPlaytestGrantOperation(context.Context, domain.Scope, string, string, string, string) (domain.PlaytestGrantReceipt, error)
	CreatePlaytestGrant(context.Context, domain.Scope, domain.PersistPlaytestGrant) (domain.PlaytestGrantWrite, error)
	RevokePlaytestGrant(context.Context, domain.Scope, domain.PersistPlaytestRevoke, PlaytestGrantHasher) (domain.PlaytestGrantWrite, error)
	ReadPrivatePlaytestMetadata(context.Context, domain.Scope, string, domain.PlaytestViewerBinding) (domain.PlaytestGrantView, error)
	ReadPrivatePlaytestProjection(context.Context, domain.Scope, string, domain.PlaytestViewerBinding) (domain.PlaytestAdmittedProjection, error)
	PlaytestDatabaseNow(context.Context) (time.Time, error)
}
