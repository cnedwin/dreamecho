package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"time"
)

type BranchForkRepository interface {
	ExportBranchFork(context.Context, domain.Scope, uint64, time.Time) ([]byte, error)
	MountBranchFork(context.Context, domain.Scope, string, uint64, time.Time, []byte) error
}

// BranchForkSnapshotMounter computes and verifies the authoritative snapshot
// inside the same transaction, without accepting application-provided bytes.
type BranchForkSnapshotMounter interface {
	MountBranchForkSnapshot(context.Context, domain.Scope, string, uint64, time.Time) error
}
