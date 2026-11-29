package runtimebridge

import (
	"bytes"
	"context"
	"crypto/tls"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const runtimePath = "/internal/dreamecho/v1/runtime-executions"
const maximumBody = 1024 * 1024

type ClientConfig struct {
	Endpoint, ServiceBearer string
	DevelopmentLoopback     bool
	TLS                     *tls.Config
	Timeout                 time.Duration
}
type Client struct {
	endpoint, bearer string
	http             *http.Client
	validator        *wire.Validator
	development      bool
}
type Result = core.RuntimeExecution

func NewClient(c ClientConfig, v *wire.Validator) (*Client, error) {
	endpoint, e := url.Parse(c.Endpoint)
	if e != nil || v == nil || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || endpoint.Path != runtimePath || len(c.ServiceBearer) < 32 || strings.ContainsAny(c.ServiceBearer, "\r\n") || c.Timeout <= 0 || c.Timeout > 2*time.Minute {
		return nil, ErrBoundary
	}
	if c.DevelopmentLoopback {
		ip := net.ParseIP(endpoint.Hostname())
		if endpoint.Scheme != "http" || ip == nil || !ip.IsLoopback() {
			return nil, ErrBoundary
		}
	} else if endpoint.Scheme != "https" || c.TLS == nil || c.TLS.InsecureSkipVerify || c.TLS.RootCAs == nil || len(c.TLS.Certificates) == 0 {
		return nil, ErrBoundary
	}
	var tc *tls.Config
	if c.TLS != nil {
		tc = c.TLS.Clone()
		if tc.MinVersion < tls.VersionTLS12 {
			tc.MinVersion = tls.VersionTLS12
		}
	}
	transport := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext, TLSClientConfig: tc, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: c.Timeout, DisableKeepAlives: true, MaxConnsPerHost: 16}
	client := &http.Client{Transport: transport, Timeout: c.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Client{endpoint.String(), c.ServiceBearer, client, v, c.DevelopmentLoopback}, nil
}
func (c *Client) Close() {
	if c != nil && c.http != nil {
		c.http.CloseIdleConnections()
	}
}

// Execute consumes the in-memory permit before any I/O. It never retries,
// redirects, supplies GetBody, or adds an HTTP idempotency header. On an unknown
// response only the original durable identity may be inspected.
func (c *Client) Execute(ctx context.Context, permit *core.DispatchPermit) (Result, error) {
	return c.execute(ctx, permit, false)
}

func (c *Client) execute(ctx context.Context, permit *core.DispatchPermit, textObservations bool) (Result, error) {
	if c == nil || c.http == nil || c.validator == nil {
		return Result{}, ErrBoundary
	}
	if textObservations && !c.supportsTextResults() {
		return Result{}, ErrBoundary
	}
	payload, e := permit.Consume()
	if e != nil {
		return Result{}, e
	}
	return c.executePayload(ctx, payload, textObservations)
}

func (c *Client) executePayload(ctx context.Context, payload core.DispatchPayload, textObservations bool) (Result, error) {
	spec := payload.Spec
	result := Result{Outcome: core.DispatchOutcome{Identity: spec.Identity, DispatchID: spec.DispatchID, RequestHash: spec.RequestHash, Outcome: "UNKNOWN"}}
	if len(payload.Payload) > maximumBody || c.validator.Validate("#/$defs/RuntimeExecutionRequest", payload.Payload) != nil {
		return result, ErrBoundary
	}
	var body struct {
		Steps []struct {
			CapabilityGrants []struct{ Proof string }
			SentDispatch     struct {
				DispatchAuthorizationID, ProviderCallID, RequestHash, StepID, TurnID, RunID, ProviderIdentity string
				ExecutionFence, AuthorityGeneration                                                           uint64
			}
			ContextPack struct {
				ContextID      string
				ContextReceipt struct{ ContextHash string }
			}
		}
	}
	if json.Unmarshal(payload.Payload, &body) != nil || len(body.Steps) != 1 || len(body.Steps[0].CapabilityGrants) != 2 {
		return result, ErrBoundary
	}
	contextRaw, persona, err := personaContext(payload.Payload)
	if err != nil || persona && (!textObservations || !c.supportsPersonaResults()) {
		return result, ErrBoundary
	}
	step := body.Steps[0]
	dispatch := step.SentDispatch
	if dispatch.DispatchAuthorizationID != spec.DispatchID || dispatch.ProviderCallID != spec.ProviderCallID || dispatch.RequestHash != spec.RequestHash || dispatch.StepID != spec.StepID || dispatch.TurnID != spec.Identity.TurnID || dispatch.RunID != spec.Identity.RunID || dispatch.ExecutionFence != spec.Fence || dispatch.AuthorityGeneration != spec.AuthorityGeneration || step.ContextPack.ContextReceipt.ContextHash != spec.ContextHash {
		return result, ErrBoundary
	}
	if strings.HasPrefix(dispatch.ProviderIdentity, "deterministic-fixture:") && !c.development {
		return result, ErrBoundary
	}
	request, e := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload.Payload))
	if e != nil {
		return result, ErrBoundary
	}
	request.GetBody = nil
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.bearer)
	request.Header.Set("X-DreamEcho-Capability", step.CapabilityGrants[0].Proof)
	request.Header.Set("X-DreamEcho-Request-Id", derivedID("request", spec.DispatchID))
	if textObservations {
		version := textResultProtocol
		if persona {
			version = personaResultProtocol
		}
		request.Header.Set("X-DreamEcho-Runtime-Result", version)
	}
	response, e := c.http.Do(request)
	if e != nil {
		return result, ErrUnknown
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return result, ErrUnknown
	}
	media, _, e := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return result, ErrUnknown
	}
	if response.Header.Get("X-DreamEcho-Request-Id") != derivedID("request", spec.DispatchID) || c.validator.Validate("#/$defs/RequestId", marshal(response.Header.Get("X-DreamEcho-Request-Id"))) != nil {
		return result, ErrUnknown
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, maximumBody+1))
	if e != nil || len(raw) > maximumBody {
		return result, ErrUnknown
	}
	responseRaw := raw
	var privateResults []json.RawMessage
	if textObservations {
		version := textResultProtocol
		if persona {
			version = personaResultProtocol
		}
		if response.Header.Get("X-DreamEcho-Runtime-Result") != version || persona && len(response.Header.Values("X-DreamEcho-Runtime-Result")) != 1 {
			return result, ErrUnknown
		}
		if persona {
			var shape struct {
				TextResult struct {
					Result struct {
						Status string `json:"status"`
					} `json:"result"`
				} `json:"textResult"`
			}
			if json.Unmarshal(raw, &shape) != nil {
				return result, ErrUnknown
			}
			raw, privateResults, e = c.decodePersonaResult(raw, contextRaw, shape.TextResult.Result.Status)
			if e != nil {
				return result, ErrUnknown
			}
		}
		var observations []core.RuntimeTextObservation
		raw, observations, e = c.decodeTextResult(raw, spec, dispatch.ProviderIdentity)
		if e != nil {
			return result, ErrUnknown
		}
		result.TextObservations = observations
	} else if c.validator.Validate("#/$defs/RuntimeExecutionResult", raw) != nil {
		return result, ErrUnknown
	}
	var wireResult struct {
		Status                   string
		Proposals                []json.RawMessage
		AttemptedProviderCallIDs []string
		FixtureOnly              bool
	}
	if json.Unmarshal(raw, &wireResult) != nil || wireResult.FixtureOnly && !c.development {
		return result, ErrUnknown
	}
	if len(wireResult.AttemptedProviderCallIDs) > 1 || len(wireResult.AttemptedProviderCallIDs) == 1 && wireResult.AttemptedProviderCallIDs[0] != spec.ProviderCallID {
		return result, ErrUnknown
	}
	switch wireResult.Status {
	case "proposed":
		if len(wireResult.AttemptedProviderCallIDs) != 1 || len(wireResult.Proposals) != 1 {
			return result, ErrUnknown
		}
		var proposal struct {
			TurnID, RunID, StepID, ContextID, ContextHash string
			ExpectedFence, ExpectedAuthorityGeneration    uint64
		}
		if json.Unmarshal(wireResult.Proposals[0], &proposal) != nil || proposal.TurnID != spec.Identity.TurnID || proposal.RunID != spec.Identity.RunID || proposal.StepID != spec.StepID || proposal.ContextID != step.ContextPack.ContextID || proposal.ContextHash != spec.ContextHash || proposal.ExpectedFence != spec.Fence || proposal.ExpectedAuthorityGeneration != spec.AuthorityGeneration {
			return result, ErrUnknown
		}
		result.Outcome.Outcome = "SUCCEEDED"
	case "rejected", "provider_failed":
		result.Outcome.Outcome = "FAILED"
	case "provider_unknown":
		result.Outcome.Outcome = "UNKNOWN"
	default:
		return result, ErrUnknown
	}
	result.PrivatePersonaResults = privateResults
	result.Status = wireResult.Status
	result.FixtureOnly = wireResult.FixtureOnly
	result.Proposals = wireResult.Proposals
	result.AttemptedProviderCallIDs = wireResult.AttemptedProviderCallIDs
	result.Outcome.ResponseHash, _ = wire.CanonicalHash(responseRaw)
	if result.Outcome.Outcome == "UNKNOWN" {
		return result, ErrUnknown
	}
	return result, nil
}
