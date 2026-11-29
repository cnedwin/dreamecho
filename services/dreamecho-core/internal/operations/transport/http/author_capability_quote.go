package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

const AuthorCapabilityQuotePath = "/api/dreamecho/v2/author-capability/quotes"

var authorQuoteKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func authorCapabilityQuoteFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, core.ErrReconciliationRequired):
		imageVideoProblem(w, http.StatusServiceUnavailable, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME")
	case errors.Is(err, identity.ErrUnauthorized), errors.Is(err, identity.ErrForbidden):
		imageVideoFailure(w, err)
	case errors.Is(err, core.ErrCapabilityProcurementInvalid), errors.Is(err, core.ErrRoutingInvalid), errors.Is(err, commerce.ErrPerformanceQuoteInvalid):
		imageVideoProblem(w, http.StatusBadRequest, "DREAMECHO_REQUEST_INVALID")
	case errors.Is(err, core.ErrRoutingOriginalConflict), errors.Is(err, commerce.ErrPerformanceQuoteConflict):
		imageVideoProblem(w, http.StatusConflict, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT")
	default:
		imageVideoFailure(w, err)
	}
}

type AuthorCapabilityQuoteHandler struct {
	service    *core.AuthorCapabilityQuoteService
	authorizer Authorizer
	validator  *wire.Validator
	admission  *AdmissionBudget
}

func NewAuthorCapabilityQuoteHandler(service *core.AuthorCapabilityQuoteService, authorizer Authorizer, schema []byte, admission *AdmissionBudget) (*AuthorCapabilityQuoteHandler, error) {
	v, e := wire.NewValidator(schema)
	if e != nil || authorizer == nil || (service != nil && service.Enabled && admission == nil) {
		return nil, core.ErrRoutingInvalid
	}
	return &AuthorCapabilityQuoteHandler{service: service, authorizer: authorizer, validator: v, admission: admission}, nil
}

func (h *AuthorCapabilityQuoteHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DreamEcho-Request-Id", newRequestID())
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Vary", "Authorization")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if h == nil || h.service == nil || !h.service.Enabled {
		imageVideoProblem(w, 503, "DREAMECHO_SERVICE_UNAVAILABLE")
		return
	}
	if h.admission == nil {
		imageVideoProblem(w, 503, "DREAMECHO_SERVICE_UNAVAILABLE")
		return
	}
	release, admitted := h.admission.enter()
	if !admitted {
		imageVideoProblem(w, 429, "DREAMECHO_REQUEST_RATE_LIMITED")
		return
	}
	defer release()
	releaseBody, admitted := h.admission.reserveBody(r.ContentLength, 65536)
	if !admitted {
		imageVideoProblem(w, 429, "DREAMECHO_REQUEST_RATE_LIMITED")
		return
	}
	defer releaseBody()
	if r.URL.Path != AuthorCapabilityQuotePath || r.URL.RawPath != "" || r.URL.RawQuery != "" {
		imageVideoProblem(w, 404, "DREAMECHO_RESOURCE_NOT_FOUND")
		return
	}
	if r.Method != http.MethodPost {
		imageVideoProblem(w, 405, "DREAMECHO_REQUEST_INVALID")
		return
	}
	sub, e := authenticateHTTPBearer(h.authorizer, r, "AUTHOR")
	if e != nil {
		imageVideoFailure(w, e)
		return
	}
	if len(r.Header.Values("Idempotency-Key")) != 1 {
		imageVideoProblem(w, 400, "DREAMECHO_REQUEST_INVALID")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if !authorQuoteKey.MatchString(key) {
		imageVideoProblem(w, 400, "DREAMECHO_REQUEST_INVALID")
		return
	}
	var q core.AuthorCapabilityQuoteRequest
	if mediaDecodeContract(r, 65536, &q, h.validator, "AuthorCapabilityQuoteRequestV2") != nil {
		imageVideoProblem(w, 400, "DREAMECHO_REQUEST_INVALID")
		return
	}
	result, e := h.service.Quote(core.WithSubject(r.Context(), sub, "AUTHOR"), sub, q, key)
	if e != nil {
		authorCapabilityQuoteFailure(w, e)
		return
	}
	raw, e := json.Marshal(result)
	if e != nil || h.validator.Validate("#/$defs/AuthorCapabilityQuoteResultV2", raw) != nil {
		imageVideoProblem(w, 503, "DREAMECHO_SERVICE_UNAVAILABLE")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	_, _ = w.Write(raw)
}
