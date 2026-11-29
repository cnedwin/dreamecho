package runtimebridge

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

const AuthorCapabilityPath = "/internal/dreamecho/v2/author-capability-executions"
const authorCapabilityResultProtocol = "author-capability-v2"
const authorCapabilityResultRawLimit = 1179648

type AuthorCapabilityClient struct {
	client       *Client
	endpointHash string
}
type AuthorCapabilityResult struct {
	Candidate core.AuthorCapabilityCandidate
	Transport core.RuntimeTextTransportObservation
}

func AuthorCapabilityEndpointBindingHash(endpoint string, development bool) (string, error) {
	raw, e := json.Marshal(struct {
		Kind                string `json:"kind"`
		Endpoint            string `json:"endpoint"`
		DevelopmentLoopback bool   `json:"developmentLoopback"`
	}{"dreamecho.author.capability.endpoint.v2", endpoint, development})
	if e != nil {
		return "", ErrBoundary
	}
	return wire.CanonicalHash(raw)
}
func NewAuthorCapabilityClient(c ClientConfig, v *wire.Validator) (*AuthorCapabilityClient, error) {
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Path != AuthorCapabilityPath {
		return nil, ErrBoundary
	}
	endpoint := u.String()
	// Reuse the existing literal-loopback/mTLS/no-proxy/no-redirect transport
	// constructor. Only its fixed path check is adapted; no World execution is
	// invoked and the actual endpoint remains the independent AUTHOR path.
	u.Path = runtimePath
	c.Endpoint = u.String()
	inner, e := NewClient(c, v)
	if e != nil {
		return nil, e
	}
	inner.endpoint = endpoint
	bound, e := AuthorCapabilityEndpointBindingHash(endpoint, c.DevelopmentLoopback)
	if e != nil {
		inner.Close()
		return nil, e
	}
	return &AuthorCapabilityClient{client: inner, endpointHash: bound}, nil
}
func (c *AuthorCapabilityClient) Close() {
	if c != nil && c.client != nil {
		c.client.Close()
	}
}

// Narrow completion-sender seam. The facade invokes this itself; callers cannot
// submit arbitrary raw candidate JSON as a substitute for the actual exchange.
func (c *AuthorCapabilityClient) SendAuthorCapability(ctx context.Context, p *core.AuthorCapabilityPermit) ([]byte, error) {
	r, e := c.Execute(ctx, p)
	return bytes.Clone(r.Candidate.CanonicalResultJSON), e
}

// Execute consumes exactly one private permit before I/O. A lost/malformed
// response is UNKNOWN; the client never retries, redirects or mints another
// permit from an original. Returned observations remain nonfinancial candidates.
func (c *AuthorCapabilityClient) Execute(ctx context.Context, permit *core.AuthorCapabilityPermit) (AuthorCapabilityResult, error) {
	empty := AuthorCapabilityResult{}
	if c == nil || c.client == nil || c.client.validator == nil {
		return empty, ErrBoundary
	}
	r, e := permit.Consume()
	if e != nil {
		return empty, e
	}
	if r.EndpointBindingHash != c.endpointHash || len(r.CanonicalJSON) > authorCapabilityResultRawLimit || c.client.validator.Validate("#/$defs/AuthorCapabilityTextExecutionRequestV2", r.CanonicalJSON) != nil {
		return empty, ErrBoundary
	}
	deadline, e := time.Parse(time.RFC3339Nano, r.Authorization.ExpiresAt)
	if e != nil || !time.Now().UTC().Before(deadline) {
		return empty, ErrBoundary
	}
	sendctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	request, e := http.NewRequestWithContext(sendctx, http.MethodPost, c.client.endpoint, bytes.NewReader(r.CanonicalJSON))
	if e != nil {
		return empty, ErrBoundary
	}
	request.GetBody = nil
	request.Header.Set("Authorization", "Bearer "+c.client.bearer)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-DreamEcho-Request-Id", derivedID("request", r.Authorization.DispatchAuthorizationID))
	request.Header.Set("X-DreamEcho-Runtime-Result", authorCapabilityResultProtocol)
	response, e := c.client.http.Do(request)
	if e != nil {
		return empty, ErrUnknown
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("X-DreamEcho-Runtime-Result") != authorCapabilityResultProtocol || response.Header.Get("X-DreamEcho-Request-Id") != derivedID("request", r.Authorization.DispatchAuthorizationID) {
		return empty, ErrUnknown
	}
	media, _, e := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return empty, ErrUnknown
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, authorCapabilityResultRawLimit+1))
	if e != nil || len(raw) > authorCapabilityResultRawLimit {
		return empty, ErrUnknown
	}
	candidate, e := core.DecodeAuthorCapabilityCandidate(c.client.validator, raw, r)
	if e != nil {
		return empty, ErrUnknown
	}
	transport, e := decodeTextTransport(candidate.CanonicalTransportJSON)
	if e != nil {
		return empty, ErrUnknown
	}
	out := AuthorCapabilityResult{Candidate: candidate, Transport: transport}
	if candidate.Status == "unknown" {
		return out, ErrUnknown
	}
	return out, nil
}
