package httptransport

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	asset "dreamecho.local/core/internal/asset/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

const authoringAssetV2Prefix = "/api/dreamecho/v1/authoring-assets/v2/"

type AuthoringAssetV2HandlerConfig struct {
	Enabled    bool
	Authorizer Authorizer
	Assets     *asset.Service
	SchemaJSON []byte
}
type AuthoringAssetV2Handler struct {
	enabled    bool
	authorizer Authorizer
	assets     *asset.Service
	validator  *wire.Validator
}

func NewAuthoringAssetV2Handler(c AuthoringAssetV2HandlerConfig) (*AuthoringAssetV2Handler, error) {
	h := &AuthoringAssetV2Handler{enabled: c.Enabled, authorizer: c.Authorizer, assets: c.Assets}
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
func (h *AuthoringAssetV2Handler) decode(r *http.Request, definition string, limit int64, out any) error {
	_, e := h.decodeOriginal(r, definition, limit, out)
	return e
}
func (h *AuthoringAssetV2Handler) decodeOriginal(r *http.Request, definition string, limit int64, out any) ([]byte, error) {
	raw, e := mediaDecodeRaw(r, limit, out, h.validator, definition)
	if e != nil {
		return nil, e
	}
	if _, e = wire.CanonicalHash(raw); e != nil {
		return nil, asset.ErrInvalid
	}
	return raw, nil
}
func (h *AuthoringAssetV2Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DreamEcho-Request-Id", newRequestID())
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Vary", "Authorization, X-DreamEcho-Authoring-Lease")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if h == nil || !h.enabled {
		mediaProblem(w, 503, "disabled")
		return
	}
	if !strings.HasPrefix(r.URL.Path, authoringAssetV2Prefix) || r.URL.RawPath != "" || r.URL.RawQuery != "" {
		mediaError(w, asset.ErrInvalid)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, authoringAssetV2Prefix)
	role := "AUTHOR"
	if strings.HasPrefix(path, "reviews/") {
		role = "OPERATOR"
	}
	sub, e := authenticateHTTPBearer(h.authorizer, r, role)
	if e != nil {
		mediaError(w, e)
		return
	}
	ctx := operations.WithSubject(r.Context(), sub, role)
	r = r.WithContext(ctx)
	switch {
	case path == "uploads" && r.Method == http.MethodPost:
		if r.Header.Get("Content-Encoding") != "" {
			mediaError(w, asset.ErrInvalid)
			return
		}
		typ, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || typ != "multipart/form-data" || params["boundary"] == "" {
			mediaError(w, asset.ErrInvalid)
			return
		}
		key, ok := singleHeader(r.Header, "Idempotency-Key")
		if !ok || len(key) < 16 || len(key) > 128 {
			mediaError(w, asset.ErrInvalid)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024*1024+131072)
		parts := multipart.NewReader(r.Body, params["boundary"])
		meta, e := parts.NextPart()
		if e != nil || meta.FormName() != "metadata" || meta.FileName() != "" {
			mediaError(w, asset.ErrInvalid)
			return
		}
		b, e := io.ReadAll(io.LimitReader(meta, 65537))
		_ = meta.Close()
		if e != nil || len(b) > 65536 {
			mediaError(w, asset.ErrInvalid)
			return
		}
		if _, e = wire.CanonicalHash(b); e != nil {
			mediaError(w, asset.ErrInvalid)
			return
		}
		var q asset.AuthoringUpload
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if d.Decode(&q) != nil || h.validator.Validate("#/$defs/AuthoringAssetUploadRequestV2", b) != nil {
			mediaError(w, asset.ErrInvalid)
			return
		}
		q.IdempotencyKey = key
		q.OriginalJSON = append(json.RawMessage(nil), b...)
		media, e := parts.NextPart()
		if e != nil || media.FormName() != "media" {
			mediaError(w, asset.ErrInvalid)
			return
		}
		out, e := h.assets.UploadAuthoring(ctx, sub, q, media)
		_ = media.Close()
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 201, out)
	case path == "uploads/original" && r.Method == http.MethodPost:
		var q struct {
			CommandID      string `json:"commandId"`
			IdempotencyKey string `json:"idempotencyKey"`
			Fingerprint    string `json:"requestFingerprint"`
		}
		if e = h.decode(r, "AuthoringAssetOriginalQueryV2", 4096, &q); e != nil {
			mediaError(w, e)
			return
		}
		out, e := h.assets.InspectAuthoringUpload(ctx, sub, q.CommandID, q.IdempotencyKey, q.Fingerprint)
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, out)
	case path == "catalog" && r.Method == http.MethodPost:
		var q asset.AuthoringQuery
		if e = h.decode(r, "AuthoringAssetListQueryV2", 4096, &q); e != nil {
			mediaError(w, e)
			return
		}
		out, e := h.assets.ListAuthoringAssets(ctx, sub, q)
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, out)
	case path == "preview-leases" && r.Method == http.MethodPost:
		var q struct {
			AssetID      string `json:"assetId"`
			AssetVersion uint64 `json:"assetVersion"`
		}
		if e = h.decode(r, "AuthoringAssetPreviewRequestV2", 2048, &q); e != nil {
			mediaError(w, e)
			return
		}
		out, e := h.assets.IssueAuthoringPreview(ctx, sub, q.AssetID, q.AssetVersion)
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
		n, e := strconv.ParseUint(p[3], 10, 53)
		if e != nil || n == 0 || strconv.FormatUint(n, 10) != p[3] {
			mediaError(w, asset.ErrInvalid)
			return
		}
		token, ok := singleHeader(r.Header, "X-DreamEcho-Authoring-Lease")
		rang, rangeOK := singleHeader(r.Header, "Range")
		if !ok || token == "" || !rangeOK || r.Header.Get("If-Range") != "" || r.Header.Get("If-None-Match") != "" {
			mediaError(w, asset.ErrInvalid)
			return
		}
		out, e := h.assets.ReadAuthoringPreview(ctx, sub, p[1], n, token, rang, r.Method == http.MethodHead)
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
		}
	case path == "bindings" && r.Method == http.MethodPost:
		var q asset.AuthoringBinding
		q.OriginalJSON, e = h.decodeOriginal(r, "AuthoringAssetBindingV2", 8192, &q)
		if e == nil {
			e = h.assets.BindAuthoringAsset(ctx, sub, q)
		}
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, map[string]string{"kind": "recorded"})
	case path == "shares" && r.Method == http.MethodPost:
		var q asset.AuthoringShare
		q.OriginalJSON, e = h.decodeOriginal(r, "AuthoringAssetShareRequestV2", 2048, &q)
		if e == nil {
			e = h.assets.ShareAuthoringAsset(ctx, sub, q)
		}
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, map[string]string{"kind": "recorded"})
	case path == "review-tickets" && r.Method == http.MethodPost:
		var q asset.AuthoringReviewTicket
		q.OriginalJSON, e = h.decodeOriginal(r, "AuthoringAssetReviewTicketV2", 4096, &q)
		if e == nil {
			e = h.assets.SubmitAuthoringReview(ctx, sub, q)
		}
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, map[string]string{"kind": "recorded"})
	case (path == "mutations/original" || path == "reviews/mutations/original") && r.Method == http.MethodPost:
		var q asset.AuthoringMutationQuery
		if e = h.decode(r, "AuthoringAssetMutationOriginalQueryV2", 4096, &q); e != nil {
			mediaError(w, e)
			return
		}
		if (q.MutationKind == "review_decision") != (role == "OPERATOR") {
			mediaError(w, asset.ErrInvalid)
			return
		}
		out, e := h.assets.ReadAuthoringMutationOriginal(ctx, sub, q)
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, out)
	case strings.HasPrefix(path, "reviews/") && r.Method == http.MethodPost:
		p := strings.Split(path, "/")
		if len(p) != 3 {
			mediaProblem(w, 404, "unavailable")
			return
		}
		if p[2] == "read" {
			var empty struct{}
			if e = mediaDecodeContract(r, 16, &empty, h.validator, "AuthoringAssetEmptyBodyV2"); e != nil {
				mediaError(w, e)
				return
			}
			out, e := h.assets.ReadAuthoringReview(ctx, sub, p[1])
			if e != nil {
				mediaError(w, e)
				return
			}
			mediaJSON(w, 200, out)
			return
		}
		if p[2] == "decisions" {
			var q asset.AuthoringReview
			q.OriginalJSON, e = h.decodeOriginal(r, "AuthoringAssetReviewDecisionV2", 4096, &q)
			if e == nil && q.TicketID != p[1] {
				e = asset.ErrInvalid
			}
			if e == nil {
				e = h.assets.DecideAuthoringReview(ctx, sub, q)
			}
			if e != nil {
				mediaError(w, e)
				return
			}
			mediaJSON(w, 200, map[string]string{"kind": "recorded"})
			return
		}
		mediaProblem(w, 404, "unavailable")
	default:
		mediaProblem(w, 404, "unavailable")
	}
}
