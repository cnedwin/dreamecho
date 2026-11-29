package httptransport

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestAuthorQuoteFailureMapping(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{core.ErrReconciliationRequired, 503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME"},
		{errors.Join(core.ErrReconciliationRequired, domain.ErrCapabilityProcurementInvalid), 503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME"},
		{domain.ErrCapabilityProcurementInvalid, 400, "DREAMECHO_REQUEST_INVALID"},
		{commerce.ErrPerformanceQuoteInvalid, 400, "DREAMECHO_REQUEST_INVALID"},
		{core.ErrRoutingInvalid, 400, "DREAMECHO_REQUEST_INVALID"},
		{domain.ErrRoutingOriginalConflict, 409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT"},
		{commerce.ErrPerformanceQuoteConflict, 409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT"},
		{identity.ErrUnauthorized, 401, "DREAMECHO_IDENTITY_UNAUTHENTICATED"},
		{identity.ErrForbidden, 403, "DREAMECHO_IDENTITY_FORBIDDEN"},
		{errors.Join(identity.ErrForbidden, domain.ErrCapabilityProcurementInvalid), 403, "DREAMECHO_IDENTITY_FORBIDDEN"},
		{domain.ErrCapabilityProcurementExhausted, 503, "DREAMECHO_SERVICE_UNAVAILABLE"},
		{domain.ErrRoutingNotConfigured, 503, "DREAMECHO_SERVICE_UNAVAILABLE"},
		{errors.New("database unavailable"), 503, "DREAMECHO_SERVICE_UNAVAILABLE"},
	} {
		w := httptest.NewRecorder()
		authorCapabilityQuoteFailure(w, fmt.Errorf("wrapped: %w", tc.err))
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.code) {
			t.Fatalf("%v: %d %s", tc.err, w.Code, w.Body.String())
		}
	}
}

func TestAuthorQuoteBoundary(t *testing.T) {
	budget, err := NewAdmissionBudget(AdmissionBudgetConfig{MaxConcurrentRequests: 1})
	if err != nil {
		t.Fatal(err)
	}
	auth := &bearerRecordingAuthorizer{}
	h := &AuthorCapabilityQuoteHandler{service: &core.AuthorCapabilityQuoteService{Enabled: true}, authorizer: auth, admission: budget}
	request := func(keys []string, bearer bool) *http.Request {
		r := httptest.NewRequest(http.MethodPost, AuthorCapabilityQuotePath, strings.NewReader("{}"))
		if bearer {
			r.Header.Set("Authorization", "Bearer credential")
		}
		for _, key := range keys {
			r.Header.Add("Idempotency-Key", key)
		}
		return r
	}
	h.service.Enabled = false
	w := httptest.NewRecorder()
	h.ServeHTTP(w, request(nil, false))
	if w.Code != 503 || auth.calls != 0 {
		t.Fatal("disabled handler must fail closed")
	}
	h.service.Enabled = true
	w = httptest.NewRecorder()
	h.ServeHTTP(w, request(nil, false))
	if w.Code != 401 || auth.calls != 0 {
		t.Fatal("missing credential must fail before authorizer")
	}
	for _, keys := range [][]string{nil, {"short"}, {strings.Repeat("a", 129)}, {"0123456789abcdef,0123456789abcdef"}, {"0123456789abcdef", "0123456789abcdef"}, {"0123456789abcde!"}} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, request(keys, true))
		if w.Code != 400 || auth.role != "AUTHOR" || auth.token != "credential" {
			t.Fatalf("keys %q: %d", keys, w.Code)
		}
	}
	release, ok := budget.enter()
	if !ok {
		t.Fatal("budget unavailable")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, request(nil, false))
	release()
	if w.Code != 429 || !strings.Contains(w.Body.String(), "DREAMECHO_REQUEST_RATE_LIMITED") {
		t.Fatal("concurrency budget not enforced")
	}
	bodyBudget, err := NewAdmissionBudget(AdmissionBudgetConfig{MaxBodyBytesReserved: 1048576})
	if err != nil {
		t.Fatal(err)
	}
	h.admission = bodyBudget
	releaseBody, ok := bodyBudget.reserveBody(1048576, 1048576)
	if !ok {
		t.Fatal("body budget unavailable")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, request(nil, false))
	releaseBody()
	if w.Code != 429 {
		t.Fatal("body budget not enforced")
	}
	if w.Header().Get("Cache-Control") != "no-store, max-age=0" || w.Header().Get("X-DreamEcho-Request-Id") == "" {
		t.Fatal("missing safety headers")
	}
}

func TestAuthorQuoteConstructorRequiresEnabledBudget(t *testing.T) {
	_, err := NewAuthorCapabilityQuoteHandler(&core.AuthorCapabilityQuoteService{Enabled: true}, &bearerRecordingAuthorizer{}, []byte(`{}`), nil)
	if err == nil {
		t.Fatal("enabled handler without budget")
	}
}
