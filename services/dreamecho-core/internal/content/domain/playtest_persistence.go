package domain

import (
	"errors"
	"time"
)

var ErrPlaytestUnavailable = errors.New("private playtest unavailable")
var ErrPlaytestBudget = errors.New("private playtest hard budget exhausted")

type PlaytestBudgetError struct {
	Limit string
	Max   uint64
}

func (e PlaytestBudgetError) Error() string {
	return "private playtest hard budget exhausted: " + e.Limit
}
func (e PlaytestBudgetError) Unwrap() error { return ErrPlaytestBudget }

// The binding is supplied only by Operations after real Identity/authority
// verification. Storage independently compares it with the actual witness rows.
type PlaytestGrantCreateCommand struct {
	OperationID, GrantID, WorldVersionID, PackageID, IdempotencyKey string
	RequestJSON                                                     []byte
	Binding                                                         PlaytestViewerBinding
}
type PlaytestGrantRevokeCommand struct {
	OperationID, GrantID, IdempotencyKey, IfMatch string
	RequestJSON                                   []byte
}
type PlaytestGrantReceipt struct {
	OperationID, OperationType, TargetID, IdempotencyKey, RequestFingerprint, IfMatch string
	Metadata                                                                          PlaytestGrantMetadata
	GrantRevision                                                                     uint64
	ETag                                                                              string
	CreatedAt                                                                         time.Time
}
type PlaytestGrantWrite struct {
	Receipt  PlaytestGrantReceipt
	Replayed bool
}
type PlaytestGrantView struct {
	Metadata      PlaytestGrantMetadata
	GrantRevision uint64
	ETag          string
}
type PlaytestCharacterAncestor struct {
	CharacterAssetID string
	Revision         uint64
	ContentHash      string
}

// Projection is the only body exported to the launch orchestrator. Ancestors
// retain exact immutable 0025 identities, including detached references.
type PlaytestAdmittedProjection struct {
	Grant      PlaytestGrantView
	Owner      PlaytestContentOwner
	Binding    PlaytestViewerBinding
	Projection PlaytestProjection
	Ancestors  []PlaytestCharacterAncestor
}
type PersistPlaytestGrant struct {
	Command    PlaytestGrantCreateCommand
	Decoded    DecodedPlaytestGrant
	Metadata   PlaytestGrantMetadata
	ETag       string
	Projection PlaytestProjection
}
type PersistPlaytestRevoke struct {
	Command PlaytestGrantRevokeCommand
	Decoded DecodedPlaytestGrant
}
