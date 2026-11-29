package domain

import (
	"errors"
	"time"
)

var ErrPlaytestGrantConsumed = errors.New("private playtest grant already has an immutable world entry")

// These are detached values. Admission belongs to the caller's Content facade;
// the database independently closes every persisted origin against its grant.
type PlaytestWorldCommand struct {
	OperationID, GrantID, IdempotencyKey, RequestFingerprint   string
	InstanceID, RootBranchID, IngressSourceID                  string
	OriginJSON, ProjectionJSON, RequestJSON, CompatibilityJSON []byte
}
type EntryBinding struct {
	Kind, ContentVersion, BindingHash   string
	OriginJSON, JSON                    []byte
	IngressSourceID, IngressContentHash string
}
type PlaytestInstance struct {
	InstanceID     string    `json:"instanceId"`
	ContentVersion string    `json:"contentVersion"`
	RootBranchID   string    `json:"rootBranchId"`
	Revision       uint64    `json:"revision"`
	CreatedAt      time.Time `json:"createdAt"`
}
type PlaytestCreationReceipt struct {
	OperationID, GrantID, IdempotencyKey, RequestFingerprint string
	Instance                                                 PlaytestInstance
	EntryBindingJSON, JSON                                   []byte
	CreatedAt                                                time.Time
	Replayed                                                 bool
}
