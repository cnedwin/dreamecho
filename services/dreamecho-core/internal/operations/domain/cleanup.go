package domain

import (
	"errors"
	"time"
)

var ErrCleanupLease = errors.New("actual private playtest cleanup lease required")
var ErrCleanupNotEligible = errors.New("private playtest cleanup not yet eligible")
var ErrCleanupScopeChanged = errors.New("private playtest cleanup scope changed after lock wait")

type CleanupWork struct {
	JobID, LeaseID string
	Fence          uint64
}
type CleanupReceipt struct {
	JobID, GrantID, InstanceID, BranchID, IngressSourceID, CauseKind, CauseID, SourceIDsHash string
	Fence                                                                                    uint64
	SourceCount, BodyRowsDeleted, RecordRowsCleared, ViewRowsCleared, EvidenceRowsCleared    uint64
	CompletedAt                                                                              time.Time
}
type CleanupStatus struct {
	JobID, State, LeaseID string
	Fence                 uint64
	LeaseUntil            *time.Time
	Receipt               *CleanupReceipt
}
