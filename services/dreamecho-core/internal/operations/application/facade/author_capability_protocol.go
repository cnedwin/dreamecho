package facade

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"sync/atomic"

	"dreamecho.local/core/internal/operations/domain"
)

const AuthorCapabilityAdapterKey = "dreamecho_author_capability_text_v2"
const AuthorCapabilityAdapterVersion = "2"
const authorCapabilityMaxRequestBytes = 1179648
const authorCapabilityMaxResultBytes = 1179648

// The independent AUTHOR protocol never borrows a World run, turn, read scope,
// ActorStep or user session. These values describe a consumed durable attempt;
// a valid representation alone does not grant permission to send.
type AuthorCapabilityAuthorization struct {
	PlanHash                  string                        `json:"planHash"`
	FirstDispatchHash         string                        `json:"firstDispatchHash"`
	ModelIndex                uint32                        `json:"modelIndex"`
	ProviderProfileKey        string                        `json:"providerProfileKey"`
	ProviderModelKey          string                        `json:"providerModelKey"`
	ProviderConfigurationHash string                        `json:"providerConfigurationHash"`
	DeploymentID              string                        `json:"deploymentId"`
	DeploymentRevision        uint64                        `json:"deploymentRevision"`
	PhysicalBindingHash       string                        `json:"physicalBindingHash"`
	ClaimID                   string                        `json:"claimId"`
	LeaseEpoch                uint64                        `json:"leaseEpoch"`
	SchemaVersion             string                        `json:"schemaVersion"`
	Kind                      string                        `json:"kind"`
	Audience                  string                        `json:"audience"`
	Permission                string                        `json:"permission"`
	Anchor                    domain.RoutingOperationAnchor `json:"anchor"`
	TaskID                    string                        `json:"taskId"`
	TaskHash                  string                        `json:"taskHash"`
	ContextHash               string                        `json:"contextHash"`
	ContextCanonicalBytes     uint64                        `json:"contextCanonicalBytes"`
	ConfigurationHash         string                        `json:"configurationHash"`
	DependencyManifestHash    string                        `json:"dependencyManifestHash"`
	TargetField               string                        `json:"targetField"`
	RoutingAttemptID          string                        `json:"routingAttemptId"`
	DispatchAuthorizationID   string                        `json:"dispatchAuthorizationId"`
	ProviderCallID            string                        `json:"providerCallId"`
	ProviderIdempotencyKey    string                        `json:"providerIdempotencyKey"`
	ProviderIdentity          string                        `json:"providerIdentity"`
	WorkerID                  string                        `json:"workerId"`
	AssignmentID              string                        `json:"assignmentId"`
	WriterID                  string                        `json:"writerId"`
	ControlVersion            uint64                        `json:"controlVersion"`
	ExecutionFence            uint64                        `json:"executionFence"`
	AuthorityGeneration       uint64                        `json:"authorityGeneration"`
	BudgetVersion             string                        `json:"budgetVersion"`
	AttemptNumber             uint64                        `json:"attemptNumber"`
	BudgetKind                string                        `json:"budgetKind"`
	IssuedAt                  string                        `json:"issuedAt"`
	ExpiresAt                 string                        `json:"expiresAt"`
	RequestHash               string                        `json:"requestHash"`
	Proof                     string                        `json:"proof"`
	AdapterKey                string                        `json:"adapterKey"`
	AdapterVersion            string                        `json:"adapterVersion"`
}

type AuthorCapabilityRequest struct {
	ProcurementPlan     domain.CapabilityProcurementPlan     `json:"procurementPlan"`
	FirstDispatch       domain.AuthorCapabilityFirstDispatch `json:"firstDispatch"`
	SchemaVersion       string                               `json:"schemaVersion"`
	Task                json.RawMessage                      `json:"task"`
	Context             json.RawMessage                      `json:"context"`
	Authorization       AuthorCapabilityAuthorization        `json:"authorization"`
	CanonicalJSON       []byte                               `json:"-"`
	EndpointBindingHash string                               `json:"-"`
}

// AuthorCapabilityPermit can only be created by this facade after a new unique
// consumption INSERT and a known COMMIT. Neither an original nor the audit
// CreatedInThisTransaction fact can reconstruct it after a crash or uncertainty.
type AuthorCapabilityPermit struct {
	request  AuthorCapabilityRequest
	consumed atomic.Bool
	owner    *AuthorCapabilityService
	lease    domain.AuthorExecutionLease
}

func (p *AuthorCapabilityPermit) EndpointBindingHash() string {
	if p == nil {
		return ""
	}
	return p.request.EndpointBindingHash
}

func (p *AuthorCapabilityPermit) Consume() (AuthorCapabilityRequest, error) {
	if p == nil || !p.consumed.CompareAndSwap(false, true) {
		return AuthorCapabilityRequest{}, domain.ErrRoutingAuthorityLost
	}
	return cloneAuthorCapabilityRequest(p.request), nil
}
func cloneAuthorCapabilityRequest(r AuthorCapabilityRequest) AuthorCapabilityRequest {
	r.Task = bytes.Clone(r.Task)
	r.Context = bytes.Clone(r.Context)
	r.CanonicalJSON = bytes.Clone(r.CanonicalJSON)
	r.Authorization.Anchor = domain.CloneRoutingOperationAnchor(r.Authorization.Anchor)
	r.ProcurementPlan.Models = append([]domain.CapabilityProcurementModel(nil), r.ProcurementPlan.Models...)
	r.ProcurementPlan.CircuitPolicy.BackupModelKeys = append([]string(nil), r.ProcurementPlan.CircuitPolicy.BackupModelKeys...)
	return r
}

func authorCapabilityHashSource(r AuthorCapabilityRequest) ([]byte, error) {
	value, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(value, &root) != nil {
		return nil, domain.ErrRoutingInvalid
	}
	var auth map[string]json.RawMessage
	if json.Unmarshal(root["authorization"], &auth) != nil {
		return nil, domain.ErrRoutingInvalid
	}
	delete(auth, "requestHash")
	delete(auth, "proof")
	root["authorization"], e = json.Marshal(auth)
	if e != nil {
		return nil, e
	}
	value, e = json.Marshal(root)
	if e != nil {
		return nil, e
	}
	return canonical(value)
}
func authorCapabilityProofSource(a AuthorCapabilityAuthorization) ([]byte, error) {
	value, e := json.Marshal(a)
	if e != nil {
		return nil, e
	}
	var auth map[string]json.RawMessage
	if json.Unmarshal(value, &auth) != nil {
		return nil, domain.ErrRoutingInvalid
	}
	delete(auth, "proof")
	value, e = json.Marshal(auth)
	if e != nil {
		return nil, e
	}
	return canonical(value)
}
func authorCapabilityProofValid(key []byte, r AuthorCapabilityRequest) bool {
	if len(key) < 32 {
		return false
	}
	source, e := authorCapabilityHashSource(r)
	if e != nil || domain.PerformancePolicyRawHash(source) != r.Authorization.RequestHash {
		return false
	}
	proof, e := base64.RawURLEncoding.DecodeString(r.Authorization.Proof)
	if e != nil {
		return false
	}
	source, e = authorCapabilityProofSource(r.Authorization)
	if e != nil {
		return false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(source)
	return hmac.Equal(mac.Sum(nil), proof)
}

func authorCapabilitySeal(v CanonicalValidator, key, task, context []byte, a AuthorCapabilityAuthorization, plan domain.CapabilityProcurementPlan, first domain.AuthorCapabilityFirstDispatch) (AuthorCapabilityRequest, error) {
	empty := AuthorCapabilityRequest{}
	if !routingValidatorConfigured(v) || len(key) < 32 {
		return empty, domain.ErrRoutingNotConfigured
	}
	codec := NewRoutingCodec(v)
	task, e := codec.decode(task, "PerformanceAuthorRetailTaskV1", 262144)
	if e != nil {
		return empty, e
	}
	context, e = codec.decode(context, "AuthorRuntimeContextV1", 1048576)
	if e != nil {
		return empty, e
	}
	if a.AdapterKey != AuthorCapabilityAdapterKey || a.AdapterVersion != AuthorCapabilityAdapterVersion || a.TaskHash != domain.PerformancePolicyRawHash(task) || a.ContextHash != domain.PerformancePolicyRawHash(context) || a.ContextCanonicalBytes != uint64(len(context)) {
		return empty, domain.ErrRoutingInvalid
	}
	r := AuthorCapabilityRequest{SchemaVersion: "2", Task: task, Context: context, Authorization: a, ProcurementPlan: plan, FirstDispatch: first}
	source, e := authorCapabilityHashSource(r)
	if e != nil {
		return empty, domain.ErrRoutingInvalid
	}
	r.Authorization.RequestHash = domain.PerformancePolicyRawHash(source)
	source, e = authorCapabilityProofSource(r.Authorization)
	if e != nil {
		return empty, domain.ErrRoutingInvalid
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(source)
	r.Authorization.Proof = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	raw, e := json.Marshal(r)
	if e != nil {
		return empty, domain.ErrRoutingInvalid
	}
	r.CanonicalJSON, e = codec.decode(raw, "AuthorCapabilityTextExecutionRequestV2", authorCapabilityMaxRequestBytes)
	if e != nil {
		return empty, e
	}
	return cloneAuthorCapabilityRequest(r), nil
}

var authorCapabilityBindingKeys = []string{"planHash", "firstDispatchHash", "modelIndex", "providerProfileKey", "providerModelKey", "providerConfigurationHash", "deploymentId", "deploymentRevision", "physicalBindingHash", "claimId", "leaseEpoch", "anchor", "taskId", "taskHash", "contextHash", "contextCanonicalBytes", "configurationHash", "dependencyManifestHash", "targetField", "routingAttemptId", "dispatchAuthorizationId", "providerCallId", "providerIdentity", "controlVersion", "executionFence", "authorityGeneration", "requestHash", "adapterKey", "adapterVersion"}

// AuthorCapabilityCandidate is untrusted supplier output. Its hash and transport
// observations are not a source-write permit, funding proof or cost finality.
type AuthorCapabilityCandidate struct {
	Status                 string
	CanonicalCandidateJSON []byte
	CandidateHash          string
	CanonicalTransportJSON []byte
	CanonicalResultJSON    []byte
}

func DecodeAuthorCapabilityCandidate(v CanonicalValidator, raw []byte, request AuthorCapabilityRequest) (AuthorCapabilityCandidate, error) {
	empty := AuthorCapabilityCandidate{}
	captured := cloneAuthorCapabilityRequest(request)
	canonicalResult, e := NewRoutingCodec(v).decode(raw, "AuthorCapabilityTextExecutionResultV2", authorCapabilityMaxResultBytes)
	if e != nil {
		return empty, e
	}
	if len(canonicalResult) > 1052672 {
		return empty, domain.ErrRoutingBudget
	}
	var result struct {
		Status                  string
		Binding                 map[string]json.RawMessage
		Candidate               json.RawMessage
		CandidateHash           *string
		CandidateCanonicalBytes *uint64
		Transport               json.RawMessage
	}
	if json.Unmarshal(canonicalResult, &result) != nil {
		return empty, domain.ErrRoutingInvalid
	}
	authRaw, e := json.Marshal(captured.Authorization)
	if e != nil {
		return empty, domain.ErrRoutingInvalid
	}
	var auth map[string]json.RawMessage
	if json.Unmarshal(authRaw, &auth) != nil || len(result.Binding) != len(authorCapabilityBindingKeys) {
		return empty, domain.ErrRoutingInvalid
	}
	expectedBinding := make(map[string]json.RawMessage, len(authorCapabilityBindingKeys))
	for _, key := range authorCapabilityBindingKeys {
		expectedBinding[key] = auth[key]
	}
	expectedRaw, e := json.Marshal(expectedBinding)
	if e != nil {
		return empty, domain.ErrRoutingInvalid
	}
	actualRaw, e := json.Marshal(result.Binding)
	if e != nil || !jsonEqual(expectedRaw, actualRaw) {
		return empty, domain.ErrRoutingInvalid
	}
	var transport struct {
		State, OutputState string
		HTTPStatus         uint16
	}
	if json.Unmarshal(result.Transport, &transport) != nil {
		return empty, domain.ErrRoutingInvalid
	}
	out := AuthorCapabilityCandidate{Status: result.Status, CanonicalTransportJSON: bytes.Clone(result.Transport), CanonicalResultJSON: bytes.Clone(canonicalResult)}
	switch result.Status {
	case "proposed":
		candidate, e := canonical(result.Candidate)
		if e != nil || result.CandidateHash == nil || result.CandidateCanonicalBytes == nil || *result.CandidateHash != domain.PerformancePolicyRawHash(candidate) || *result.CandidateCanonicalBytes != uint64(len(candidate)) || transport.State != "response_received" || transport.OutputState != "complete" || transport.HTTPStatus != 200 {
			return empty, domain.ErrRoutingInvalid
		}
		var task struct {
			Selection  struct{ Capability string }
			Parameters json.RawMessage
		}
		if json.Unmarshal(captured.Task, &task) != nil || !authorExecutionResultSupported(v, task.Selection.Capability, task.Parameters, candidate) {
			return empty, domain.ErrRoutingInvalid
		}
		out.CanonicalCandidateJSON = bytes.Clone(candidate)
		out.CandidateHash = *result.CandidateHash
	case "not_sent":
		if transport.State != "not_sent" {
			return empty, domain.ErrRoutingInvalid
		}
	case "unknown":
		if transport.State != "unknown" && (transport.State != "response_received" || transport.OutputState != "none") {
			return empty, domain.ErrRoutingInvalid
		}
	default:
		return empty, domain.ErrRoutingInvalid
	}
	return out, nil
}
