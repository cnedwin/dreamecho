package domain

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

const MaxRevision uint64 = 9007199254740991

func NextRevision(n uint64) (uint64, error) {
	if n < 1 || n > MaxRevision {
		return 0, ErrInvalid
	}
	if n == MaxRevision {
		return 0, ErrRevisionLimit
	}
	return n + 1, nil
}

var ErrPreconditionRequired = errors.New("content update precondition required")
var ErrETagConflict = errors.New("content update entity tag conflict")
var ErrRevisionLimit = errors.New("content revision exhausted")
var ErrUpdateTargetMismatch = fmt.Errorf("content update target mismatch: %w", ErrConflict)
var draftTag = regexp.MustCompile(`^"de-draft-[A-Za-z0-9_-]{43}"$`)

func ValidDraftETag(value string) bool { return draftTag.MatchString(value) }

type RevisionMetadata struct {
	PackageID, DraftID        string
	Revision                  uint64
	ContentHash, ETag, Locale string
}

func (m RevisionMetadata) Validate() error {
	if !TypedID(m.PackageID, "package") || !TypedID(m.DraftID, "draft") || m.Revision < 1 || m.Revision > MaxRevision || !ValidHash(m.ContentHash) || len(m.Locale) > 35 || !locale.MatchString(m.Locale) || m.ETag != RevisionETag(m) {
		return ErrInvalid
	}
	return nil
}
func RevisionETag(m RevisionMetadata) string {
	return DraftETag(Metadata{PackageID: m.PackageID, DraftID: m.DraftID, Revision: m.Revision, ContentHash: m.ContentHash, Locale: m.Locale})
}

type RevisionSnapshot struct {
	ErasureScope   ErasureScope
	Availability   string
	Metadata       RevisionMetadata
	DefinitionJSON []byte
	ErasedAt       time.Time
}
type DraftHead struct {
	Metadata        RevisionMetadata
	HeadOperationID string
	Snapshot        RevisionSnapshot
}
type UpdateReceipt struct {
	OperationID, IdempotencyKey, RequestFingerprint string
	PreviousMetadata                                RevisionMetadata
	Metadata                                        RevisionMetadata
	CreatedAt                                       time.Time
}
type Update struct {
	Receipt  UpdateReceipt
	Snapshot RevisionSnapshot
	Replayed bool
}
type UpdateCommand struct {
	OperationID, PackageID, IdempotencyKey, IfMatch string
	RequestJSON                                     []byte
	SessionEpoch, AuthorizationVersion              uint64
}

func (c UpdateCommand) Validate() error {
	if c.IdempotencyKey == "" || c.IfMatch == "" {
		return ErrPreconditionRequired
	}
	if !TypedID(c.OperationID, "operation") || !TypedID(c.PackageID, "package") || !ValidKey(c.IdempotencyKey) || !ValidDraftETag(c.IfMatch) || len(c.RequestJSON) < 1 || !WithinWorldSourceRequestBudget(c.RequestJSON) || c.SessionEpoch > MaxRevision || c.AuthorizationVersion < 1 || c.AuthorizationVersion > MaxRevision {
		return ErrInvalid
	}
	return nil
}

type PersistUpdate struct {
	Command UpdateCommand
	Decoded DecodedCreate
}
type RevisionErasureCommand struct {
	PackageID string
	Revision  uint64
	ErasureID string
}
