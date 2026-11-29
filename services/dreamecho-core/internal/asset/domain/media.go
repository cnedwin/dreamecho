package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"
)

// MatchesMediaType is a pure, finite byte-magic allowlist. It deliberately
// excludes active SVG/HTML; no HTTP/platform adapter is an application dependency.
func MatchesMediaType(m string, b []byte) bool {
	switch m {
	case "image/png":
		return bytes.HasPrefix(b, []byte{137, 80, 78, 71, 13, 10, 26, 10})
	case "image/jpeg":
		return bytes.HasPrefix(b, []byte{255, 216, 255})
	case "image/gif":
		return bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a"))
	case "image/webp":
		return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	case "audio/wav":
		return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE"
	case "audio/mpeg":
		return bytes.HasPrefix(b, []byte("ID3")) || (len(b) >= 4 && b[0] == 255 && b[1]&224 == 224)
	case "audio/flac":
		return bytes.HasPrefix(b, []byte("fLaC"))
	case "audio/ogg", "video/ogg":
		return bytes.HasPrefix(b, []byte("OggS"))
	case "audio/mp4", "video/mp4":
		return len(b) >= 12 && string(b[4:8]) == "ftyp"
	case "video/webm":
		return bytes.HasPrefix(b, []byte{26, 69, 223, 163})
	}
	return false
}

var (
	ErrInvalid     = errors.New("invalid media request")
	ErrUnavailable = errors.New("media unavailable")
	ErrConflict    = errors.New("media identity conflict")
	ErrRevoked     = errors.New("media authorization unavailable")
	ErrRange       = errors.New("media byte range unavailable")
	ErrUnknown     = errors.New("media transaction outcome requires original inspection")
)

const MaxAssetBytes int64 = 64 * 1024 * 1024
const ChunkBytes int64 = 256 * 1024
const MaxRangeBytes int64 = 1024 * 1024
const MaxLease = 15 * time.Second

type Scope struct{ TenantID, PrincipalID, Region, InstanceID, BranchID string }
type Owner struct{ TenantID, PrincipalID, Region string }
type Knowledge string

const (
	Committed         Knowledge = "COMMITTED"
	KnownNotCommitted Knowledge = "KNOWN_NOT_COMMITTED"
	Unknown           Knowledge = "RECONCILING"
)

// Reference retains the existing canonical AssetRef without granting anything
// from character-card URLs, upload labels, filenames or provider model names.
type Reference struct {
	AssetID            string          `json:"assetId"`
	AssetVersion       uint64          `json:"assetVersion"`
	ObjectVersionID    string          `json:"objectVersionId"`
	ContentHash        string          `json:"contentHash"`
	GovernanceRevision json.RawMessage `json:"governanceRevision"`
	LicenseVersion     string          `json:"licenseVersion"`
	Audience           json.RawMessage `json:"audience"`
	SourceManifest     json.RawMessage `json:"sourceManifest"`
}
type License struct {
	LicenseID    string    `json:"licenseId"`
	Version      string    `json:"licenseVersion"`
	EvidenceHash string    `json:"evidenceHash"`
	Evidence     string    `json:"evidence"`
	Issuer       string    `json:"issuer"`
	Purposes     []string  `json:"purposes"`
	ValidUntil   time.Time `json:"validUntil"`
	Revoked      bool      `json:"revoked"`
}
type Version struct {
	Scope                                            Scope
	Reference                                        Reference
	LicenseID, MIME, MediaType, ManifestID, SourceID string
	SourceRevision                                   uint64
	Bytes                                            int64
	ChunkHashes                                      []string
	CreatedAt                                        time.Time
	SourceValidUntil                                 time.Time
	Lifecycle                                        string
	GovernanceEpoch                                  uint64
}
type ImportCommand struct {
	CommandID, AssetID, LicenseID, LicenseVersion, MIME, ManifestID, SourceID string
	Scope                                                                     Scope
	// Original certificates are supplied by Core's admitted source pipeline.
	SourceManifest, Audience json.RawMessage
	Purpose                  string
}
type StoredObject struct {
	ObjectVersionID, ContentHash string
	Bytes                        int64
	ChunkHashes                  []string
}
type ImportReceipt struct {
	CommandID   string    `json:"commandId"`
	Fingerprint string    `json:"requestFingerprint"`
	Reference   Reference `json:"asset"`
	MIME        string    `json:"contentType"`
	Bytes       int64     `json:"totalBytes"`
	CreatedAt   time.Time `json:"createdAt"`
}
type LifecycleReceipt struct {
	CommandID     string    `json:"commandId"`
	AssetID       string    `json:"assetId"`
	Action        string    `json:"action"`
	State         string    `json:"state"`
	PhysicalState string    `json:"physicalState"`
	CreatedAt     time.Time `json:"createdAt"`
}
type ReadAuthorization struct {
	Version    Version
	ValidUntil time.Time
}
type ErasureJob struct {
	Scope                    Scope
	AssetID, ObjectVersionID string
	Version                  uint64
}
type PlaytestShare struct {
	GrantID, AssetID string
	AssetVersion     uint64
	ExpiresAt        time.Time
}

// CueBinding is an explicit author instruction, independent of model hints.
// Voice requires the hash of exact approved dialogue and its actual speaker.
type CueBinding struct {
	BindingID        string `json:"bindingId"`
	GrantID          string `json:"grantId"`
	SceneID          string `json:"sceneId"`
	AssetID          string `json:"assetId"`
	AssetVersion     uint64 `json:"assetVersion"`
	Kind             string `json:"kind"`
	AtOffsetMs       uint64 `json:"atOffsetMs"`
	CharacterID      string `json:"characterId,omitempty"`
	ApprovedTextHash string `json:"approvedTextHash,omitempty"`
	SegmentStartMs   uint64 `json:"segmentStartMs,omitempty"`
	SegmentEndMs     uint64 `json:"segmentEndMs,omitempty"`
	Channel          string `json:"channel,omitempty"`
	VolumePercent    uint64 `json:"volumePercent,omitempty"`
	Loop             bool   `json:"loop,omitempty"`
	Fit              string `json:"fit,omitempty"`
}
type PresentationMedia struct {
	Binding   CueBinding
	Reference Reference
}

// Plan is a projection of the original committed PresentationPlan only. A
// provider result, authored locator or uncommitted candidate is never a plan.
type Plan struct {
	PlanID         string          `json:"planId"`
	RunID          string          `json:"runId"`
	TurnID         string          `json:"turnId"`
	Audience       json.RawMessage `json:"audience"`
	SourceManifest json.RawMessage `json:"sourceManifest"`
	AssetManifest  struct {
		ManifestVersion string      `json:"manifestVersion"`
		Assets          []Reference `json:"assets"`
	} `json:"assetManifest"`
	OrderedCues []struct {
		Type  string     `json:"type"`
		Asset *Reference `json:"asset,omitempty"`
	} `json:"orderedCues"`
}
type LeaseRequest struct {
	RunID              string          `json:"runId"`
	PlanID             string          `json:"planId"`
	AssetID            string          `json:"assetId"`
	AssetVersion       uint64          `json:"assetVersion"`
	ClientCapabilities json.RawMessage `json:"clientCapabilities"`
}
type ReadLease struct {
	Kind          string    `json:"kind"`
	RunID         string    `json:"runId"`
	PlanID        string    `json:"planId"`
	AssetID       string    `json:"assetId"`
	AssetVersion  uint64    `json:"assetVersion"`
	ContentHash   string    `json:"contentHash"`
	MIME          string    `json:"contentType"`
	Bytes         int64     `json:"totalBytes"`
	MaxRangeBytes int64     `json:"maxRangeBytes"`
	Lease         string    `json:"lease"`
	ExpiresAt     time.Time `json:"expiresAt"`
	MaxAgeMs      int64     `json:"maxAgeMs"`
}
type LeaseBinding struct {
	Version                            int    `json:"v"`
	OwnerHash                          string `json:"ownerHash"`
	Scope                              Scope  `json:"scope"`
	SessionEpoch, AuthorizationVersion uint64
	RunID, PlanID, ReferenceHash       string
	AssetID                            string
	AssetVersion                       uint64
	Epoch                              uint64
	Capabilities                       json.RawMessage
	ExpiresAt                          time.Time
	IssuedAt                           time.Time
}
type ReadResult struct {
	Bytes             []byte
	MIME, ContentHash string
	Start, End, Total int64
	ExpiresAt         time.Time
}
