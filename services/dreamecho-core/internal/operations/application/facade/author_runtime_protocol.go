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

const AuthorRuntimeAdapterKey = "dreamecho_author_runtime_text_v1"
const AuthorRuntimeAdapterVersion = "sha256:7d5886e5226cb4a19689c8b508fa371cb879104ae809178f7e137be99e1a10e0"
const authorRuntimeMaxRequestBytes = 1179648
const authorRuntimeMaxResultBytes = 1179648

// The independent AUTHOR protocol never borrows a World run, turn, read scope,
// ActorStep or user session. These values describe a consumed durable attempt;
// a valid representation alone does not grant permission to send.
type AuthorRuntimeAuthorization struct {
	SchemaVersion           string                        `json:"schemaVersion"`
	Kind                    string                        `json:"kind"`
	Audience                string                        `json:"audience"`
	Permission              string                        `json:"permission"`
	Anchor                  domain.RoutingOperationAnchor `json:"anchor"`
	TaskID                  string                        `json:"taskId"`
	TaskHash                string                        `json:"taskHash"`
	ContextHash             string                        `json:"contextHash"`
	ContextCanonicalBytes   uint64                        `json:"contextCanonicalBytes"`
	ConfigurationHash       string                        `json:"configurationHash"`
	DependencyManifestHash  string                        `json:"dependencyManifestHash"`
	TargetField             string                        `json:"targetField"`
	RoutingAttemptID        string                        `json:"routingAttemptId"`
	DispatchAuthorizationID string                        `json:"dispatchAuthorizationId"`
	ProviderCallID          string                        `json:"providerCallId"`
	ProviderIdempotencyKey  string                        `json:"providerIdempotencyKey"`
	ProviderIdentity        string                        `json:"providerIdentity"`
	WorkerID                string                        `json:"workerId"`
	AssignmentID            string                        `json:"assignmentId"`
	WriterID                string                        `json:"writerId"`
	ControlVersion          uint64                        `json:"controlVersion"`
	ExecutionFence          uint64                        `json:"executionFence"`
	AuthorityGeneration     uint64                        `json:"authorityGeneration"`
	BudgetVersion           string                        `json:"budgetVersion"`
	AttemptNumber           uint64                        `json:"attemptNumber"`
	BudgetKind              string                        `json:"budgetKind"`
	IssuedAt                string                        `json:"issuedAt"`
	ExpiresAt               string                        `json:"expiresAt"`
	RequestHash             string                        `json:"requestHash"`
	Proof                   string                        `json:"proof"`
	AdapterKey              string                        `json:"adapterKey"`
	AdapterVersion          string                        `json:"adapterVersion"`
}

type AuthorRuntimeRequest struct {
	SchemaVersion       string                     `json:"schemaVersion"`
	Task                json.RawMessage            `json:"task"`
	Context             json.RawMessage            `json:"context"`
	Authorization       AuthorRuntimeAuthorization `json:"authorization"`
	CanonicalJSON       []byte                     `json:"-"`
	EndpointBindingHash string                     `json:"-"`
}

// AuthorRuntimePermit can only be created by this facade after a new unique
// consumption INSERT and a known COMMIT. Neither an original nor the audit
// CreatedInThisTransaction fact can reconstruct it after a crash or uncertainty.
type AuthorRuntimePermit struct {
	request  AuthorRuntimeRequest
	consumed atomic.Bool
	owner    *AuthorRuntimeService
	lease    domain.AuthorExecutionLease
}

func (p *AuthorRuntimePermit) Consume() (AuthorRuntimeRequest, error) {
	if p == nil || !p.consumed.CompareAndSwap(false, true) {
		return AuthorRuntimeRequest{}, domain.ErrRoutingAuthorityLost
	}
	return cloneAuthorRuntimeRequest(p.request), nil
}
func cloneAuthorRuntimeRequest(r AuthorRuntimeRequest) AuthorRuntimeRequest {
	r.Task = bytes.Clone(r.Task)
	r.Context = bytes.Clone(r.Context)
	r.CanonicalJSON = bytes.Clone(r.CanonicalJSON)
	r.Authorization.Anchor = domain.CloneRoutingOperationAnchor(r.Authorization.Anchor)
	return r
}

func authorRuntimeHashSource(r AuthorRuntimeRequest) ([]byte, error) {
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
func authorRuntimeProofSource(a AuthorRuntimeAuthorization) ([]byte, error) {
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
func authorRuntimeProofValid(key []byte, r AuthorRuntimeRequest) bool {
	if len(key) < 32 {
		return false
	}
	source, e := authorRuntimeHashSource(r)
	if e != nil || domain.PerformancePolicyRawHash(source) != r.Authorization.RequestHash {
		return false
	}
	proof, e := base64.RawURLEncoding.DecodeString(r.Authorization.Proof)
	if e != nil {
		return false
	}
	source, e = authorRuntimeProofSource(r.Authorization)
	if e != nil {
		return false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(source)
	return hmac.Equal(mac.Sum(nil), proof)
}

func authorRuntimeSeal(v CanonicalValidator, key, task, context []byte, a AuthorRuntimeAuthorization) (AuthorRuntimeRequest, error) {
	empty := AuthorRuntimeRequest{}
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
	if a.AdapterKey != AuthorRuntimeAdapterKey || a.AdapterVersion != AuthorRuntimeAdapterVersion || a.TaskHash != domain.PerformancePolicyRawHash(task) || a.ContextHash != domain.PerformancePolicyRawHash(context) || a.ContextCanonicalBytes != uint64(len(context)) {
		return empty, domain.ErrRoutingInvalid
	}
	r := AuthorRuntimeRequest{SchemaVersion: "1", Task: task, Context: context, Authorization: a}
	source, e := authorRuntimeHashSource(r)
	if e != nil {
		return empty, domain.ErrRoutingInvalid
	}
	r.Authorization.RequestHash = domain.PerformancePolicyRawHash(source)
	source, e = authorRuntimeProofSource(r.Authorization)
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
	r.CanonicalJSON, e = codec.decode(raw, "AuthorRuntimeTextExecutionRequestV1", authorRuntimeMaxRequestBytes)
	if e != nil {
		return empty, e
	}
	return cloneAuthorRuntimeRequest(r), nil
}

var authorRuntimeBindingKeys = []string{"anchor", "taskId", "taskHash", "contextHash", "contextCanonicalBytes", "configurationHash", "dependencyManifestHash", "targetField", "routingAttemptId", "dispatchAuthorizationId", "providerCallId", "providerIdentity", "controlVersion", "executionFence", "authorityGeneration", "requestHash", "adapterKey", "adapterVersion"}

// AuthorRuntimeCandidate is untrusted supplier output. Its hash and transport
// observations are not a source-write permit, funding proof or cost finality.
type AuthorRuntimeCandidate struct {
	Status                 string
	CanonicalCandidateJSON []byte
	CandidateHash          string
	CanonicalTransportJSON []byte
	CanonicalResultJSON    []byte
}

func DecodeAuthorRuntimeCandidate(v CanonicalValidator, raw []byte, request AuthorRuntimeRequest) (AuthorRuntimeCandidate, error) {
	empty := AuthorRuntimeCandidate{}
	captured := cloneAuthorRuntimeRequest(request)
	canonicalResult, e := NewRoutingCodec(v).decode(raw, "AuthorRuntimeTextExecutionResultV1", authorRuntimeMaxResultBytes)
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
	if json.Unmarshal(authRaw, &auth) != nil || len(result.Binding) != len(authorRuntimeBindingKeys) {
		return empty, domain.ErrRoutingInvalid
	}
	expectedBinding := make(map[string]json.RawMessage, len(authorRuntimeBindingKeys))
	for _, key := range authorRuntimeBindingKeys {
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
	out := AuthorRuntimeCandidate{Status: result.Status, CanonicalTransportJSON: bytes.Clone(result.Transport), CanonicalResultJSON: bytes.Clone(canonicalResult)}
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
