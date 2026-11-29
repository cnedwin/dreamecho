package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

const CharacterActive = "active"
const CharacterArchived = "archived"
const CharacterCreate = "character.create"
const CharacterUpdate = "character.update"
const CharacterArchive = "character.archive"
const MaxCharacterRequestBytes = 131072
const MaxCharacterDefinitionBytes = 122880

type CharacterMetadata struct {
	CharacterAssetID          string
	Revision                  uint64
	ContentHash, ETag, Status string
	CreatedAt                 time.Time
}
type CharacterSnapshot struct {
	Availability   string
	ErasureScope   string
	Metadata       CharacterMetadata
	DefinitionJSON []byte
	ErasedAt       time.Time
}
type CharacterHead struct {
	Metadata             CharacterMetadata
	HeadOperationID      string
	Snapshot             CharacterSnapshot
	CreatedAt, UpdatedAt time.Time
}
type CharacterReceipt struct {
	OperationID, OperationType, TargetID, IdempotencyKey, RequestFingerprint string
	PreviousMetadata                                                         *CharacterMetadata
	Metadata                                                                 CharacterMetadata
	CreatedAt                                                                time.Time
}
type CharacterWrite struct {
	Receipt  CharacterReceipt
	Snapshot CharacterSnapshot
	Replayed bool
}
type CharacterCommand struct {
	OperationID, CharacterAssetID, IdempotencyKey, IfMatch string
	RequestJSON                                            []byte
	SessionEpoch, AuthorizationVersion                     uint64
}
type CharacterCreateCommand = CharacterCommand
type CharacterUpdateCommand = CharacterCommand
type CharacterArchiveCommand = CharacterCommand
type DecodedCharacter struct {
	DefinitionJSON                  []byte
	ContentHash, RequestFingerprint string
}
type CharacterOriginalQuery struct{ OperationType, TargetID, IdempotencyKey, RequestFingerprint string }
type CharacterListQuery struct {
	Search string
	Tags   []string
	Status string
	Limit  uint64
	Cursor string
}
type CharacterSummary struct {
	Metadata                       CharacterMetadata
	DisplayName, PublicDescription string
	Tags                           []string
}
type CharacterPage struct {
	Items      []CharacterSummary
	Watermark  uint64
	NextCursor string
}
type CharacterPosition struct {
	Watermark     uint64
	LastCreatedAt time.Time
	LastAssetID   string
}
type CharacterScan struct {
	Query       CharacterListQuery
	Position    CharacterPosition
	Initialized bool
}
type CharacterScanPage struct {
	Items     []CharacterSummary
	Watermark uint64
	Last      CharacterPosition
	HasMore   bool
}
type PersistCharacter struct {
	Kind    string
	Command CharacterCommand
	Decoded DecodedCharacter
}
type CharacterErasureCommand struct {
	CharacterAssetID, ErasureID string
	Revision                    uint64
}

var ErrCharacterArchived = errors.New("character asset archived")
var ErrCharacterCursor = errors.New("invalid character asset cursor")
var ErrCharacterTargetMismatch = fmt.Errorf("character original target does not match: %w", ErrConflict)
var ErrCharacterUnavailable = errors.New("character service is not configured")
var ErrCharacterCatalogLimit = errors.New("character catalog sequence exhausted")

func CharacterETag(m CharacterMetadata) string {
	raw, _ := json.Marshal(map[string]any{"kind": "dreamecho.content.character_asset_etag.v1", "characterAssetId": m.CharacterAssetID, "revision": m.Revision, "contentHash": m.ContentHash, "status": m.Status})
	hash := sha256.Sum256(raw)
	return `"de-character-` + base64.RawURLEncoding.EncodeToString(hash[:]) + `"`
}
func (m CharacterMetadata) Validate() error {
	if !TypedID(m.CharacterAssetID, "characterasset") || m.Revision < 1 || m.Revision > MaxRevision || !ValidHash(m.ContentHash) || (m.Status != CharacterActive && m.Status != CharacterArchived) || m.CreatedAt.IsZero() || m.ETag != CharacterETag(m) {
		return ErrInvalid
	}
	return nil
}
func NextCharacterRevision(n uint64) (uint64, error) {
	if n < 1 || n > MaxRevision {
		return 0, ErrInvalid
	}
	if n == MaxRevision {
		return 0, ErrRevisionLimit
	}
	return n + 1, nil
}
func ValidateCharacterCommand(c CharacterCommand, kind string) error {
	if kind != CharacterCreate && kind != CharacterUpdate && kind != CharacterArchive {
		return ErrInvalid
	}
	if c.IdempotencyKey == "" || (kind != CharacterCreate && c.IfMatch == "") {
		return ErrPreconditionRequired
	}
	if !TypedID(c.OperationID, "operation") || !TypedID(c.CharacterAssetID, "characterasset") || !ValidKey(c.IdempotencyKey) || len(c.RequestJSON) < 1 || len(c.RequestJSON) > MaxCharacterRequestBytes || c.SessionEpoch > MaxRevision || c.AuthorizationVersion < 1 || c.AuthorizationVersion > MaxRevision {
		return ErrInvalid
	}
	if kind != CharacterCreate && !ValidCharacterETag(c.IfMatch) {
		return ErrInvalid
	}
	return nil
}
func ValidCharacterETag(tag string) bool {
	if len(tag) != 58 || tag[:14] != `"de-character-` || tag[len(tag)-1:] != `"` {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(tag[14 : len(tag)-1])
	return err == nil && len(b) == 32
}
func ValidateCharacterList(q CharacterListQuery) error {
	if q.Limit < 1 || q.Limit > 32 || (q.Status != "active" && q.Status != "archived" && q.Status != "all") || !characterText(q.Search, 0, 128, false) || len(q.Tags) > 16 || len(q.Cursor) > 4096 {
		return ErrInvalid
	}
	seen := make(map[string]bool)
	for _, tag := range q.Tags {
		if !characterText(tag, 1, 40, true) || seen[tag] {
			return ErrInvalid
		}
		seen[tag] = true
	}
	return nil
}
func characterText(text string, min, max int, nonblank bool) bool {
	if !utf8.ValidString(text) {
		return false
	}
	n := utf8.RuneCountInString(text)
	if n < min || n > max {
		return false
	}
	blank := true
	for _, r := range text {
		if r < 0x20 || r == 0x7f {
			return false
		}
		ws := r == 0x20 || r == 0x85 || r == 0xa0 || r == 0x1680 || (r >= 0x2000 && r <= 0x200a) || r == 0x2028 || r == 0x2029 || r == 0x202f || r == 0x205f || r == 0x3000
		if !ws {
			blank = false
		}
	}
	return !nonblank || !blank
}
