package runtimebridge

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

const playerMediaRuntimePath = "/internal/dreamecho/v1/player-tts-executions"

type PlayerMediaRuntimeClient struct {
	transport *Client
	endpoint  string
}

func NewPlayerMediaRuntimeClient(c ClientConfig, v *wire.Validator) (*PlayerMediaRuntimeClient, error) {
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Path != playerMediaRuntimePath {
		return nil, ErrBoundary
	}
	actual := u.String()
	// Reuse the existing explicit loopback/mTLS, proxy-free, redirect-free and
	// bounded HTTP transport. Only the fixed independently versioned path differs.
	u.Path = runtimePath
	c.Endpoint = u.String()
	shared, e := NewClient(c, v)
	if e != nil {
		return nil, e
	}
	return &PlayerMediaRuntimeClient{transport: shared, endpoint: actual}, nil
}
func (c *PlayerMediaRuntimeClient) Close() {
	if c != nil && c.transport != nil {
		c.transport.Close()
	}
}
func (c *PlayerMediaRuntimeClient) ExecuteMedia(ctx context.Context, p *core.PlayerMediaSendPermit) ([]byte, error) {
	if c == nil || c.transport == nil || p == nil {
		return nil, ErrBoundary
	}
	r, e := p.Consume()
	if e != nil {
		return nil, e
	}
	if len(r.CanonicalJSON) < 2 || len(r.CanonicalJSON) > 262144 || c.transport.validator.Validate("#/$defs/PlayerMediaRuntimeRequestV1", r.CanonicalJSON) != nil {
		return nil, ErrBoundary
	}
	request, e := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(r.CanonicalJSON))
	if e != nil {
		return nil, ErrBoundary
	}
	request.GetBody = nil
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.transport.bearer)
	request.Header.Set("X-DreamEcho-Runtime-Result", "player-tts-v1")
	request.Header.Set("X-DreamEcho-Request-Id", derivedID("request", r.Authorization.DispatchID))
	// No retry, fallback, public idempotency header, credentials or cookie exists.
	response, e := c.transport.http.Do(request)
	if e != nil {
		return nil, ErrUnknown
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("X-DreamEcho-Runtime-Result") != "player-tts-v1" || response.Header.Get("Content-Encoding") != "" {
		return nil, ErrUnknown
	}
	typ, params, e := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if e != nil || typ != "application/json" {
		return nil, ErrUnknown
	}
	for k, v := range params {
		if k != "charset" || v != "utf-8" {
			return nil, ErrUnknown
		}
	}
	if response.ContentLength > 24*1024*1024 {
		return nil, ErrUnknown
	}
	b, e := io.ReadAll(io.LimitReader(response.Body, 24*1024*1024+1))
	if e != nil || len(b) > 24*1024*1024 {
		return nil, ErrUnknown
	}
	return b, nil
}
