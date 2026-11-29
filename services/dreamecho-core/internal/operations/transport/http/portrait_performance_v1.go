package httptransport

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	asset "dreamecho.local/core/internal/asset/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

const PortraitPerformanceV1Prefix = "/api/dreamecho/v1/portrait-performance/v1/"

type PortraitPerformanceV1HandlerConfig struct {
	Enabled    bool
	Authorizer Authorizer
	Assets     *asset.Service
	SchemaJSON []byte
}
type PortraitPerformanceV1Handler struct {
	enabled    bool
	authorizer Authorizer
	assets     *asset.Service
	validator  *wire.Validator
}

func NewPortraitPerformanceV1Handler(c PortraitPerformanceV1HandlerConfig) (*PortraitPerformanceV1Handler, error) {
	h := &PortraitPerformanceV1Handler{enabled: c.Enabled, authorizer: c.Authorizer, assets: c.Assets}
	if !c.Enabled {
		return h, nil
	}
	if c.Authorizer == nil || c.Assets == nil {
		return nil, asset.ErrInvalid
	}
	v, e := wire.NewValidator(c.SchemaJSON)
	if e != nil {
		return nil, e
	}
	h.validator = v
	return h, nil
}
func (h *PortraitPerformanceV1Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DreamEcho-Request-Id", newRequestID())
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Vary", "Authorization, X-DreamEcho-Portrait-Lease")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if h == nil || !h.enabled {
		mediaProblem(w, 503, "disabled")
		return
	}
	if !strings.HasPrefix(r.URL.Path, PortraitPerformanceV1Prefix) || r.URL.RawPath != "" || r.URL.RawQuery != "" {
		mediaError(w, asset.ErrInvalid)
		return
	}
	sub, e := authenticateHTTPBearer(h.authorizer, r, "PLAYER")
	if e != nil {
		mediaProblem(w, 401, "unauthorized")
		return
	}
	ctx := operations.WithSubject(r.Context(), sub, "PLAYER")
	path := strings.TrimPrefix(r.URL.Path, PortraitPerformanceV1Prefix)
	switch {
	case path == "reads" && r.Method == http.MethodPost:
		var q asset.PortraitQuery
		if e = mediaDecodeContract(r, 32768, &q, h.validator, "PortraitReadQueryV1"); e != nil {
			mediaError(w, e)
			return
		}
		out, e := h.assets.ReadPortraitPerformance(ctx, sub, q)
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, out)
	case path == "read-leases" && r.Method == http.MethodPost:
		var q asset.PortraitLeaseRequest
		if e = mediaDecodeContract(r, 32768, &q, h.validator, "PortraitLeaseRequestV1"); e != nil {
			mediaError(w, e)
			return
		}
		out, e := h.assets.IssuePortraitLease(ctx, sub, q)
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, out)
	case strings.HasPrefix(path, "assets/") && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		p := strings.Split(path, "/")
		if len(p) != 5 || p[2] != "versions" || p[4] != "content" {
			mediaProblem(w, 404, "unavailable")
			return
		}
		version, e := strconv.ParseUint(p[3], 10, 53)
		if e != nil || version < 1 || strconv.FormatUint(version, 10) != p[3] {
			mediaError(w, asset.ErrInvalid)
			return
		}
		token, ok := singleHeader(r.Header, "X-DreamEcho-Portrait-Lease")
		rang, rangeOK := singleHeader(r.Header, "Range")
		if !ok || token == "" || !rangeOK || r.Header.Get("If-Range") != "" || r.Header.Get("If-None-Match") != "" {
			mediaError(w, asset.ErrInvalid)
			return
		}
		out, e := h.assets.ReadPortraitBytes(ctx, sub, p[1], version, token, rang, r.Method == http.MethodHead)
		if e != nil {
			if errors.Is(e, asset.ErrRange) && out.Total > 0 {
				w.Header().Set("Content-Range", "bytes */"+strconv.FormatInt(out.Total, 10))
			}
			mediaError(w, e)
			return
		}
		w.Header().Set("Content-Type", out.MIME)
		w.Header().Set("Content-Length", strconv.FormatInt(out.End-out.Start+1, 10))
		w.Header().Set("Content-Disposition", "inline")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"`+out.ContentHash+`"`)
		w.Header().Set("X-DreamEcho-Media-Expires-At", out.ExpiresAt.UTC().Format(time.RFC3339Nano))
		status := 200
		if rang != "" {
			status = 206
			w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(out.Start, 10)+"-"+strconv.FormatInt(out.End, 10)+"/"+strconv.FormatInt(out.Total, 10))
		}
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			_, _ = w.Write(out.Bytes)
			for i := range out.Bytes {
				out.Bytes[i] = 0
			}
		}
	default:
		mediaProblem(w, 404, "unavailable")
	}
}
