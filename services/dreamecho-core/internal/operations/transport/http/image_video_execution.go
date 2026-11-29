package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	identity "dreamecho.local/core/internal/identity/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

const ImageVideoExecutionPrefix = "/api/dreamecho/v2/image-video/"

type ImageVideoExecutionHandler struct {
	service    *core.ImageVideoExecutionService
	authorizer Authorizer
	validator  *wire.Validator
}

func NewImageVideoExecutionHandler(service *core.ImageVideoExecutionService, authorizer Authorizer, schema []byte) (*ImageVideoExecutionHandler, error) {
	v, e := wire.NewValidator(schema)
	if e != nil || authorizer == nil {
		return nil, core.ErrImageVideoInvalid
	}
	return &ImageVideoExecutionHandler{service: service, authorizer: authorizer, validator: v}, nil
}
func imageVideoProblem(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "urn:dreamecho:problem:" + strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(code, "DREAMECHO_"), "_", "-")), "title": http.StatusText(status), "status": status, "errorCode": code, "requestId": w.Header().Get("X-DreamEcho-Request-Id"), "retryable": false, "details": map[string]any{}})
}
func imageVideoFailure(w http.ResponseWriter, e error) {
	status, code := 503, "DREAMECHO_SERVICE_UNAVAILABLE"
	switch {
	case errors.Is(e, core.ErrImageVideoUnknown):
		status, code = 503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME"
	case errors.Is(e, identity.ErrUnauthorized):
		status, code = 401, "DREAMECHO_IDENTITY_UNAUTHENTICATED"
	case errors.Is(e, identity.ErrForbidden):
		status, code = 403, "DREAMECHO_IDENTITY_FORBIDDEN"
	case errors.Is(e, core.ErrImageVideoNotFound):
		status, code = 404, "DREAMECHO_RESOURCE_NOT_FOUND"
	case errors.Is(e, core.ErrImageVideoInvalid):
		status, code = 400, "DREAMECHO_REQUEST_INVALID"
	case errors.Is(e, core.ErrImageVideoConflict):
		status, code = 409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT"
	}
	imageVideoProblem(w, status, code)
}

type imageVideoRoute struct{ role, request, response, action string }

var imageVideoRoutes = map[string]imageVideoRoute{
	"player/recovery-queries":   {"PLAYER", "ImageVideoPlayerRecoveryQueryV2", "ImageVideoPlayerRecoveryPageV2", "recovery"},
	"player/quotes":             {"PLAYER", "ImageVideoPlayerFreshQuoteRequestV2", "ImageVideoQuoteV2", "quote"},
	"author/quotes":             {"AUTHOR", "ImageVideoAuthorQuoteRequestV2", "ImageVideoQuoteV2", "quote"},
	"player/operations":         {"PLAYER", "ImageVideoPlayerCreateRequestV2", "ImageVideoOriginalV2", "create"},
	"author/operations":         {"AUTHOR", "ImageVideoAuthorCreateRequestV2", "ImageVideoOriginalV2", "create"},
	"player/originals":          {"PLAYER", "ImageVideoOriginalQueryV2", "ImageVideoOriginalV2", "original"},
	"author/originals":          {"AUTHOR", "ImageVideoOriginalQueryV2", "ImageVideoOriginalV2", "original"},
	"player/read-leases":        {"PLAYER", "ImageVideoReadQueryV2", "ImageVideoReadLeaseV2", "lease"},
	"author/read-leases":        {"AUTHOR", "ImageVideoReadQueryV2", "ImageVideoReadLeaseV2", "lease"},
	"author/results":            {"AUTHOR", "ImageVideoResultQueryV2", "ImageVideoAuthorResultViewV2", "result"},
	"player/results":            {"PLAYER", "ImageVideoResultQueryV2", "ImageVideoPlayerResultViewV2", "result"},
	"author/adoptions":          {"AUTHOR", "ImageVideoAdoptionRequestV2", "ImageVideoAdoptionReceiptV2", "adopt"},
	"author/adoption-originals": {"AUTHOR", "ImageVideoOriginalQueryV2", "ImageVideoAdoptionOriginalV2", "adoption-original"},
	"author/adoption-heads":     {"AUTHOR", "ImageVideoAdoptionHeadQueryV2", "ImageVideoAdoptionHeadV2", "adoption-head"},
	"author/adopted-visuals":    {"AUTHOR", "ImageVideoAdoptionHeadQueryV2", "ImageVideoAdoptedViewV2", "adopted-visual"},
}

func (h *ImageVideoExecutionHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DreamEcho-Request-Id", newRequestID())
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Vary", "Authorization")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if h == nil || h.service == nil {
		imageVideoProblem(w, 503, "DREAMECHO_SERVICE_UNAVAILABLE")
		return
	}
	if r.URL.RawPath != "" || r.URL.RawQuery != "" || !strings.HasPrefix(r.URL.Path, ImageVideoExecutionPrefix) {
		imageVideoProblem(w, 400, "DREAMECHO_REQUEST_INVALID")
		return
	}
	if h.serveVisualContent(w, r) {
		return
	}
	route, ok := imageVideoRoutes[strings.TrimPrefix(r.URL.Path, ImageVideoExecutionPrefix)]
	if !ok {
		imageVideoProblem(w, 404, "DREAMECHO_RESOURCE_NOT_FOUND")
		return
	}
	if r.Method != http.MethodPost {
		imageVideoProblem(w, 405, "DREAMECHO_REQUEST_INVALID")
		return
	}
	sub, e := authenticateHTTPBearer(h.authorizer, r, route.role)
	if e != nil {
		imageVideoFailure(w, e)
		return
	}
	r = r.WithContext(core.WithSubject(r.Context(), sub, route.role))
	key := ""
	if route.action == "quote" || route.action == "create" || route.action == "adopt" {
		if len(r.Header.Values("Idempotency-Key")) != 1 {
			imageVideoProblem(w, 400, "DREAMECHO_REQUEST_INVALID")
			return
		}
		key = r.Header.Get("Idempotency-Key")
		if len(key) < 16 || len(key) > 128 {
			imageVideoProblem(w, 400, "DREAMECHO_REQUEST_INVALID")
			return
		}
	}
	decode := func(v any) bool {
		if mediaDecodeContract(r, core.ImageVideoMaxRequestBytes, v, h.validator, route.request) != nil {
			imageVideoProblem(w, 400, "DREAMECHO_REQUEST_INVALID")
			return false
		}
		return true
	}
	var out any
	switch route.action {
	case "recovery":
		var q core.ImageVideoOriginalRecoveryQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.DiscoverOriginals(r.Context(), sub, route.role, q)
	case "quote":
		var q core.ImageVideoQuoteRequest
		if !decode(&q) {
			return
		}
		out, e = h.service.Quote(r.Context(), sub, route.role, q, key)
	case "create":
		var q core.ImageVideoCreateRequest
		if !decode(&q) {
			return
		}
		out, e = h.service.Create(r.Context(), sub, route.role, q, key)
	case "original":
		var q core.ImageVideoOriginalQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.Inspect(r.Context(), sub, route.role, q)
	case "lease":
		var q core.ImageVideoReadQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.LeaseProduced(r.Context(), sub, route.role, q)
	case "result":
		var q core.ImageVideoResultQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.ReadProduced(r.Context(), sub, route.role, q)
	case "adopt":
		var q core.ImageVideoAdoptionRequest
		if !decode(&q) {
			return
		}
		out, e = h.service.AdoptProduced(r.Context(), sub, q, key)
	case "adoption-original":
		var q core.ImageVideoOriginalQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.InspectAdoption(r.Context(), sub, q)
	case "adoption-head":
		var q core.ImageVideoAdoptionHeadQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.ReadAdoptionHead(r.Context(), sub, q)
	case "adopted-visual":
		var q core.ImageVideoAdoptionHeadQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.ReadAdopted(r.Context(), sub, q)
	}
	if e != nil {
		imageVideoFailure(w, e)
		return
	}
	raw, e := json.Marshal(out)
	if e != nil || h.validator.Validate("#/$defs/"+route.response, raw) != nil {
		imageVideoProblem(w, 503, "DREAMECHO_SERVICE_UNAVAILABLE")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	_, _ = w.Write(raw)
}
