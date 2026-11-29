package domain

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type AuthoringRights struct {
	Basis      string    `json:"basis"`
	Issuer     string    `json:"issuer"`
	Evidence   string    `json:"evidence"`
	ValidUntil time.Time `json:"validUntil"`
}
type AuthoringMetadata struct {
	Title                string          `json:"title"`
	Tags                 []string        `json:"tags"`
	SourceDeclarationURL string          `json:"sourceDeclarationUrl,omitempty"`
	Rights               AuthoringRights `json:"rights"`
}
type AuthoringUpload struct {
	OriginalJSON    json.RawMessage   `json:"-"`
	SchemaVersion   string            `json:"schemaVersion"`
	CommandID       string            `json:"commandId"`
	IdempotencyKey  string            `json:"-"`
	AssetID         string            `json:"assetId"`
	ExpectedVersion uint64            `json:"expectedVersion"`
	ContentType     string            `json:"contentType"`
	ContentHash     string            `json:"contentHash"`
	TotalBytes      int64             `json:"totalBytes"`
	Metadata        AuthoringMetadata `json:"metadata"`
}
type AuthoringVersion struct {
	Owner                                                                   Owner
	AssetID                                                                 string
	Version                                                                 uint64
	OriginID, OriginHash, LicenseID, LicenseVersion, ContentType, MediaType string
	Object                                                                  StoredObject
	MetadataJSON                                                            json.RawMessage
	CreatedAt, ValidUntil                                                   time.Time
	Lifecycle                                                               string
	Epoch                                                                   uint64
	ReviewState                                                             string
}
type AuthoringAsset struct {
	SchemaVersion  string            `json:"schemaVersion"`
	Kind           string            `json:"kind"`
	AssetID        string            `json:"assetId"`
	AssetVersion   uint64            `json:"assetVersion"`
	OriginID       string            `json:"originId"`
	OriginHash     string            `json:"originHash"`
	ContentHash    string            `json:"contentHash"`
	ContentType    string            `json:"contentType"`
	TotalBytes     int64             `json:"totalBytes"`
	LicenseVersion string            `json:"licenseVersion"`
	ReviewState    string            `json:"reviewState"`
	Metadata       AuthoringMetadata `json:"metadata"`
	CreatedAt      time.Time         `json:"createdAt"`
}
type AuthoringReceipt struct {
	SchemaVersion  string         `json:"schemaVersion"`
	CommandID      string         `json:"commandId"`
	IdempotencyKey string         `json:"idempotencyKey"`
	Fingerprint    string         `json:"requestFingerprint"`
	Asset          AuthoringAsset `json:"asset"`
	CreatedAt      time.Time      `json:"createdAt"`
}
type AuthoringQuery struct {
	Search       string `json:"search"`
	Limit        uint64 `json:"limit"`
	AfterAssetID string `json:"afterAssetId,omitempty"`
}
type AuthoringPage struct {
	SchemaVersion string           `json:"schemaVersion"`
	Items         []AuthoringAsset `json:"items"`
	NextAssetID   string           `json:"nextAssetId,omitempty"`
}
type AuthoringTarget struct {
	Kind        string `json:"kind"`
	ID          string `json:"id"`
	Revision    uint64 `json:"revision"`
	ContentHash string `json:"contentHash"`
	SceneID     string `json:"sceneId,omitempty"`
}
type AuthoringBinding struct {
	OriginalJSON  json.RawMessage `json:"-"`
	SchemaVersion string          `json:"schemaVersion"`
	BindingID     string          `json:"bindingId"`
	AssetID       string          `json:"assetId"`
	AssetVersion  uint64          `json:"assetVersion"`
	OriginHash    string          `json:"originHash"`
	Target        AuthoringTarget `json:"target"`
	Slot          string          `json:"slot"`
	Cue           *CueBinding     `json:"cue,omitempty"`
}
type AuthoringShare struct {
	OriginalJSON json.RawMessage `json:"-"`
	BindingID    string          `json:"bindingId"`
	GrantID      string          `json:"grantId"`
	ExpiresAt    time.Time       `json:"expiresAt"`
}
type AuthoringReviewTicket struct {
	OriginalJSON        json.RawMessage `json:"-"`
	SchemaVersion       string          `json:"schemaVersion"`
	TicketID            string          `json:"ticketId"`
	AssetID             string          `json:"assetId"`
	AssetVersion        uint64          `json:"assetVersion"`
	OriginHash          string          `json:"originHash"`
	LicenseVersion      string          `json:"licenseVersion"`
	ReviewerPrincipalID string          `json:"reviewerPrincipalId"`
	Consent             bool            `json:"consent"`
}
type AuthoringReview struct {
	OriginalJSON           json.RawMessage `json:"-"`
	SchemaVersion          string          `json:"schemaVersion"`
	TicketID               string          `json:"ticketId"`
	TargetOwnerPrincipalID string          `json:"targetOwnerPrincipalId"`
	Decision               string          `json:"decision"`
	EvidenceHash           string          `json:"evidenceHash"`
	ValidUntil             time.Time       `json:"validUntil"`
}
type AuthoringMetadataLease struct {
	IssuedAt  time.Time `json:"issuedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	MaxAgeMs  int64     `json:"maxAgeMs"`
}
type AuthoringMutationQuery struct {
	MutationKind string `json:"mutationKind"`
	OriginalKey  string `json:"originalKey"`
	Fingerprint  string `json:"requestFingerprint"`
}
type AuthoringMutationOriginal struct {
	Located                                bool
	MutationKind, OriginalKey, Fingerprint string
	CreatedAt                              time.Time
}
type AuthoringReviewRecord struct {
	Ticket           AuthoringReviewTicket  `json:"ticket"`
	OwnerPrincipalID string                 `json:"ownerPrincipalId"`
	ContentHash      string                 `json:"contentHash"`
	Rights           AuthoringRights        `json:"rights"`
	State            string                 `json:"state"`
	Lease            AuthoringMetadataLease `json:"lease"`
}
type AuthoringPreview struct {
	SchemaVersion string    `json:"schemaVersion"`
	Kind          string    `json:"kind"`
	AssetID       string    `json:"assetId"`
	AssetVersion  uint64    `json:"assetVersion"`
	ContentHash   string    `json:"contentHash"`
	ContentType   string    `json:"contentType"`
	TotalBytes    int64     `json:"totalBytes"`
	Lease         string    `json:"lease"`
	ExpiresAt     time.Time `json:"expiresAt"`
	MaxAgeMs      int64     `json:"maxAgeMs"`
	MaxRangeBytes int64     `json:"maxRangeBytes"`
}
type AuthoringPreviewBinding struct {
	Version              int       `json:"v"`
	Kind                 string    `json:"kind"`
	OwnerHash            string    `json:"ownerHash"`
	AssetID              string    `json:"assetId"`
	AssetVersion         uint64    `json:"assetVersion"`
	OriginHash           string    `json:"originHash"`
	Epoch                uint64    `json:"epoch"`
	SessionEpoch         uint64    `json:"sessionEpoch"`
	AuthorizationVersion uint64    `json:"authorizationVersion"`
	IssuedAt             time.Time `json:"issuedAt"`
	ExpiresAt            time.Time `json:"expiresAt"`
}

var authoringSuffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)

func AuthoringTyped(v, k string) bool {
	p := "de_" + k + "_"
	return strings.HasPrefix(v, p) && len(v) == len(p)+26 && authoringSuffix.MatchString(v[len(p):])
}
func authoringHash(v string) bool { return regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(v) }
func ValidateAuthoringUpload(c AuthoringUpload, now time.Time, validateURL func(string) bool) error {
	if validateURL == nil {
		return ErrInvalid
	}
	if c.SchemaVersion != "2" || !AuthoringTyped(c.CommandID, "operation") || !AuthoringTyped(c.AssetID, "asset") || !regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`).MatchString(c.IdempotencyKey) || c.ExpectedVersion > 9007199254740990 || !authoringHash(c.ContentHash) || c.TotalBytes < 1 || c.TotalBytes > MaxAssetBytes || !utf8.ValidString(c.Metadata.Title) || len(strings.TrimSpace(c.Metadata.Title)) < 1 || len(c.Metadata.Title) > 256 || len(c.Metadata.Tags) > 16 {
		return ErrInvalid
	}
	switch c.ContentType {
	case "image/png", "image/jpeg", "audio/mpeg", "audio/wav", "audio/ogg", "audio/flac", "audio/mp4", "video/mp4", "video/webm", "video/ogg":
	default:
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, tag := range c.Metadata.Tags {
		if len(strings.TrimSpace(tag)) < 1 || len(tag) > 64 || !utf8.ValidString(tag) || seen[tag] {
			return ErrInvalid
		}
		seen[tag] = true
	}
	rights := c.Metadata.Rights
	if (rights.Basis != "original_work" && rights.Basis != "licensed") || len(strings.TrimSpace(rights.Issuer)) < 1 || len(rights.Issuer) > 256 || len(strings.TrimSpace(rights.Evidence)) < 1 || len(rights.Evidence) > 32768 || !utf8.ValidString(rights.Evidence) || !rights.ValidUntil.After(now) {
		return ErrInvalid
	}
	if c.Metadata.SourceDeclarationURL != "" {
		if !validateURL(c.Metadata.SourceDeclarationURL) {
			return ErrInvalid
		}
	}
	return nil
}
func ValidateAuthoringTarget(t AuthoringTarget) error {
	if t.Revision < 1 || t.Revision > 9007199254740991 || !authoringHash(t.ContentHash) {
		return ErrInvalid
	}
	if t.Kind == "character" && AuthoringTyped(t.ID, "characterasset") && t.SceneID == "" {
		return nil
	}
	if t.Kind == "world" && AuthoringTyped(t.ID, "package") && AuthoringTyped(t.SceneID, "scene") {
		return nil
	}
	return ErrInvalid
}
