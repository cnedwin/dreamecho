package domain

import (
	"encoding/json"
	"errors"
	"time"
)

var ErrImageVideoUnavailable = errors.New("image/video execution is not configured")

// A validated, durably erased source is distinct from configuration or read
// failures. Only this positive evidence can end preparation for source loss.
var ErrImageVideoSourceErased = errors.New("image/video execution source is erased")
var ErrImageVideoNotFound = errors.New("image/video result is not available in the current owner scope")
var ErrImageVideoInvalid = errors.New("invalid image/video execution request")
var ErrImageVideoConflict = errors.New("image/video original conflicts")
var ErrImageVideoUnknown = errors.New("image/video command outcome requires original inspection")
var ErrImageVideoUnsupported = errors.New("image/video capability or safe decoder is unsupported")

const ImageVideoMaxRequestBytes = 524288
const ImageVideoMaxResultBytes = 24 * 1024 * 1024
const ImageVideoAdapterKey = "dreamecho_image_video_v2"

// Source is a closed canonical discriminated union. The PLAYER branch contains
// an actual committed selector; AUTHOR contains the actual saved editor target.
// It never manufactures Memory/World IDs for account-scoped author creation.
type ImageVideoSourceSelector struct {
	Kind    string               `json:"kind"`
	World   *PlayerMediaSelector `json:"world,omitempty"`
	Creator json.RawMessage      `json:"creator,omitempty"`
}
type ImageVideoParameters struct {
	Kind            string `json:"kind"`
	Width           uint32 `json:"width"`
	Height          uint32 `json:"height"`
	DurationMs      uint64 `json:"durationMs,omitempty"`
	FramesPerSecond uint32 `json:"framesPerSecond,omitempty"`
	MIME            string `json:"mimeType,omitempty"`
}
type ImageVideoProcurementConsent struct {
	AllowBackup                 bool   `json:"allowBackup"`
	AllowUncertainPrimaryBackup bool   `json:"allowUncertainPrimaryBackup"`
	MaxGenerationCalls          uint32 `json:"maxGenerationCalls"`
	MaxReadOnlyPollCalls        uint32 `json:"maxReadOnlyPollCalls"`
}
type ImageVideoQuoteRequest struct {
	SchemaVersion       string                       `json:"schemaVersion"`
	Source              ImageVideoSourceSelector     `json:"source"`
	Capability          string                       `json:"capability"`
	ModeKey             *string                      `json:"modeKey"`
	OfferKey            string                       `json:"offerKey"`
	CatalogTag          string                       `json:"catalogTag"`
	PreferenceTag       string                       `json:"preferenceTag"`
	EntitlementRevision uint64                       `json:"entitlementRevision"`
	InputHash           string                       `json:"inputHash,omitempty"`
	InputCanonicalBytes uint64                       `json:"inputCanonicalBytes,omitempty"`
	Parameters          ImageVideoParameters         `json:"parameters"`
	Procurement         ImageVideoProcurementConsent `json:"procurement"`
}
type ImageVideoQuote struct {
	SchemaVersion   string                    `json:"schemaVersion"`
	Quote           json.RawMessage           `json:"quote"`
	ProcurementPlan CapabilityProcurementPlan `json:"procurementPlan"`
	PlanHash        string                    `json:"planHash"`
	ExpiresAt       time.Time                 `json:"expiresAt"`
}
type ImageVideoCreateRequest struct {
	SchemaVersion   string                   `json:"schemaVersion"`
	ClientMessageID string                   `json:"clientMessageId"`
	Source          ImageVideoSourceSelector `json:"source"`
	Acceptance      json.RawMessage          `json:"acceptance"`
	PlanHash        string                   `json:"planHash"`
	Input           json.RawMessage          `json:"input,omitempty"`
}
type ImageVideoOriginalQuery struct {
	SchemaVersion      string `json:"schemaVersion"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
}
type ImageVideoReceipt struct {
	SchemaVersion      string                   `json:"schemaVersion"`
	OperationID        string                   `json:"operationId"`
	TaskID             string                   `json:"taskId"`
	IdempotencyKey     string                   `json:"idempotencyKey"`
	RequestFingerprint string                   `json:"requestFingerprint"`
	AdmissionHash      string                   `json:"admissionContentHash"`
	PlanHash           string                   `json:"planHash"`
	Source             ImageVideoSourceSelector `json:"source"`
	State              string                   `json:"state"`
	AcceptedAt         time.Time                `json:"acceptedAt"`
}
type ImageVideoOriginal struct {
	Kind    string             `json:"kind"`
	Receipt *ImageVideoReceipt `json:"receipt,omitempty"`
	Result  json.RawMessage    `json:"result,omitempty"`
}
type ImageVideoSource struct {
	Kind                  string                   `json:"kind"`
	Locale                string                   `json:"locale"`
	Scope                 Scope                    `json:"scope"`
	Selector              ImageVideoSourceSelector `json:"selector"`
	InputHash             string                   `json:"inputHash"`
	InputCanonicalBytes   uint64                   `json:"inputCanonicalBytes"`
	SourceHash            string                   `json:"sourceHash"`
	SourceManifest        json.RawMessage          `json:"sourceManifest"`
	WorldDelivery         json.RawMessage          `json:"worldDelivery,omitempty"`
	OutputAudience        json.RawMessage          `json:"outputAudience"`
	OutputRightsHash      string                   `json:"outputRightsHash"`
	GenerationInputSource json.RawMessage          `json:"generationInputSource"`
	CreatorLease          json.RawMessage          `json:"creatorLease"`
	ValidUntil            time.Time                `json:"validUntil"`
	Prompt                string                   `json:"-"`
	CanonicalInputJSON    []byte                   `json:"-"`
}

// Infrastructure registration metadata; not a public request, permission or an
// inferred capability from a label. The adapter returns only actual current rows.
type ImageVideoBackend struct {
	Model                       CapabilityProcurementModel
	AuthorizationID             string
	AuthorizationRevision       uint64
	WorkerID                    string
	WriterID                    string
	AssignedServiceLogin        string
	AuthorityIdentityHash       string
	MaxInputBytes               uint64
	MaxWidth, MaxHeight         uint32
	MaxDurationMs               uint64
	MaxFrames                   uint64
	ReadOnlyPollUpperBoundMinor uint64
	ReadOnlyPollMinIntervalMs   uint64
	MaxCallsPerMinute           uint32
	EndpointBindingHash         string
}
type ImageVideoTask struct {
	Scope                Scope
	Receipt              ImageVideoReceipt
	Source               ImageVideoSource
	Plan                 CapabilityProcurementPlan
	CanonicalTaskJSON    json.RawMessage
	AssignedServiceLogin string
	WorkerID             string
	WriterID             string
	AssignmentID         string
	AuthorityGeneration  uint64
	WriterEvidenceHash   string
	ControlVersion       uint64
	Fence                uint64
	ClaimID              string
	LeaseEpoch           uint64
	TaskVersion          uint64
	LeaseUntil           time.Time
	DeadlineAt           time.Time
	HasConsumed          bool
	HasUnknown           bool
	State                string
	CommitKey            string
	Backends             []ImageVideoBackend
}

// Frozen with the existing PerformanceQuote, in the quote's transaction. This
// stores only procurement/source binding metadata and never a second price.
type ImageVideoFrozenQuote struct {
	Scope     Scope
	Request   ImageVideoQuoteRequest
	Source    ImageVideoSource
	Plan      CapabilityProcurementPlan
	PlanHash  string
	Backends  []ImageVideoBackend
	QuoteJSON json.RawMessage
}
type ImageVideoClaim struct {
	Scope                                  Scope
	OperationID, TaskID, ClaimID, WorkerID string
	ExpectedTaskVersion                    uint64
	LeaseDuration                          time.Duration
}

func ValidateImageVideoParameters(p ImageVideoParameters, capability string) error {
	image := capability == "story_image" || capability == "ugc_image"
	video := capability == "story_video" || capability == "ugc_video"
	if image {
		if p.Kind != "image" || p.Width < 256 || p.Width > 2048 || p.Height < 256 || p.Height > 2048 || p.Width%64 != 0 || p.Height%64 != 0 || p.DurationMs != 0 || p.FramesPerSecond != 0 || p.MIME != "" {
			return ErrImageVideoInvalid
		}
		return nil
	}
	if !video || p.Kind != "video" || p.Width < 256 || p.Width > 1280 || p.Height < 256 || p.Height > 720 || p.Width%16 != 0 || p.Height%16 != 0 || p.DurationMs < 1000 || p.DurationMs > 8000 || (p.FramesPerSecond != 24 && p.FramesPerSecond != 30) || (p.MIME != "video/mp4" && p.MIME != "video/webm") || p.DurationMs*uint64(p.FramesPerSecond) > 240000 {
		return ErrImageVideoUnsupported
	}
	return nil
}
func ValidateImageVideoSelector(q ImageVideoSourceSelector, role string) error {
	if role == "PLAYER" {
		if q.Kind != "world_committed" || q.World == nil || len(q.Creator) != 0 || !ValidPerformancePolicyID(q.World.SourceRunID, "run") || !ValidPerformancePolicyID(q.World.PlanID, "plan") || !ValidPerformancePolicyID(q.World.DialogueCueID, "cue") || !ValidPerformancePolicyID(q.World.SpeakerCharacterID, "character") || !validCapabilityProcurementHash(q.World.DeliveryHash) {
			return ErrImageVideoInvalid
		}
		return nil
	}
	if role != "AUTHOR" || q.Kind != "author_creator" || q.World != nil || len(q.Creator) < 2 || len(q.Creator) > 16384 {
		return ErrImageVideoInvalid
	}
	return nil
}
