package httptransport

import (
	core "dreamecho.local/core/internal/operations/application/facade"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// The path names an object only. A current login, an exact short-lived lease in
// a request header and revalidation of the live source are all mandatory.
func (h *ImageVideoExecutionHandler) serveVisualContent(w http.ResponseWriter, r *http.Request) bool {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, ImageVideoExecutionPrefix), "/")
	if len(parts) != 4 || parts[1] != "assets" || parts[3] != "content" {
		return false
	}
	role := ""
	if parts[0] == "player" {
		role = "PLAYER"
	}
	if parts[0] == "author" {
		role = "AUTHOR"
	}
	if role == "" || !core.ValidPerformancePolicyID(parts[2], "asset") {
		imageVideoProblem(w, 404, "DREAMECHO_RESOURCE_NOT_FOUND")
		return true
	}
	if r.Method != http.MethodGet {
		imageVideoProblem(w, 405, "DREAMECHO_REQUEST_INVALID")
		return true
	}
	sub, e := authenticateHTTPBearer(h.authorizer, r, role)
	if e != nil {
		imageVideoFailure(w, e)
		return true
	}
	r = r.WithContext(core.WithSubject(r.Context(), sub, role))
	header := r.Header.Get("X-DreamEcho-Visual-Lease")
	if len(r.Header.Values("X-DreamEcho-Visual-Lease")) != 1 || len(header) > 8192 {
		imageVideoProblem(w, 400, "DREAMECHO_REQUEST_INVALID")
		return true
	}
	raw, e := base64.RawURLEncoding.DecodeString(header)
	var lease core.ImageVideoReadLease
	if e != nil || h.validator.Validate("#/$defs/ImageVideoReadLeaseV2", raw) != nil || json.Unmarshal(raw, &lease) != nil {
		imageVideoProblem(w, 400, "DREAMECHO_REQUEST_INVALID")
		return true
	}
	rangeHeader := r.Header.Get("Range")
	if len(r.Header.Values("Range")) != 1 || !strings.HasPrefix(rangeHeader, "bytes=") || strings.Contains(rangeHeader, ",") {
		imageVideoProblem(w, 416, "DREAMECHO_REQUEST_INVALID")
		return true
	}
	bounds := strings.Split(strings.TrimPrefix(rangeHeader, "bytes="), "-")
	if len(bounds) != 2 || len(bounds[0]) == 0 || len(bounds[1]) == 0 {
		imageVideoProblem(w, 416, "DREAMECHO_REQUEST_INVALID")
		return true
	}
	start, e1 := strconv.ParseInt(bounds[0], 10, 64)
	end, e2 := strconv.ParseInt(bounds[1], 10, 64)
	if e1 != nil || e2 != nil || start < 0 || end < start || end-start >= 1024*1024 || uint64(end) >= lease.Bytes {
		imageVideoProblem(w, 416, "DREAMECHO_REQUEST_INVALID")
		return true
	}
	body, e := h.service.ReadProducedRange(r.Context(), sub, role, parts[2], lease, start, end-start+1)
	if e != nil {
		imageVideoFailure(w, e)
		return true
	}
	w.Header().Set("Content-Type", lease.MIME)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, lease.Bytes))
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Content-Disposition", "inline")
	w.WriteHeader(http.StatusPartialContent)
	_, _ = w.Write(body)
	for i := range body {
		body[i] = 0
	}
	return true
}
