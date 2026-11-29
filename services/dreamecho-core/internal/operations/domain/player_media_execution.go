package domain

import (
	"encoding/json"
	"errors"
	"time"
)

var ErrPlayerMediaUnavailable = errors.New("player media execution not configured")
var ErrPlayerMediaInvalid = errors.New("invalid player media operation")
var ErrPlayerMediaConflict = errors.New("player media original identity conflict")
var ErrPlayerMediaUnknown = errors.New("player media original outcome requires inspection")

const PlayerMediaAdapterKey = "dreamecho_player_media_tts_v1"
const PlayerMediaProtocol = "player-tts-v1"
const MaxPlayerMediaBytes = 16 * 1024 * 1024
const MaxPlayerMediaInputBytes = 65536

type PlayerMediaSelector struct {
	SourceRunID        string `json:"sourceRunId"`
	PlanID             string `json:"planId"`
	DeliveryHash       string `json:"deliveryHash"`
	DialogueCueID      string `json:"dialogueCueId"`
	SpeakerCharacterID string `json:"speakerCharacterId"`
}
type PlayerMediaSource struct {
	Scope                  Scope               `json:"scope"`
	Selector               PlayerMediaSelector `json:"selector"`
	TurnID                 string              `json:"turnId"`
	ManifestID             string              `json:"manifestId"`
	DeliverySourceID       string              `json:"deliverySourceId"`
	DeliverySourceRevision uint64              `json:"deliverySourceRevision"`
	DeliverySource         json.RawMessage     `json:"deliverySource"`
	SourceManifest         json.RawMessage     `json:"sourceManifest"`
	Audience               json.RawMessage     `json:"audience"`
	TextHash               string              `json:"textHash"`
	Locale                 string              `json:"locale"`
	// Exact already-approved text; not accepted from a client or an author URL.
	Text       string    `json:"-"`
	InputJSON  []byte    `json:"-"`
	InputHash  string    `json:"inputHash"`
	ValidUntil time.Time `json:"validUntil"`
}
type PlayerMediaVoice struct {
	GrantID            string    `json:"grantId"`
	OwnerPrincipalID   string    `json:"ownerPrincipalId"`
	CharacterID        string    `json:"characterId"`
	ProviderVoiceKey   string    `json:"providerVoiceKey"`
	ProviderProfileKey string    `json:"providerProfileKey"`
	LicenseID          string    `json:"licenseId"`
	LicenseVersion     string    `json:"licenseVersion"`
	ProvenanceHash     string    `json:"provenanceHash"`
	ValidUntil         time.Time `json:"validUntil"`
}
type PlayerMediaRegistry struct {
	DeploymentID            string    `json:"deploymentId"`
	DeploymentRevision      uint64    `json:"deploymentRevision"`
	AuthorizationID         string    `json:"authorizationId"`
	Revision                uint64    `json:"revision"`
	ConfigurationHash       string    `json:"configurationHash"`
	PhysicalBindingHash     string    `json:"physicalBindingHash"`
	ProviderIdentity        string    `json:"providerIdentity"`
	ProviderProfileKey      string    `json:"providerProfileKey"`
	ProviderModelKey        string    `json:"providerModelKey"`
	LogicalModelKey         string    `json:"logicalModelKey"`
	ExecutionLogin          string    `json:"executionLogin"`
	WorkerID                string    `json:"workerId"`
	WriterID                string    `json:"writerId"`
	AuthorityIdentityHash   string    `json:"authorityIdentityHash"`
	SupplierCurrency        string    `json:"supplierCurrency"`
	SupplierUpperBoundMinor uint64    `json:"supplierUpperBoundMinor"`
	MaxInputBytes           uint64    `json:"maxInputBytes"`
	MaxDurationMs           uint64    `json:"maxDurationMs"`
	MIME                    string    `json:"mimeType"`
	ValidUntil              time.Time `json:"validUntil"`
}
type PlayerMediaQuoteRequest struct {
	Source              PlayerMediaSelector `json:"source"`
	ModeKey             string              `json:"modeKey"`
	OfferKey            string              `json:"offerKey"`
	VoiceGrantID        string              `json:"voiceGrantId"`
	CatalogTag          string              `json:"catalogTag"`
	PreferenceTag       string              `json:"preferenceTag"`
	EntitlementRevision uint64              `json:"entitlementRevision"`
	MaxDurationMs       uint64              `json:"maxDurationMs"`
	MIME                string              `json:"mimeType"`
}
type PlayerMediaAcceptance struct {
	Kind         string `json:"kind"`
	QuoteID      string `json:"quoteId"`
	QuoteTag     string `json:"quoteTag"`
	PriceVersion string `json:"priceVersion"`
	TaskHash     string `json:"taskHash"`
}
type PlayerMediaCreateRequest struct {
	Source          PlayerMediaSelector   `json:"source"`
	Acceptance      PlayerMediaAcceptance `json:"acceptance"`
	ClientMessageID string                `json:"clientMessageId"`
}
type PlayerMediaOriginalQuery struct {
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
}
type PlayerMediaReceipt struct {
	OperationID        string              `json:"operationId"`
	TaskID             string              `json:"taskId"`
	IdempotencyKey     string              `json:"idempotencyKey"`
	RequestFingerprint string              `json:"requestFingerprint"`
	AdmissionHash      string              `json:"admissionContentHash"`
	Source             PlayerMediaSelector `json:"source"`
	State              string              `json:"state"`
	Funding            json.RawMessage     `json:"funding"`
	AcceptedAt         time.Time           `json:"acceptedAt"`
}
type PlayerMediaTask struct {
	Scope                                   Scope
	Receipt                                 PlayerMediaReceipt
	Source                                  PlayerMediaSource
	Voice                                   PlayerMediaVoice
	Registry                                PlayerMediaRegistry
	CanonicalTaskJSON                       []byte
	CanonicalRouteJSON                      []byte
	InputSourceJSON                         []byte
	AdmissionJSON                           []byte
	AuthorityGeneration                     uint64
	ControlVersion                          uint64
	Fence                                   uint64
	AssignmentID                            string
	CommitKey                               string
	State                                   string
	TaskVersion                             uint64
	ClaimID                                 string
	LeaseEpoch                              uint64
	LeaseUntil                              time.Time
	DeadlineAt                              time.Time
	ClockAt                                 time.Time
	HasConsumed                             bool
	HasUnknown                              bool
	DispatchID, ProviderCallID, RequestHash string
}
type PlayerMediaClaim struct {
	Scope                                  Scope
	OperationID, TaskID, ClaimID, WorkerID string
	ExpectedTaskVersion                    uint64
	LeaseDuration                          time.Duration
}
type PlayerMediaConsumption struct {
	Task                                                                       PlayerMediaTask
	AttemptID, DispatchID, ProviderCallID, ProviderIdempotencyKey, RequestHash string
	CanonicalAuthorizationJSON                                                 []byte
	CanonicalRequestJSON                                                       []byte
	ExpiresAt                                                                  time.Time
}
type PlayerMediaObservation struct {
	OperationID    string `json:"operationId"`
	ProviderCallID string `json:"providerCallId"`
	RequestHash    string `json:"requestHash"`
	State          string `json:"state"`
	ResponseHash   string `json:"responseHash"`
	ResponseBytes  uint64 `json:"responseBytes"`
	MIME           string `json:"mimeType"`
	Reason         string `json:"reason"`
}
type PlayerMediaSidecar struct {
	SchemaVersion         string              `json:"schemaVersion"`
	OperationID           string              `json:"operationId"`
	Version               uint64              `json:"version"`
	Source                PlayerMediaSelector `json:"source"`
	TextHash              string              `json:"textHash"`
	VoiceGrantID          string              `json:"voiceGrantId"`
	Asset                 json.RawMessage     `json:"asset"`
	SourceManifest        json.RawMessage     `json:"sourceManifest"`
	LicenseProvenanceHash string              `json:"licenseProvenanceHash"`
	TerminalHash          string              `json:"terminalContentHash"`
	CreatedAt             time.Time           `json:"createdAt"`
	DurationMs            uint64              `json:"durationMs"`
}
type PlayerMediaOriginal struct {
	Kind    string              `json:"kind"`
	Receipt *PlayerMediaReceipt `json:"receipt,omitempty"`
	Sidecar *PlayerMediaSidecar `json:"sidecar,omitempty"`
}

type PlayerMediaExclusion struct {
	Hash                                       string
	ControlVersion, Fence, AuthorityGeneration uint64
	Reason                                     string
}
type PlayerMediaVoiceOption struct {
	VoiceGrantID   string    `json:"voiceGrantId"`
	CharacterID    string    `json:"characterId"`
	ProvenanceHash string    `json:"licenseProvenanceHash"`
	ValidUntil     time.Time `json:"validUntil"`
}
type PlayerMediaVoiceReview struct {
	InstanceID         string    `json:"instanceId"`
	BranchID           string    `json:"branchId"`
	VoiceGrantID       string    `json:"voiceGrantId"`
	ContentGrantID     string    `json:"contentGrantId"`
	CharacterID        string    `json:"characterId"`
	SourceAssetID      string    `json:"sourceAssetId"`
	SourceAssetVersion uint64    `json:"sourceAssetVersion"`
	ProviderVoiceKey   string    `json:"providerVoiceKey"`
	ProviderProfileKey string    `json:"providerProfileKey"`
	ReviewEvidenceHash string    `json:"reviewEvidenceHash"`
	ValidUntil         time.Time `json:"validUntil"`
}
type PlayerMediaVoiceReviewer struct {
	Scope                              Scope
	SessionEpoch, AuthorizationVersion uint64
	ExpiresAt                          time.Time
}
type PlayerMediaStageRecord struct {
	IdentityHash    string `json:"identityHash"`
	ObjectVersionID string `json:"objectVersionId"`
	ContentHash     string `json:"contentHash"`
	Bytes           uint64 `json:"byteSize"`
	MIME            string `json:"mimeType"`
	DurationMs      uint64 `json:"durationMs"`
}
type PlayerMediaStageErasure struct {
	Scope       Scope
	OperationID string
	Record      PlayerMediaStageRecord
}
