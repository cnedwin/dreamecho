package main

import (
	"context"
	identity "dreamecho.local/core/internal/identity/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	transport "dreamecho.local/core/internal/operations/transport/http"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type denyCapabilityRouteAuthorizer struct{ role string }

func (a *denyCapabilityRouteAuthorizer) Authenticate(_ context.Context, _ string, role string) (identity.Subject, error) {
	a.role = role
	return identity.Subject{}, identity.ErrUnauthorized
}

func TestMountedAuthorCapabilityRouteRetainsActualAuthenticationAndDisabledBoundary(t *testing.T) {
	schema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	admission, err := transport.NewAdmissionBudget(transport.AdmissionBudgetConfig{})
	if err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		authorizer := &denyCapabilityRouteAuthorizer{}
		handler, err := transport.NewAuthorCapabilityQuoteHandler(&core.AuthorCapabilityQuoteService{Enabled: enabled}, authorizer, schema, admission)
		if err != nil {
			t.Fatal(err)
		}
		mounted := mountAuthorCapabilityRoute(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(418) }), handler)
		request := httptest.NewRequest("POST", transport.AuthorCapabilityQuotePath, nil)
		request.Header.Set("Authorization", "Bearer synthetic-route-test")
		response := httptest.NewRecorder()
		mounted.ServeHTTP(response, request)
		expected := 503
		if enabled {
			expected = 401
		}
		if response.Code != expected || response.Header().Get("Cache-Control") == "" {
			t.Fatalf("mounted route %v: %d", enabled, response.Code)
		}
		if enabled && authorizer.role != "AUTHOR" {
			t.Fatal("route bypassed AUTHOR authentication")
		}
		for _, path := range []string{"/api/dreamecho/v1/worlds", transport.AuthorCapabilityQuotePath + "/other"} {
			response = httptest.NewRecorder()
			mounted.ServeHTTP(response, httptest.NewRequest("POST", path, nil))
			if response.Code != 418 {
				t.Fatal("unrelated route intercepted")
			}
		}
	}
}
