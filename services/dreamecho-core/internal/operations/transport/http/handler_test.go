package httptransport

import (
	"context"
	identity "dreamecho.local/core/internal/identity/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type authFixture struct {
	denied bool
	calls  int
	role   string
	err    error
	failAt int
}

func (a *authFixture) Authenticate(_ context.Context, _ string, role string) (identity.Subject, error) {
	a.calls++
	a.role = role
	if a.denied {
		return identity.Subject{}, errors.Join(identity.ErrUnauthorized, errors.New("private credential detail"))
	}
	if a.err != nil && (a.failAt == 0 || a.calls >= a.failAt) {
		return identity.Subject{}, a.err
	}
	return identity.Subject{TenantID: "test"}, nil
}

func TestTransportAuthorRoleSelectionIncludesSnapshotReadsAndRecovery(t *testing.T) {
	h := handlerFixture(t, &authFixture{}, &appFixture{})
	roles := map[string]string{}
	for _, route := range h.routes {
		roles[route.operation.ID] = route.role
	}
	for _, name := range []string{"createContentPackage", "getContentPackage", "readContentPackageCreation", "publishContentPackage"} {
		if role := roles[name]; role != "AUTHOR" {
			t.Fatalf("%s requires %s instead of AUTHOR", name, role)
		}
	}
	for _, name := range []string{"getCurrentWallet", "createTurn", "getRunEvents"} {
		if role := roles[name]; role != "PLAYER" {
			t.Fatalf("%s requires %s instead of PLAYER", name, role)
		}
	}
}

func TestTransportWrongRoleReturnsForbiddenWithoutBusinessLookup(t *testing.T) {
	a := &authFixture{err: errors.Join(identity.ErrForbidden, errors.New("private role details"))}
	b := &appFixture{}
	h := handlerFixture(t, a, b)
	w := request(h, "POST", "/api/dreamecho/v1/content-packages", `{}`, nil)
	if w.Code != 403 || b.calls != 0 || strings.Contains(w.Body.String(), "private") || !strings.Contains(w.Body.String(), "DREAMECHO_IDENTITY_FORBIDDEN") {
		t.Fatalf("unsafe role rejection %d %s", w.Code, w.Body.String())
	}
}

func TestTransportSuppliedEmptyOptionalQueryIsValidatedInsteadOfDefaulted(t *testing.T) {
	for _, query := range []string{"view=", "branchId=", "instanceId=", "observerCharacterId=", "view=user_preference&branchId="} {
		t.Run(query, func(t *testing.T) {
			app := &appFixture{}
			h := handlerFixture(t, &authFixture{}, app)
			response := request(h, "GET", "/api/dreamecho/v1/profiles/current?"+query, "", nil)
			if response.Code != 400 || app.calls != 0 {
				t.Fatalf("supplied empty query was defaulted or reached application: HTTP %d calls=%d", response.Code, app.calls)
			}
		})
	}
}

func TestTransportSuppliedEmptyOptionalHeaderIsValidatedInsteadOfDefaulted(t *testing.T) {
	for _, header := range []string{"X-DreamEcho-Request-Id", "traceparent"} {
		t.Run(header, func(t *testing.T) {
			app := &appFixture{}
			h := handlerFixture(t, &authFixture{}, app)
			response := request(h, "GET", "/api/dreamecho/v1/profiles/current", "", map[string]string{header: ""})
			if response.Code != 400 || app.calls != 0 {
				t.Fatalf("explicit invalid empty header reached application: HTTP %d calls=%d", response.Code, app.calls)
			}
		})
	}
}

func TestTransportContentBodyBudgetAndFiniteDetailsAreCanonical(t *testing.T) {
	a := &authFixture{}
	b := &appFixture{}
	h := handlerFixture(t, a, b)
	w := request(h, "POST", "/api/dreamecho/v1/content-packages", strings.Repeat(" ", 1048577), map[string]string{"Idempotency-Key": strings.Repeat("k", 20)})
	if w.Code != 422 || !strings.Contains(w.Body.String(), `"reason":"request_too_large"`) || !strings.Contains(w.Body.String(), `"limitBytes":1048576`) || b.calls != 0 {
		t.Fatalf("content budget was not a finite 422: %d %s", w.Code, w.Body.String())
	}
	b.err = operations.DetailedPublicFailure{PublicFailure: operations.PublicFailure{Status: 422, Code: "DREAMECHO_CONTENT_DRAFT_INVALID"}, Details: map[string]any{"reason": "definition_too_large", "limitBytes": 983040}}
	w = request(h, "GET", "/api/dreamecho/v1/wallets/current", "", nil)
	if w.Code != 422 || !strings.Contains(w.Body.String(), `"reason":"definition_too_large"`) {
		t.Fatalf("finite details lost: %d %s", w.Code, w.Body.String())
	}
	b.err = operations.DetailedPublicFailure{PublicFailure: operations.PublicFailure{Status: 422, Code: "DREAMECHO_CONTENT_DRAFT_INVALID"}, Details: map[string]any{"reason": "private definition contents", "definition": "secret"}}
	w = request(h, "GET", "/api/dreamecho/v1/wallets/current", "", nil)
	if w.Code != 503 || strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "private definition") {
		t.Fatalf("unsafe details crossed boundary: %d %s", w.Code, w.Body.String())
	}
}

type appFixture struct {
	calls    int
	request  operations.PublicRequest
	response operations.PublicResponse
	err      error
}

func (a *appFixture) Execute(_ context.Context, r operations.PublicRequest) (operations.PublicResponse, error) {
	a.calls++
	a.request = r
	return a.response, a.err
}
func handlerFixture(t *testing.T, a *authFixture, b *appFixture) *Handler {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, e := os.ReadFile(filepath.Join(root, "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	api, e := os.ReadFile(filepath.Join(root, "contracts", "openapi", "public.openapi.json"))
	if e != nil {
		t.Fatal(e)
	}
	h, e := New(Config{SchemaJSON: schema, OpenAPIJSON: api, Authorizer: a, Application: b})
	if e != nil {
		t.Fatal(e)
	}
	return h
}
func request(h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer opaque")
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestTransportAuthenticatesBeforeObjectAndRedactsFailures(t *testing.T) {
	a := &authFixture{denied: true}
	b := &appFixture{}
	h := handlerFixture(t, a, b)
	w := request(h, "GET", "/api/dreamecho/v1/runs/de_run_"+strings.Repeat("0", 26), "", nil)
	if w.Code != 401 || b.calls != 0 || strings.Contains(w.Body.String(), "private") {
		t.Fatalf("unsafe authentication failure %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-DreamEcho-Request-Id") == "" {
		t.Fatal("missing response security identity")
	}
}
func TestTransportIdentityStorageUnavailableIsNotA401(t *testing.T) {
	a := &authFixture{err: errors.New("private identity storage failure")}
	b := &appFixture{}
	h := handlerFixture(t, a, b)
	w := request(h, "GET", "/api/dreamecho/v1/wallets/current", "", nil)
	var problem struct {
		Status    int
		ErrorCode string
	}
	if json.Unmarshal(w.Body.Bytes(), &problem) != nil || w.Code != 503 || problem.Status != 503 || problem.ErrorCode != "DREAMECHO_SERVICE_UNAVAILABLE" || b.calls != 0 || strings.Contains(w.Body.String(), "private") {
		t.Fatalf("storage failure invalidated session: %d %s", w.Code, w.Body.String())
	}
}
func TestTransportRejectsAmbiguousCanonicalInputBeforeApplication(t *testing.T) {
	a := &authFixture{}
	b := &appFixture{}
	h := handlerFixture(t, a, b)
	cases := []struct {
		method, path, body string
		headers            map[string]string
	}{
		{"POST", "/api/dreamecho/v1/presentation-read-queries", `{"runId":"private","runId":"other"}`, nil},
		{"GET", "/api/dreamecho/v1/runs/not-a-run", "", nil},
		{"GET", "/api/dreamecho/v1/runs/de_run_" + strings.Repeat("0", 26) + "?tenantId=private", "", nil},
		{"POST", "/api/dreamecho/v1/world-instances", `{}`, nil},
		{"GET", "/api/dreamecho/v1/wallets/current", "{}", nil},
	}
	for n, c := range cases {
		w := request(h, c.method, c.path, c.body, c.headers)
		if w.Code < 400 || b.calls != 0 || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("case %d invalid request reached application or leaked: %d %s", n, w.Code, w.Body.String())
		}
	}
}
func TestTransportValidatesApplicationResponseAndDoesNotEchoInternalErrors(t *testing.T) {
	a := &authFixture{}
	b := &appFixture{response: operations.PublicResponse{Status: 200, Body: []byte(`{"secret":"hidden profile"}`)}}
	h := handlerFixture(t, a, b)
	w := request(h, "GET", "/api/dreamecho/v1/wallets/current", "", nil)
	if w.Code != 503 || strings.Contains(w.Body.String(), "hidden") {
		t.Fatal("invalid private output escaped")
	}
	b.err = errors.New("postgres password sensitive")
	w = request(h, "GET", "/api/dreamecho/v1/wallets/current", "", nil)
	if w.Code != 503 || strings.Contains(w.Body.String(), "password") {
		t.Fatal("internal error leaked")
	}
}
func TestTransportUsesDeclaredRequestAndResponseSchema(t *testing.T) {
	a := &authFixture{}
	wallet := `{"walletId":"de_wallet_` + strings.Repeat("0", 26) + `","creditUnit":"dreamecho_credit","postedBalance":"25","availableUnits":"20","heldUnits":"5","revision":1}`
	b := &appFixture{response: operations.PublicResponse{Status: 200, Body: []byte(wallet)}}
	h := handlerFixture(t, a, b)
	rawID, _ := json.Marshal("de_request_" + strings.Repeat("4", 26))
	if e := h.validator.Validate("#/$defs/RequestId", rawID); e != nil {
		t.Fatal(e)
	}
	w := request(h, "GET", "/api/dreamecho/v1/wallets/current", "", map[string]string{"X-DreamEcho-Request-Id": "de_request_" + strings.Repeat("4", 26)})
	if w.Code != 200 || b.request.OperationID != "getCurrentWallet" || w.Header().Get("X-DreamEcho-Request-Id") != "de_request_"+strings.Repeat("4", 26) {
		t.Fatalf("canonical request failed %d %s", w.Code, w.Body.String())
	}
	var got map[string]any
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || got["availableUnits"] != "20" {
		t.Fatal("wallet response changed")
	}
}
