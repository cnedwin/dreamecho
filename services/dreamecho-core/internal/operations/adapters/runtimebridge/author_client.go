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

const AuthorRuntimePath = "/internal/dreamecho/v1/author-text-executions"
const authorResultProtocol = "author-text-v1"
const authorResultRawLimit = 1179648

type AuthorClient struct {
	client       *Client
	endpointHash string
}
type AuthorResult struct {
	Candidate core.AuthorRuntimeCandidate
	Transport core.RuntimeTextTransportObservation
}

func AuthorRuntimeEndpointBindingHash(endpoint string, development bool) (string, error) {
	raw, e := json.Marshal(struct {
		Kind                string `json:"kind"`
		Endpoint            string `json:"endpoint"`
		DevelopmentLoopback bool   `json:"developmentLoopback"`
	}{"dreamecho.author.runtime.endpoint.v1", endpoint, development})
	if e != nil {
		return "", ErrBoundary
	}
	return wire.CanonicalHash(raw)
}
func NewAuthorClient(c ClientConfig, v *wire.Validator) (*AuthorClient, error) {
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Path != AuthorRuntimePath {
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
	bound, e := AuthorRuntimeEndpointBindingHash(endpoint, c.DevelopmentLoopback)
	if e != nil {
		inner.Close()
		return nil, e
	}
	return &AuthorClient{client: inner, endpointHash: bound}, nil
}
func (c *AuthorClient) Close() {
	if c != nil && c.client != nil {
		c.client.Close()
	}
}

// Narrow completion-sender seam. The facade invokes this itself; callers cannot
// submit arbitrary raw candidate JSON as a substitute for the actual exchange.
func (c *AuthorClient) SendAuthorRuntime(ctx context.Context, p *core.AuthorRuntimePermit) ([]byte, error) {
	r, e := c.Execute(ctx, p)
	return bytes.Clone(r.Candidate.CanonicalResultJSON), e
}

// Execute consumes exactly one private permit before I/O. A lost/malformed
// response is UNKNOWN; the client never retries, redirects or mints another
// permit from an original. Returned observations remain nonfinancial candidates.
func (c *AuthorClient) Execute(ctx context.Context, permit *core.AuthorRuntimePermit) (AuthorResult, error) {
	empty := AuthorResult{}
	if c == nil || c.client == nil || c.client.validator == nil {
		return empty, ErrBoundary
	}
	r, e := permit.Consume()
	if e != nil {
		return empty, e
	}
	if r.EndpointBindingHash != c.endpointHash || len(r.CanonicalJSON) > authorResultRawLimit || c.client.validator.Validate("#/$defs/AuthorRuntimeTextExecutionRequestV1", r.CanonicalJSON) != nil {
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
	request.Header.Set("X-DreamEcho-Runtime-Result", authorResultProtocol)
	response, e := c.client.http.Do(request)
	if e != nil {
		return empty, ErrUnknown
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("X-DreamEcho-Runtime-Result") != authorResultProtocol || response.Header.Get("X-DreamEcho-Request-Id") != derivedID("request", r.Authorization.DispatchAuthorizationID) {
		return empty, ErrUnknown
	}
	media, _, e := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return empty, ErrUnknown
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, authorResultRawLimit+1))
	if e != nil || len(raw) > authorResultRawLimit {
		return empty, ErrUnknown
	}
	candidate, e := core.DecodeAuthorRuntimeCandidate(c.client.validator, raw, r)
	if e != nil {
		return empty, ErrUnknown
	}
	transport, e := decodeTextTransport(candidate.CanonicalTransportJSON)
	if e != nil {
		return empty, ErrUnknown
	}
	out := AuthorResult{Candidate: candidate, Transport: transport}
	if candidate.Status == "unknown" {
		return out, ErrUnknown
	}
	return out, nil
}
