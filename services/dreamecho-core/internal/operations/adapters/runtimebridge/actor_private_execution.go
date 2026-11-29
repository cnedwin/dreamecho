package runtimebridge

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"
)

type ActorRuntimeInput struct {
	StagePlan                                                        core.ActorPrivateStagePlan
	ActorCharacterID, SceneID                                        string
	WorldRevision                                                    uint64
	ProviderIdentity, ProviderIdempotencyKey, ConfigurationHash      string
	PlanHash, ReleaseHash, RoleConsentHash                           string
	ContextPack, PublicCertificate, ExecutionManifest, WorkingIntent json.RawMessage
	Options                                                          []core.ActorPrivateOption
	DeadlineAt                                                       time.Time
}

// Build/Seal are pure local serialization. Only a dedicated Core admission that
// has durably consumed its actual actor stage may issue the opaque send permit.
// The legacy 4+1 dispatcher/merged private lineage must not mount this builder.
type ActorRuntimeAssembler struct {
	v     *wire.Validator
	key   []byte
	input ActorRuntimeInput
}

func NewActorRuntimeAssembler(v *wire.Validator, key []byte, input ActorRuntimeInput) (*ActorRuntimeAssembler, error) {
	if v == nil || len(key) < 32 || v.Validate("#/$defs/ContextPack", input.ContextPack) != nil || input.DeadlineAt.IsZero() {
		return nil, ErrBoundary
	}
	if input.StagePlan.Stage != "private_planner" && input.StagePlan.Stage != "public_realizer" {
		return nil, ErrBoundary
	}
	for _, h := range []string{input.ConfigurationHash, input.StagePlan.RouteHash, input.StagePlan.OutputRightsHash} {
		if v.Validate("#/$defs/Hash", marshal(h)) != nil {
			return nil, ErrBoundary
		}
	}
	input.ContextPack = bytes.Clone(input.ContextPack)
	input.PublicCertificate = bytes.Clone(input.PublicCertificate)
	input.ExecutionManifest = bytes.Clone(input.ExecutionManifest)
	input.WorkingIntent = bytes.Clone(input.WorkingIntent)
	input.Options = append([]core.ActorPrivateOption(nil), input.Options...)
	if input.StagePlan.Stage == "public_realizer" && (len(input.Options) != 0 || input.PlanHash != "" || input.ReleaseHash != "" || input.RoleConsentHash != "") {
		return nil, ErrBoundary
	}
	return &ActorRuntimeAssembler{v, bytes.Clone(key), input}, nil
}
func (a *ActorRuntimeAssembler) Build(c core.DispatchCommand, _ core.DispatchBudget, now time.Time) (string, []byte, error) {
	if a == nil || now.IsZero() || !now.Before(a.input.DeadlineAt) || c.DispatchID != a.input.StagePlan.DispatchID || c.ProviderCallID != a.input.StagePlan.ProviderCallID || c.RouteHash != a.input.StagePlan.RouteHash || c.Fence == 0 || c.AuthorityGeneration == 0 || c.ExpectedRevision != a.input.WorldRevision {
		return "", nil, ErrBoundary
	}
	pack, e := rawObject(a.input.ContextPack)
	if e != nil {
		return "", nil, e
	}
	read, _ := pack["readScope"].(map[string]any)
	receipt, _ := pack["contextReceipt"].(map[string]any)
	if pack["role"] != "actor" || pack["turnId"] != c.Identity.TurnID || pack["runId"] != c.Identity.RunID || read["observerCharacterId"] != a.input.ActorCharacterID || receipt["contextHash"] != c.ContextHash {
		return "", nil, ErrBoundary
	}
	expiry := now.Add(2 * time.Minute)
	if a.input.DeadlineAt.Before(expiry) {
		expiry = a.input.DeadlineAt
	}
	auth := map[string]any{"schemaVersion": "1", "stage": a.input.StagePlan.Stage, "scope": map[string]string{"tenantId": c.ProjectionScope.TenantID, "instanceId": c.ProjectionScope.InstanceID, "branchId": c.ProjectionScope.BranchID}, "turnId": c.Identity.TurnID, "runId": c.Identity.RunID, "actorCharacterId": a.input.ActorCharacterID, "sceneId": a.input.SceneID, "worldRevision": a.input.WorldRevision, "dispatchId": c.DispatchID, "providerCallId": c.ProviderCallID, "providerIdempotencyKey": a.input.ProviderIdempotencyKey, "providerIdentity": a.input.ProviderIdentity, "configurationHash": a.input.ConfigurationHash, "routeHash": c.RouteHash, "contextHash": c.ContextHash, "executionFence": c.Fence, "authorityGeneration": c.AuthorityGeneration, "maxOutputTokens": a.input.StagePlan.MaxOutputTokens, "supplierUpperBoundMinor": a.input.StagePlan.SupplierUpperBoundMinor, "issuedAt": now.UTC().Format(time.RFC3339Nano), "expiresAt": expiry.UTC().Format(time.RFC3339Nano)}
	auth["authorizationId"] = a.input.StagePlan.AuthorizationID
	auth["outputRightsHash"] = a.input.StagePlan.OutputRightsHash
	body := map[string]any{"schemaVersion": "1", "authorization": auth, "contextPack": pack}
	if a.input.StagePlan.Stage == "private_planner" {
		auth["protocol"] = "dreamecho.actor_private_planner.v1"
		auth["planHash"] = a.input.PlanHash
		auth["releaseHash"] = a.input.ReleaseHash
		auth["roleConsentHash"] = a.input.RoleConsentHash
		auth["contextCanonicalHash"] = hash(pack)
		auth["manifestHash"] = c.ManifestHash
		auth["optionsHash"] = hash(a.input.Options)
		body["options"] = a.input.Options
		body["workingIntent"] = a.input.WorkingIntent
	} else {
		auth["protocol"] = "dreamecho.actor_public_realizer.v1"
		auth["publicContextCanonicalHash"] = hash(pack)
		auth["publicCertificateHash"] = hash(a.input.PublicCertificate)
		auth["publicManifestHash"] = c.ManifestHash
		body["publicCertificate"] = a.input.PublicCertificate
		body["executionManifest"] = a.input.ExecutionManifest
		body["workingIntent"] = a.input.WorkingIntent
	}
	requestHash := hash(body)
	auth["requestHash"] = requestHash
	raw, e := canonicalBytes(body)
	return requestHash, raw, e
}
func (a *ActorRuntimeAssembler) Seal(draft []byte, consumedAt time.Time) ([]byte, error) {
	if a == nil || consumedAt.IsZero() {
		return nil, ErrBoundary
	}
	body, e := rawObject(draft)
	if e != nil {
		return nil, e
	}
	auth, ok := body["authorization"].(map[string]any)
	if !ok {
		return nil, ErrBoundary
	}
	issued, e := time.Parse(time.RFC3339Nano, actorString(auth["issuedAt"]))
	if e != nil {
		return nil, ErrBoundary
	}
	expires, e := time.Parse(time.RFC3339Nano, actorString(auth["expiresAt"]))
	if e != nil || consumedAt.Before(issued) || !consumedAt.Before(expires) {
		return nil, ErrBoundary
	}
	requestHash := actorString(auth["requestHash"])
	delete(auth, "requestHash")
	if hash(body) != requestHash {
		return nil, ErrBoundary
	}
	auth["requestHash"] = requestHash
	canonical, e := canonicalBytes(auth)
	if e != nil {
		return nil, e
	}
	mac := hmac.New(sha256.New, a.key)
	_, _ = mac.Write(canonical)
	auth["proof"] = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	raw, e := canonicalBytes(body)
	if e != nil {
		return nil, e
	}
	schema := "ActorPrivateRuntimeRequestV1"
	if a.input.StagePlan.Stage == "public_realizer" {
		schema = "ActorPublicRuntimeRequestV1"
	}
	if a.v.Validate("#/$defs/"+schema, raw) != nil {
		return nil, ErrBoundary
	}
	return raw, nil
}
func actorString(v any) string { s, _ := v.(string); return s }

type ActorRuntimeResult = core.ActorPrivateRuntimeOutcome
type ActorRuntimeClient struct {
	client *Client
	stage  string
}

func NewActorRuntimeClient(config ClientConfig, v *wire.Validator, stage string) (*ActorRuntimeClient, error) {
	path := "/internal/dreamecho/v1/actor-private-plans"
	if stage == "public_realizer" {
		path = "/internal/dreamecho/v1/actor-public-realizations"
	} else if stage != "private_planner" {
		return nil, ErrBoundary
	}
	endpoint, e := url.Parse(config.Endpoint)
	if e != nil || endpoint.Path != path {
		return nil, ErrBoundary
	}
	actual := config.Endpoint
	endpoint.Path = runtimePath
	config.Endpoint = endpoint.String()
	client, e := NewClient(config, v)
	if e != nil {
		return nil, e
	}
	client.endpoint = actual
	return &ActorRuntimeClient{client, stage}, nil
}
func (c *ActorRuntimeClient) Close() {
	if c != nil && c.client != nil {
		c.client.Close()
	}
}
func (c *ActorRuntimeClient) Execute(ctx context.Context, permit *core.DispatchPermit) (ActorRuntimeResult, error) {
	zero := ActorRuntimeResult{SchemaVersion: "1", Status: "unknown", Transport: json.RawMessage(`{"state":"unknown","outputState":"unknown","providerRequestHash":null,"observedResponseBytesHash":null,"observedResponseBytes":0,"reason":"transport_error"}`)}
	if c == nil || c.client == nil {
		return zero, ErrBoundary
	}
	payload, e := permit.Consume()
	if e != nil {
		return zero, e
	}
	zero.DispatchID = payload.Spec.DispatchID
	zero.ProviderCallID = payload.Spec.ProviderCallID
	zero.RequestHash = payload.Spec.RequestHash
	definition, resultDefinition, version := "ActorPrivateRuntimeRequestV1", "ActorPrivateRuntimeResultV1", "actor-private-plan-v1"
	if c.stage == "public_realizer" {
		definition, resultDefinition, version = "ActorPublicRuntimeRequestV1", "ActorPublicRuntimeResultV1", "actor-public-realizer-v1"
	}
	if len(payload.Payload) > 1179648 || c.client.validator.Validate("#/$defs/"+definition, payload.Payload) != nil {
		return zero, ErrBoundary
	}
	var request struct {
		Authorization struct {
			Stage, DispatchID, ProviderCallID, RequestHash, ContextHash, RouteHash string
			ExecutionFence, AuthorityGeneration                                    uint64
		}
	}
	if json.Unmarshal(payload.Payload, &request) != nil {
		return zero, ErrBoundary
	}
	a := request.Authorization
	s := payload.Spec
	if a.Stage != c.stage || a.DispatchID != s.DispatchID || a.ProviderCallID != s.ProviderCallID || a.RequestHash != s.RequestHash || a.ContextHash != s.ContextHash || a.RouteHash != s.RouteHash || a.ExecutionFence != s.Fence || a.AuthorityGeneration != s.AuthorityGeneration {
		return zero, ErrBoundary
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.client.endpoint, bytes.NewReader(payload.Payload))
	if e != nil {
		return zero, e
	}
	req.GetBody = nil
	req.Header.Set("Authorization", "Bearer "+c.client.bearer)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-DreamEcho-Runtime-Result", version)
	response, e := c.client.http.Do(req)
	if e != nil {
		return zero, ErrUnknown
	}
	defer response.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(response.Body, 1179649))
	if e != nil || len(raw) > 1179648 || response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "application/json" || response.Header.Get("X-DreamEcho-Runtime-Result") != version || c.client.validator.Validate("#/$defs/"+resultDefinition, raw) != nil {
		return zero, ErrUnknown
	}
	var out ActorRuntimeResult
	if json.Unmarshal(raw, &out) != nil || out.DispatchID != s.DispatchID || out.ProviderCallID != s.ProviderCallID || out.RequestHash != s.RequestHash {
		return zero, ErrUnknown
	}
	return out, nil
}
