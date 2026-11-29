package ports

import (
	"context"
	"time"

	"dreamecho.local/core/internal/world/domain"
)

type OwnerScope struct{ TenantID, PrincipalID, Region string }
type InstanceRecord struct {
	InstanceID, ContentVersion, RootBranchID string
	Revision                                 uint64
	CreatedAt, UpdatedAt                     time.Time
}
type CreationRecord struct {
	IdempotencyKey, RequestFingerprint, PublishedContentVersion, Locale string
	RequestJSON, CompatibilityJSON                                      []byte
	State                                                               domain.WorldState
	Rules                                                               []domain.RelationshipRule
}
type CreationReceipt struct {
	Instance          InstanceRecord
	CompatibilityJSON []byte
	Replayed          bool
}

// DiscoveryRepository owns only world metadata. Receipts are immutable original
// admission snapshots; discovery projections may advance after world commits.
// Every method shares the caller's scoped transaction, including read recovery.
type DiscoveryRepository interface {
	CreateWorld(context.Context, Scope, CreationRecord) (CreationReceipt, error)
	FindWorld(context.Context, OwnerScope, string) (InstanceRecord, error)
	LocateBranch(context.Context, OwnerScope, string) (Scope, error)
	InspectCreation(context.Context, OwnerScope, string, string) (CreationReceipt, error)
}
