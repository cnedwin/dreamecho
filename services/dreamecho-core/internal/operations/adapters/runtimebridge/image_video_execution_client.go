package runtimebridge

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
)

const imageVideoRuntimePath = "/internal/dreamecho/v2/image-video-executions"

type ImageVideoRuntimeClient struct {
	transport *Client
	endpoint  string
}

func NewImageVideoRuntimeClient(c ClientConfig, v *wire.Validator) (*ImageVideoRuntimeClient, error) {
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Path != imageVideoRuntimePath || u.RawQuery != "" || u.Fragment != "" {
		return nil, ErrBoundary
	}
	actual := u.String()
	u.Path = runtimePath
	c.Endpoint = u.String()
	shared, e := NewClient(c, v)
	if e != nil {
		return nil, e
	}
	return &ImageVideoRuntimeClient{transport: shared, endpoint: actual}, nil
}
func (c *ImageVideoRuntimeClient) Close() {
	if c != nil && c.transport != nil {
		c.transport.Close()
	}
}

// Execute is once-only. Both POST generation and exact-job GET polling happen
// behind the independent signed Runtime protocol, with no transport retries.
func (c *ImageVideoRuntimeClient) ExecuteImageVideo(ctx context.Context, p *core.ImageVideoRuntimePermit) ([]byte, error) {
	if c == nil || c.transport == nil || p == nil {
		return nil, ErrBoundary
	}
	r, e := p.Consume()
	if e != nil {
		return nil, e
	}
	if len(r.CanonicalJSON) < 2 || len(r.CanonicalJSON) > domain.ImageVideoMaxRequestBytes || c.transport.validator.Validate("#/$defs/ImageVideoRuntimeRequestV2", r.CanonicalJSON) != nil {
		return nil, ErrBoundary
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(r.CanonicalJSON))
	if e != nil {
		return nil, ErrBoundary
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.transport.bearer)
	req.Header.Set("X-DreamEcho-Runtime-Result", "image-video-v2")
	req.Header.Set("X-DreamEcho-Request-Id", derivedID("request", r.Authorization.DispatchID))
	response, e := c.transport.http.Do(req)
	if e != nil {
		return nil, ErrUnknown
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("X-DreamEcho-Runtime-Result") != "image-video-v2" || response.Header.Get("Content-Encoding") != "" || response.ContentLength > domain.ImageVideoMaxResultBytes {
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
	raw, e := io.ReadAll(io.LimitReader(response.Body, domain.ImageVideoMaxResultBytes+1))
	if e != nil || len(raw) > domain.ImageVideoMaxResultBytes {
		return nil, ErrUnknown
	}
	return raw, nil
}
