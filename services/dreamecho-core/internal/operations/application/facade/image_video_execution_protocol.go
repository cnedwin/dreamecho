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

type ImageVideoRuntimeAuthorization struct {
	SchemaVersion          string    `json:"schemaVersion"`
	Kind                   string    `json:"kind"`
	Audience               string    `json:"audience"`
	Permission             string    `json:"permission"`
	Action                 string    `json:"action"`
	RequiredRole           string    `json:"requiredRole"`
	Region                 string    `json:"region"`
	Capability             string    `json:"capability"`
	OwnerScopeHash         string    `json:"ownerScopeHash"`
	OperationID            string    `json:"operationId"`
	TaskID                 string    `json:"taskId"`
	TaskHash               string    `json:"taskHash"`
	AdmissionHash          string    `json:"admissionContentHash"`
	PlanHash               string    `json:"planHash"`
	OriginalInputHash      string    `json:"originalInputHash"`
	InputHash              string    `json:"inputHash"`
	SourceHash             string    `json:"sourceHash"`
	OutputRightsHash       string    `json:"outputRightsHash"`
	OutputAudienceHash     string    `json:"outputAudienceHash"`
	ModelIndex             uint32    `json:"modelIndex"`
	DeploymentID           string    `json:"deploymentId"`
	DeploymentRevision     uint64    `json:"deploymentRevision"`
	ConfigurationHash      string    `json:"configurationHash"`
	PhysicalBindingHash    string    `json:"physicalBindingHash"`
	ProviderIdentity       string    `json:"providerIdentity"`
	ProviderProfileKey     string    `json:"providerProfileKey"`
	ProviderModelKey       string    `json:"providerModelKey"`
	RoutingAttemptID       string    `json:"routingAttemptId"`
	DispatchID             string    `json:"dispatchId"`
	ProviderCallID         string    `json:"providerCallId"`
	ProviderIdempotencyKey string    `json:"providerIdempotencyKey"`
	WorkerID               string    `json:"workerId"`
	AssignmentID           string    `json:"assignmentId"`
	WriterID               string    `json:"writerId"`
	ControlVersion         uint64    `json:"controlVersion"`
	ExecutionFence         uint64    `json:"executionFence"`
	AuthorityGeneration    uint64    `json:"authorityGeneration"`
	WriterEvidenceHash     string    `json:"writerEvidenceHash"`
	ClaimID                string    `json:"claimId"`
	LeaseEpoch             uint64    `json:"leaseEpoch"`
	AttemptNumber          uint32    `json:"attemptNumber"`
	BudgetKind             string    `json:"budgetKind"`
	ProviderJobID          string    `json:"providerJobId,omitempty"`
	OriginalProviderCallID string    `json:"originalProviderCallId,omitempty"`
	OriginalRequestHash    string    `json:"originalRequestHash,omitempty"`
	PollSequence           uint32    `json:"pollSequence,omitempty"`
	IssuedAt               time.Time `json:"issuedAt"`
	ExpiresAt              time.Time `json:"expiresAt"`
	AdapterKey             string    `json:"adapterKey"`
	RequestHash            string    `json:"requestHash"`
	Proof                  string    `json:"proof"`
}
type ImageVideoRuntimeRequest struct {
	SchemaVersion   string                           `json:"schemaVersion"`
	Task            json.RawMessage                  `json:"task"`
	OriginalInput   json.RawMessage                  `json:"originalInput"`
	Provenance      json.RawMessage                  `json:"provenance"`
	ProcurementPlan domain.CapabilityProcurementPlan `json:"procurementPlan"`
	Input           json.RawMessage                  `json:"input"`
	Authorization   ImageVideoRuntimeAuthorization   `json:"authorization"`
	CanonicalJSON   []byte                           `json:"-"`
}
type ImageVideoRuntimeResult struct {
	SchemaVersion     string          `json:"schemaVersion"`
	OperationID       string          `json:"operationId"`
	ProviderCallID    string          `json:"providerCallId"`
	DispatchID        string          `json:"dispatchId"`
	RequestHash       string          `json:"requestHash"`
	PlanHash          string          `json:"planHash"`
	ConfigurationHash string          `json:"configurationHash"`
	Action            string          `json:"action"`
	Output            json.RawMessage `json:"output"`
	Transport         json.RawMessage `json:"transport"`
	Body              []byte          `json:"-"`
	CanonicalJSON     []byte          `json:"-"`
}

// A permit is produced only by the service after a new durable consumption and
// known COMMIT. Original reads/recovery never reconstruct a send permission.
type ImageVideoRuntimePermit struct {
	request ImageVideoRuntimeRequest
	used    atomic.Bool
}

func (p *ImageVideoRuntimePermit) Consume() (ImageVideoRuntimeRequest, error) {
	if p == nil || !p.used.CompareAndSwap(false, true) {
		return ImageVideoRuntimeRequest{}, domain.ErrImageVideoConflict
	}
	v := p.request
	v.Task = bytes.Clone(v.Task)
	v.Input = bytes.Clone(v.Input)
	v.OriginalInput = bytes.Clone(v.OriginalInput)
	v.Provenance = bytes.Clone(v.Provenance)
	v.CanonicalJSON = bytes.Clone(v.CanonicalJSON)
	v.ProcurementPlan.Models = append([]domain.CapabilityProcurementModel{}, v.ProcurementPlan.Models...)
	return v, nil
}
func imageVideoGrantSource(a ImageVideoRuntimeAuthorization) ([]byte, error) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(mustPolicyJSON(a), &fields) != nil {
		return nil, domain.ErrImageVideoInvalid
	}
	delete(fields, "proof")
	return canonical(mustPolicyJSON(fields))
}
func imageVideoRequestSource(r ImageVideoRuntimeRequest) ([]byte, error) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(mustPolicyJSON(r), &fields) != nil {
		return nil, domain.ErrImageVideoInvalid
	}
	var a map[string]json.RawMessage
	if json.Unmarshal(fields["authorization"], &a) != nil {
		return nil, domain.ErrImageVideoInvalid
	}
	delete(a, "proof")
	delete(a, "requestHash")
	fields["authorization"] = mustPolicyJSON(a)
	return canonical(mustPolicyJSON(fields))
}
func sealImageVideoRuntimeRequest(v CanonicalValidator, key []byte, r ImageVideoRuntimeRequest) (ImageVideoRuntimeRequest, error) {
	if v == nil || len(key) < 32 || len(key) > 64 || r.SchemaVersion != "2" || r.Authorization.AdapterKey != domain.ImageVideoAdapterKey || r.ProcurementPlan.Validate() != nil {
		return ImageVideoRuntimeRequest{}, domain.ErrImageVideoInvalid
	}
	for _, binding := range []struct {
		raw      json.RawMessage
		expected string
	}{{r.Task, r.Authorization.TaskHash}, {r.Input, r.Authorization.InputHash}, {r.OriginalInput, r.Authorization.OriginalInputHash}, {r.Provenance, r.Authorization.SourceHash}} {
		actual, e := imageVideoJSONHash(binding.raw)
		if e != nil {
			return ImageVideoRuntimeRequest{}, e
		}
		if actual != binding.expected {
			return ImageVideoRuntimeRequest{}, domain.ErrImageVideoConflict
		}
	}
	planHash, e := imageVideoObjectHash(r.ProcurementPlan)
	if e != nil {
		return ImageVideoRuntimeRequest{}, e
	}
	if planHash != r.Authorization.PlanHash {
		return ImageVideoRuntimeRequest{}, domain.ErrImageVideoConflict
	}
	source, e := imageVideoRequestSource(r)
	if e != nil {
		return ImageVideoRuntimeRequest{}, e
	}
	r.Authorization.RequestHash = domain.PerformancePolicyRawHash(source)
	source, e = imageVideoGrantSource(r.Authorization)
	if e != nil {
		return ImageVideoRuntimeRequest{}, e
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(source)
	r.Authorization.Proof = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	r.CanonicalJSON, e = canonical(mustPolicyJSON(r))
	if e != nil || len(r.CanonicalJSON) > domain.ImageVideoMaxRequestBytes || v.Validate("#/$defs/ImageVideoRuntimeRequestV2", r.CanonicalJSON) != nil {
		return ImageVideoRuntimeRequest{}, domain.ErrImageVideoInvalid
	}
	return r, nil
}
func decodeImageVideoRuntimeResult(v CanonicalValidator, raw []byte, request ImageVideoRuntimeRequest) (ImageVideoRuntimeResult, error) {
	var out ImageVideoRuntimeResult
	if v == nil || len(raw) < 1 || len(raw) > domain.ImageVideoMaxResultBytes || v.Validate("#/$defs/ImageVideoRuntimeResultV2", raw) != nil || json.Unmarshal(raw, &out) != nil {
		return out, domain.ErrImageVideoInvalid
	}
	a := request.Authorization
	if out.SchemaVersion != "2" || out.OperationID != a.OperationID || out.ProviderCallID != a.ProviderCallID || out.DispatchID != a.DispatchID || out.RequestHash != a.RequestHash || out.PlanHash != a.PlanHash || out.ConfigurationHash != a.ConfigurationHash || out.Action != a.Action {
		return ImageVideoRuntimeResult{}, domain.ErrImageVideoConflict
	}
	var result struct{ Kind, BodyBase64, ContentHash string }
	if json.Unmarshal(out.Output, &result) != nil {
		return ImageVideoRuntimeResult{}, domain.ErrImageVideoInvalid
	}
	if result.Kind == "proposed" {
		if len(result.BodyBase64) > 4*((domain.MaxPlayerMediaBytes+2)/3) {
			return ImageVideoRuntimeResult{}, domain.ErrImageVideoInvalid
		}
		body, e := base64.StdEncoding.Strict().DecodeString(result.BodyBase64)
		if e != nil || len(body) < 1 || len(body) > domain.MaxPlayerMediaBytes || base64.StdEncoding.EncodeToString(body) != result.BodyBase64 || domain.PerformancePolicyRawHash(body) != result.ContentHash {
			return ImageVideoRuntimeResult{}, domain.ErrImageVideoInvalid
		}
		out.Body = body
	}
	var e error
	out.CanonicalJSON, e = canonical(raw)
	if e != nil {
		return ImageVideoRuntimeResult{}, e
	}
	return out, nil
}
