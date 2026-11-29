package facade

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"sync/atomic"
	"time"

	"dreamecho.local/core/internal/operations/domain"
)

type PlayerMediaSelector = domain.PlayerMediaSelector
type PlayerMediaQuoteRequest = domain.PlayerMediaQuoteRequest
type PlayerMediaCreateRequest = domain.PlayerMediaCreateRequest
type PlayerMediaOriginalQuery = domain.PlayerMediaOriginalQuery
type PlayerMediaReceipt = domain.PlayerMediaReceipt
type PlayerMediaOriginal = domain.PlayerMediaOriginal
type PlayerMediaSidecar = domain.PlayerMediaSidecar
type PlayerMediaRegistry = domain.PlayerMediaRegistry
type PlayerMediaSource = domain.PlayerMediaSource
type PlayerMediaTask = domain.PlayerMediaTask

var ErrPlayerMediaUnavailable = domain.ErrPlayerMediaUnavailable
var ErrPlayerMediaInvalid = domain.ErrPlayerMediaInvalid
var ErrPlayerMediaConflict = domain.ErrPlayerMediaConflict
var ErrPlayerMediaUnknown = domain.ErrPlayerMediaUnknown

type PlayerMediaRuntimeInput struct {
	Kind                  string              `json:"kind"`
	Text                  string              `json:"text"`
	Locale                string              `json:"locale"`
	Source                PlayerMediaSelector `json:"source"`
	SourceManifest        json.RawMessage     `json:"sourceManifest"`
	Task                  json.RawMessage     `json:"task"`
	VoiceKey              string              `json:"voiceKey"`
	VoiceGrantID          string              `json:"voiceGrantId"`
	LicenseProvenanceHash string              `json:"licenseProvenanceHash"`
	MIME                  string              `json:"mimeType"`
	MaxDurationMs         uint64              `json:"maxDurationMs"`
}
type PlayerMediaRuntimeAuthorization struct {
	SchemaVersion          string `json:"schemaVersion"`
	Kind                   string `json:"kind"`
	Audience               string `json:"audience"`
	Permission             string `json:"permission"`
	OwnerScopeHash         string `json:"ownerScopeHash"`
	OperationID            string `json:"operationId"`
	AdmissionHash          string `json:"admissionContentHash"`
	TaskID                 string `json:"taskId"`
	TaskHash               string `json:"taskHash"`
	InputHash              string `json:"inputHash"`
	SourceManifestHash     string `json:"sourceManifestHash"`
	ConfigurationHash      string `json:"configurationHash"`
	PhysicalBindingHash    string `json:"physicalBindingHash"`
	AuthorizationID        string `json:"authorizationId"`
	AuthorizationRevision  uint64 `json:"authorizationRevision"`
	AttemptID              string `json:"attemptId"`
	DispatchID             string `json:"dispatchId"`
	ProviderCallID         string `json:"providerCallId"`
	ProviderIdempotencyKey string `json:"providerIdempotencyKey"`
	ProviderIdentity       string `json:"providerIdentity"`
	ProviderProfileKey     string `json:"providerProfileKey"`
	ProviderModelKey       string `json:"providerModelKey"`
	WorkerID               string `json:"workerId"`
	AssignmentID           string `json:"assignmentId"`
	WriterID               string `json:"writerId"`
	ControlVersion         uint64 `json:"controlVersion"`
	ExecutionFence         uint64 `json:"executionFence"`
	AuthorityGeneration    uint64 `json:"authorityGeneration"`
	ClaimID                string `json:"claimId"`
	LeaseEpoch             uint64 `json:"leaseEpoch"`
	IssuedAt               string `json:"issuedAt"`
	ExpiresAt              string `json:"expiresAt"`
	RequestHash            string `json:"requestHash"`
	Proof                  string `json:"proof"`
	AdapterKey             string `json:"adapterKey"`
}
type PlayerMediaRuntimeRequest struct {
	SchemaVersion string                          `json:"schemaVersion"`
	Input         PlayerMediaRuntimeInput         `json:"input"`
	Authorization PlayerMediaRuntimeAuthorization `json:"authorization"`
	CanonicalJSON []byte                          `json:"-"`
}
type PlayerMediaRuntimeCandidate struct {
	SchemaVersion     string                        `json:"schemaVersion"`
	Status            string                        `json:"status"`
	OperationID       string                        `json:"operationId"`
	ProviderCallID    string                        `json:"providerCallId"`
	RequestHash       string                        `json:"requestHash"`
	ConfigurationHash string                        `json:"configurationHash"`
	MIME              string                        `json:"mimeType"`
	ContentHash       string                        `json:"contentHash"`
	BodyBase64        string                        `json:"bodyBase64"`
	Transport         domain.PlayerMediaObservation `json:"transport"`
	Bytes             []byte                        `json:"-"`
	DurationMs        uint64                        `json:"-"`
}

// Only a new durable consumption INSERT with known COMMIT can construct this
// permit. Neither an original record nor a successful read can reconstruct it.
type PlayerMediaSendPermit struct {
	owner    *PlayerMediaExecutionService
	task     PlayerMediaTask
	request  PlayerMediaRuntimeRequest
	consumed atomic.Bool
}

func (p *PlayerMediaSendPermit) Consume() (PlayerMediaRuntimeRequest, error) {
	if p == nil || p.owner == nil || !p.consumed.CompareAndSwap(false, true) {
		return PlayerMediaRuntimeRequest{}, ErrPlayerMediaUnknown
	}
	r := p.request
	r.CanonicalJSON = bytes.Clone(r.CanonicalJSON)
	r.Input.SourceManifest = bytes.Clone(r.Input.SourceManifest)
	r.Input.Task = bytes.Clone(r.Input.Task)
	return r, nil
}
func mediaProtocolUnsigned(r PlayerMediaRuntimeRequest) ([]byte, error) {
	root := map[string]any{"schemaVersion": r.SchemaVersion, "input": r.Input}
	a := map[string]json.RawMessage{}
	if json.Unmarshal(mustPolicyJSON(r.Authorization), &a) != nil {
		return nil, ErrPlayerMediaInvalid
	}
	delete(a, "proof")
	delete(a, "requestHash")
	root["authorization"] = a
	return canonical(mustPolicyJSON(root))
}
func mediaProtocolProof(key []byte, a PlayerMediaRuntimeAuthorization) (string, error) {
	m := map[string]json.RawMessage{}
	if len(key) < 32 || json.Unmarshal(mustPolicyJSON(a), &m) != nil {
		return "", ErrPlayerMediaInvalid
	}
	delete(m, "proof")
	b, e := canonical(mustPolicyJSON(m))
	if e != nil {
		return "", e
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(b)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}
func sealPlayerMediaRequest(v CanonicalValidator, key []byte, r PlayerMediaRuntimeRequest) (PlayerMediaRuntimeRequest, error) {
	unsigned, e := mediaProtocolUnsigned(r)
	if e != nil {
		return r, e
	}
	r.Authorization.RequestHash = domain.PerformancePolicyRawHash(unsigned)
	r.Authorization.Proof, e = mediaProtocolProof(key, r.Authorization)
	if e != nil {
		return r, e
	}
	raw, e := canonical(mustPolicyJSON(r))
	if e != nil || len(raw) > 262144 || v.Validate("#/$defs/PlayerMediaRuntimeRequestV1", raw) != nil {
		return r, ErrPlayerMediaInvalid
	}
	r.CanonicalJSON = raw
	return r, nil
}
func DecodePlayerMediaCandidate(v CanonicalValidator, raw []byte, r PlayerMediaRuntimeRequest) (PlayerMediaRuntimeCandidate, error) {
	var c PlayerMediaRuntimeCandidate
	if v == nil || len(raw) < 2 || len(raw) > 24*1024*1024 || v.Validate("#/$defs/PlayerMediaRuntimeResultV1", raw) != nil || json.Unmarshal(raw, &c) != nil {
		return c, ErrPlayerMediaInvalid
	}
	if c.SchemaVersion != "1" || c.OperationID != r.Authorization.OperationID || c.ProviderCallID != r.Authorization.ProviderCallID || c.RequestHash != r.Authorization.RequestHash || c.ConfigurationHash != r.Authorization.ConfigurationHash || c.Transport.OperationID != c.OperationID || c.Transport.ProviderCallID != c.ProviderCallID || c.Transport.RequestHash != c.RequestHash {
		return c, ErrPlayerMediaInvalid
	}
	if c.Status != "proposed" {
		if (c.Status != "not_sent" && c.Status != "unknown") || c.BodyBase64 != "" || c.ContentHash != "" {
			return c, ErrPlayerMediaInvalid
		}
		return c, nil
	}
	if c.MIME != r.Input.MIME || len(c.BodyBase64) > base64.StdEncoding.EncodedLen(domain.MaxPlayerMediaBytes) {
		return c, ErrPlayerMediaInvalid
	}
	b, e := base64.StdEncoding.Strict().DecodeString(c.BodyBase64)
	if e != nil || len(b) == 0 || len(b) > domain.MaxPlayerMediaBytes || domain.PerformancePolicyRawHash(b) != c.ContentHash || c.Transport.ResponseHash != c.ContentHash || c.Transport.ResponseBytes != uint64(len(b)) || c.Transport.State != "complete" {
		return c, ErrPlayerMediaInvalid
	}
	duration, e := playerMediaAudioDuration(b, c.MIME)
	if e != nil || duration < 1 || duration > r.Input.MaxDurationMs {
		return c, ErrPlayerMediaInvalid
	}
	c.Bytes = b
	c.DurationMs = duration
	c.BodyBase64 = ""
	return c, nil
}
func mediaInputJSON(source PlayerMediaSource) ([]byte, error) {
	return canonical(mustPolicyJSON(map[string]any{"kind": "approved_dialogue", "instruction": source.Text, "referenceSources": []any{}}))
}
func mediaLeaseLimit(now time.Time, limits ...time.Time) time.Time {
	until := now.Add(120 * time.Second)
	for _, v := range limits {
		if !v.IsZero() && v.Before(until) {
			until = v
		}
	}
	return until
}
