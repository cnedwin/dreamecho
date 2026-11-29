package ports

import (
	"context"
	"errors"
	"time"
)

var ErrForkSnapshotUnavailable = errors.New("exact historical branch snapshot is unavailable")

// ForkRepository never opens a transaction. Snapshot identity is World-owned;
// the caller must coordinate Memory inheritance in this same Core unit of work.
type ForkRepository interface {
	InspectBranchFork(context.Context, OwnerScope, string, string) (BranchForkReceipt, error)
	PrepareBranchFork(context.Context, Scope, uint64, uint64) (BranchForkBasis, error)
	CreateBranchFork(context.Context, Scope, BranchForkCommand) (BranchForkReceipt, error)
	ReadBranchForkOrigin(context.Context, Scope) (BranchForkOrigin, error)
}

// ForkValidationRepository stages only the final constraint-validation scope.
// It is neither an authorization receipt nor a separate business commit.
type ForkValidationRepository interface {
	StageBranchForkValidation(context.Context, Scope, BranchForkReceipt) error
}

type BranchForkBasis struct {
	Sequence     uint64
	SnapshotHash string
	CapturedAt   time.Time
}
type BranchForkCommand struct {
	BranchID, IdempotencyKey, RequestFingerprint string
	ExpectedRevision                             uint64
	Basis                                        BranchForkBasis
}
type BranchForkReceipt struct {
	InstanceID, BranchID, ParentBranchID, IdempotencyKey, RequestFingerprint string
	ForkEventSequence, WorldRevision                                         uint64
	CreatedAt                                                                time.Time
	Replayed                                                                 bool
}
type BranchForkOrigin struct {
	FromBranchID   string
	CutoffSequence uint64
	SnapshotHash   string
	CapturedAt     time.Time
}
