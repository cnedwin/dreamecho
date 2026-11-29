package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

var (
	ErrInvalid          = errors.New("invalid private draft")
	ErrUnsupportedDraft = errors.New("unsupported private draft references")
	ErrNotFound         = errors.New("private draft not found")
	ErrConflict         = errors.New("private draft original identity conflict")
	ErrSuppressed       = errors.New("private draft content was erased")
)

const MaxRequestBytes = 1048576
const MaxCanonicalDefinitionBytes = 983040
const Available = "available"
const Erased = "erased"

type ErasureScope string

const ErasureLogicalRevision ErasureScope = "logical_revision"
const ErasureOwnerBodyHash ErasureScope = "owner_body_hash"

var suffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)
var digest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var locale = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$`)
var key = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func TypedID(value, kind string) bool {
	prefix := "de_" + kind + "_"
	return len(value) == len(prefix)+26 && value[:len(prefix)] == prefix && suffix.MatchString(value[len(prefix):])
}

type Scope struct{ TenantID, PrincipalID, Region string }

func (s Scope) Validate() error {
	if !TypedID(s.TenantID, "tenant") || !TypedID(s.PrincipalID, "principal") || len(s.Region) < 1 || len(s.Region) > 64 {
		return ErrInvalid
	}
	return nil
}

type Metadata struct {
	PackageID, DraftID        string
	Revision                  uint64
	ContentHash, ETag, Locale string
}

func (m Metadata) Validate() error {
	if !TypedID(m.PackageID, "package") || !TypedID(m.DraftID, "draft") || m.Revision != 1 || !digest.MatchString(m.ContentHash) || len(m.Locale) > 35 || !locale.MatchString(m.Locale) || m.ETag != DraftETag(m) {
		return ErrInvalid
	}
	return nil
}
func DraftETag(m Metadata) string {
	// Every value is ASCII and the map's sorted JSON keys are already RFC8785.
	raw, _ := json.Marshal(map[string]any{"kind": "dreamecho.content.draft_etag.v1", "packageId": m.PackageID, "draftId": m.DraftID, "revision": m.Revision, "contentHash": m.ContentHash, "locale": m.Locale})
	sum := sha256.Sum256(raw)
	return `"de-draft-` + base64.RawURLEncoding.EncodeToString(sum[:]) + `"`
}

type DecodedCreate struct {
	DefinitionJSON                          []byte
	WorldSourceArchive                      *WorldSourceArchiveInput
	Locale, ContentHash, RequestFingerprint string
}
type CreateCommand struct {
	OperationID, PackageID, DraftID, IdempotencyKey string
	RequestJSON                                     []byte
	SessionEpoch, AuthorizationVersion              uint64
}

func (c CreateCommand) Validate() error {
	if !TypedID(c.OperationID, "operation") || !TypedID(c.PackageID, "package") || !TypedID(c.DraftID, "draft") || !ValidKey(c.IdempotencyKey) || len(c.RequestJSON) < 1 || !WithinWorldSourceRequestBudget(c.RequestJSON) || c.SessionEpoch > 9007199254740991 || c.AuthorizationVersion < 1 || c.AuthorizationVersion > 9007199254740991 {
		return ErrInvalid
	}
	return nil
}
func ValidKey(value string) bool  { return key.MatchString(value) }
func ValidHash(value string) bool { return digest.MatchString(value) }

type Snapshot struct {
	ErasureScope   ErasureScope
	Availability   string
	Metadata       Metadata
	DefinitionJSON []byte
	ErasedAt       time.Time
}
type CreationReceipt struct {
	OperationID, IdempotencyKey, RequestFingerprint string
	Metadata                                        Metadata
	CreatedAt                                       time.Time
}
type Creation struct {
	Receipt  CreationReceipt
	Snapshot Snapshot
	Replayed bool
}
type PersistCreation struct {
	Command  CreateCommand
	Decoded  DecodedCreate
	Metadata Metadata
}
type ErasureCommand struct{ PackageID, ErasureID string }
type ErasureResult struct {
	ErasureID, ContentHash string
	ErasedAt               time.Time
}
