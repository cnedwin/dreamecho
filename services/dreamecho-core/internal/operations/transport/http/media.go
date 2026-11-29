package httptransport

import (
	"bytes"
	"context"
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
	identity "dreamecho.local/core/internal/identity/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

// MediaPresentationAuthority adapts only the existing read of a committed plan.
// It cannot dispatch a provider, create a turn, reserve credits or settle usage.
type MediaPresentationAuthority struct{ Application operations.PublicApplication }

func (a MediaPresentationAuthority) AuthorizePresentation(ctx context.Context, subject identity.Subject, q asset.LeaseRequest) (asset.AuthorizedPlan, error) {
	if a.Application == nil {
		return asset.AuthorizedPlan{}, asset.ErrUnavailable
	}
	body, e := json.Marshal(map[string]any{"runId": q.RunID, "clientCapabilities": q.ClientCapabilities})
	if e != nil {
		return asset.AuthorizedPlan{}, e
	}
	response, e := a.Application.Execute(operations.WithSubject(ctx, subject, "PLAYER"), operations.PublicRequest{OperationID: "dreamechoReadPresentation", Subject: subject, Body: body})
	if e != nil || response.Status != 200 {
		return asset.AuthorizedPlan{}, asset.ErrRevoked
	}
	var r struct {
		Kind      string          `json:"kind"`
		Plan      json.RawMessage `json:"plan"`
		Admission struct {
			ExpiresAt time.Time `json:"expiresAt"`
		} `json:"admission"`
	}
	if json.Unmarshal(response.Body, &r) != nil || r.Kind != "ready" || len(r.Plan) == 0 || r.Admission.ExpiresAt.IsZero() {
		return asset.AuthorizedPlan{}, asset.ErrRevoked
	}
	return asset.AuthorizedPlan{JSON: bytes.Clone(r.Plan), ExpiresAt: r.Admission.ExpiresAt}, nil
}

type MediaHandlerConfig struct {
	Enabled    bool
	Authorizer Authorizer
	Media      *asset.Service
	SchemaJSON []byte
}
type MediaHandler struct {
	enabled    bool
	authorizer Authorizer
	media      *asset.Service
	validator  *wire.Validator
}

func NewMediaHandler(c MediaHandlerConfig) (*MediaHandler, error) {
	h := &MediaHandler{enabled: c.Enabled, authorizer: c.Authorizer, media: c.Media}
	if !c.Enabled {
		return h, nil
	}
	if c.Authorizer == nil || c.Media == nil {
		return nil, asset.ErrInvalid
	}
	v, e := wire.NewValidator(c.SchemaJSON)
	if e != nil {
		return nil, e
	}
	h.validator = v
	return h, nil
}

const mediaPrefix = "/api/dreamecho/v1/media/"

func mediaProblem(w http.ResponseWriter, status int, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"kind": "unavailable", "reason": reason})
}
func mediaError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, asset.ErrProbeRequired):
		mediaProblem(w, 422, "probe_required")
	case errors.Is(e, asset.ErrDecodeBudget):
		mediaProblem(w, 422, "decode_budget")
	case errors.Is(e, identity.ErrUnauthorized):
		mediaProblem(w, 401, "unauthorized")
	case errors.Is(e, identity.ErrForbidden):
		mediaProblem(w, 403, "forbidden")
	case errors.Is(e, asset.ErrInvalid):
		mediaProblem(w, 400, "invalid_request")
	case errors.Is(e, asset.ErrRange):
		mediaProblem(w, 416, "invalid_range")
	case errors.Is(e, asset.ErrConflict):
		mediaProblem(w, 409, "conflict")
	case errors.Is(e, asset.ErrUnknown):
		mediaProblem(w, 503, "inspect_original")
	case errors.Is(e, asset.ErrRevoked):
		mediaProblem(w, 404, "unavailable")
	default:
		mediaProblem(w, 503, "unavailable")
	}
}
func mediaJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ServeHTTP is mounted only at mediaPrefix before the JSON-only public handler.
// It requires Authorization on every binary request; the lease is never placed
// in a URL, cookie, redirect, object-store signed URL, or persistent browser cache.
func (h *MediaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DreamEcho-Request-Id", newRequestID())
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Vary", "Authorization, X-DreamEcho-Media-Lease")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if h == nil || !h.enabled {
		mediaProblem(w, 503, "disabled")
		return
	}
	if !strings.HasPrefix(r.URL.Path, mediaPrefix) || r.URL.RawPath != "" || r.URL.RawQuery != "" {
		mediaProblem(w, 400, "invalid_request")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, mediaPrefix)
	role := "PLAYER"
	if path == "imports" || strings.HasPrefix(path, "imports/") || path == "playtest-shares" || path == "playtest-shares/original" || path == "cue-bindings" || strings.HasSuffix(path, "/lifecycle") || strings.HasSuffix(path, "/lifecycle/original") || strings.HasSuffix(path, "/process-erasure") || strings.HasSuffix(path, "/erasure-status") {
		role = "AUTHOR"
	}
	if path == "licenses" || path == "license-originals" || strings.HasPrefix(path, "licenses/") {
		role = "OPERATOR"
	}
	sub, e := authenticateHTTPBearer(h.authorizer, r, role)
	if e != nil {
		mediaError(w, e)
		return
	}
	ctx := operations.WithSubject(r.Context(), sub, role)
	if h.serveMediaOriginal(w, r.WithContext(ctx), sub, path) {
		return
	}
	switch {
	case path == "read-leases" && r.Method == http.MethodPost:
		var q asset.LeaseRequest
		if e = mediaDecodeContract(r, 32768, &q, h.validator, "MediaReadLeaseRequestV1"); e != nil {
			mediaError(w, e)
			return
		}
		if h.validator.Validate("#/$defs/MediaReadLeaseRequestV1", mustJSON(q)) != nil {
			mediaError(w, asset.ErrInvalid)
			return
		}
		out, e := h.media.IssueLease(ctx, sub, q)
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
		if e != nil || n < 1 || strconv.FormatUint(n, 10) != p[3] {
			mediaError(w, asset.ErrInvalid)
			return
		}
		lease, ok := singleHeader(r.Header, "X-DreamEcho-Media-Lease")
		ranges, rangeOK := singleHeader(r.Header, "Range")
		if !ok || lease == "" || !rangeOK || r.Header.Get("If-Range") != "" || r.Header.Get("If-None-Match") != "" {
			mediaError(w, asset.ErrInvalid)
			return
		}
		out, e := h.media.Read(ctx, sub, p[1], n, lease, ranges, r.Method == http.MethodHead)
		if e != nil {
			if errors.Is(e, asset.ErrRange) && out.Total > 0 {
				w.Header().Set("Content-Range", "bytes */"+strconv.FormatInt(out.Total, 10))
			}
			mediaError(w, e)
			return
		}
		w.Header().Set("Content-Type", out.MIME)
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Disposition", "inline")
		w.Header().Set("Content-Length", strconv.FormatInt(out.End-out.Start+1, 10))
		w.Header().Set("X-DreamEcho-Media-Expires-At", out.ExpiresAt.UTC().Format(time.RFC3339Nano))
		w.Header().Set("ETag", `"`+out.ContentHash+`"`)
		status := 200
		if ranges != "" {
			status = 206
			w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(out.Start, 10)+"-"+strconv.FormatInt(out.End, 10)+"/"+strconv.FormatInt(out.Total, 10))
		}
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			_, _ = w.Write(out.Bytes)
		}
	case path == "licenses" && r.Method == http.MethodPost:
		var l asset.License
		if e = mediaDecodeContract(r, 40000, &l, h.validator, "MediaLicenseApprovalV1"); e == nil {
			e = h.media.ApproveLicense(ctx, sub, l)
		}
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, map[string]string{"kind": "recorded"})
	case strings.HasPrefix(path, "licenses/") && strings.HasSuffix(path, "/revoke") && r.Method == http.MethodPost:
		p := strings.Split(path, "/")
		if len(p) != 3 {
			mediaProblem(w, 404, "unavailable")
			return
		}
		var q struct {
			Version string `json:"licenseVersion"`
		}
		if e = mediaDecodeContract(r, 2048, &q, h.validator, "MediaLicenseRevokeRequestV1"); e == nil {
			e = h.media.RevokeLicense(ctx, sub, p[1], q.Version)
		}
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, map[string]string{"kind": "revoked"})
	case path == "playtest-shares" && r.Method == http.MethodPost:
		var q struct {
			GrantID      string    `json:"grantId"`
			AssetID      string    `json:"assetId"`
			AssetVersion uint64    `json:"assetVersion"`
			ExpiresAt    time.Time `json:"expiresAt"`
		}
		if e = mediaDecodeContract(r, 2048, &q, h.validator, "MediaPlaytestShareRequestV1"); e == nil {
			e = h.media.ShareForPlaytest(ctx, sub, asset.PlaytestShare{GrantID: q.GrantID, AssetID: q.AssetID, AssetVersion: q.AssetVersion, ExpiresAt: q.ExpiresAt})
		}
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, map[string]string{"kind": "recorded"})
	case path == "cue-bindings" && r.Method == http.MethodPost:
		var q asset.CueBinding
		if e = mediaDecodeContract(r, 4096, &q, h.validator, "MediaCueBindingRequestV1"); e == nil {
			e = h.media.BindCue(ctx, sub, q)
		}
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, map[string]string{"kind": "recorded"})
	case path == "imports" && r.Method == http.MethodPost:
		h.importMedia(w, r.WithContext(ctx), sub)
	case path == "imports/original" && r.Method == http.MethodPost:
		var q struct {
			CommandID   string `json:"commandId"`
			Fingerprint string `json:"requestFingerprint"`
		}
		if e = mediaDecodeContract(r, 2048, &q, h.validator, "MediaImportOriginalQueryV1"); e != nil {
			mediaError(w, e)
			return
		}
		out, e := h.media.InspectImport(ctx, sub, q.CommandID, q.Fingerprint)
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, out)
	case strings.HasPrefix(path, "assets/") && strings.HasSuffix(path, "/lifecycle") && r.Method == http.MethodPost:
		p := strings.Split(path, "/")
		if len(p) != 3 {
			mediaProblem(w, 404, "unavailable")
			return
		}
		var q struct {
			CommandID string `json:"commandId"`
			Action    string `json:"action"`
		}
		if e = mediaDecodeContract(r, 2048, &q, h.validator, "MediaLifecycleRequestV1"); e != nil {
			mediaError(w, e)
			return
		}
		out, e := h.media.ChangeLifecycle(ctx, sub, p[1], q.CommandID, q.Action)
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, out)
	case strings.HasPrefix(path, "assets/") && strings.HasSuffix(path, "/process-erasure") && r.Method == http.MethodPost:
		p := strings.Split(path, "/")
		if len(p) != 3 {
			mediaProblem(w, 404, "unavailable")
			return
		}
		var empty struct{}
		if e = mediaDecodeContract(r, 16, &empty, h.validator, "MediaEmptyBodyV1"); e == nil {
			e = h.media.ProcessErasures(ctx, sub, p[1])
		}
		if e != nil {
			mediaError(w, e)
			return
		}
		mediaJSON(w, 200, map[string]string{"kind": "processed"})
	default:
		mediaProblem(w, 404, "unavailable")
	}
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func (h *MediaHandler) importMedia(w http.ResponseWriter, r *http.Request, sub identity.Subject) {
	if r.Header.Get("Content-Encoding") != "" {
		mediaError(w, asset.ErrInvalid)
		return
	}
	typ, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || typ != "multipart/form-data" || params["boundary"] == "" {
		mediaError(w, asset.ErrInvalid)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024*1024+524288)
	parts := multipart.NewReader(r.Body, params["boundary"])
	meta, e := parts.NextPart()
	if e != nil || meta.FormName() != "metadata" || meta.FileName() != "" {
		mediaError(w, asset.ErrInvalid)
		return
	}
	b, e := io.ReadAll(io.LimitReader(meta, 262145))
	if e != nil || len(b) > 262144 {
		mediaError(w, asset.ErrInvalid)
		return
	}
	_ = meta.Close()
	if e = h.validator.Validate("#/$defs/MediaImportMetadataV1", b); e != nil {
		mediaError(w, asset.ErrInvalid)
		return
	}
	var q struct {
		CommandID      string          `json:"commandId"`
		AssetID        string          `json:"assetId"`
		LicenseID      string          `json:"licenseId"`
		LicenseVersion string          `json:"licenseVersion"`
		MIME           string          `json:"contentType"`
		ManifestID     string          `json:"manifestId"`
		SourceID       string          `json:"sourceId"`
		InstanceID     string          `json:"instanceId"`
		BranchID       string          `json:"branchId"`
		SourceManifest json.RawMessage `json:"sourceManifest"`
		Audience       json.RawMessage `json:"audience"`
		Purpose        string          `json:"purpose"`
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil {
		mediaError(w, asset.ErrInvalid)
		return
	}
	body, e := parts.NextPart()
	if e != nil || body.FormName() != "media" {
		mediaError(w, asset.ErrInvalid)
		return
	}
	// Filenames are ignored and never become storage keys or paths.
	c := asset.ImportCommand{CommandID: q.CommandID, AssetID: q.AssetID, LicenseID: q.LicenseID, LicenseVersion: q.LicenseVersion, MIME: q.MIME, ManifestID: q.ManifestID, SourceID: q.SourceID, Scope: asset.Scope{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region, InstanceID: q.InstanceID, BranchID: q.BranchID}, SourceManifest: q.SourceManifest, Audience: q.Audience, Purpose: q.Purpose}
	out, e := h.media.Import(r.Context(), sub, c, body)
	_ = body.Close()
	if e != nil {
		mediaError(w, e)
		return
	}
	// No later multipart item is interpreted or stored. An exact import receipt
	// has already committed; a trailing malformed envelope never triggers retry.
	mediaJSON(w, 201, out)
}
