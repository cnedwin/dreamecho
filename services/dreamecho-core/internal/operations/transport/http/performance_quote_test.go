package httptransport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	identity "dreamecho.local/core/internal/identity/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
)

func TestPerformanceQuoteTransportRejectsMalformedShapesAndExactRawBudgets(t *testing.T) {
	for _, operation := range []struct {
		path  string
		limit int
	}{
		{"performance-quotes", 16384},
		{"authoring-performance-quotes", 16384},
		{"performance-quote-original-read-queries", 4096},
		{"authoring-performance-quote-original-read-queries", 4096},
	} {
		for _, body := range []struct {
			raw  string
			want int
		}{
			{"{", 400}, {`{"ownerScopeHash":null,"ownerScopeHash":false}`, 400},
			{"null", 422}, {`{"price":"0","free":true}`, 422},
			{strings.Repeat(" ", operation.limit+1), 422},
		} {
			app := &appFixture{}
			h := handlerFixture(t, &authFixture{}, app)
			response := request(h, "POST", "/api/dreamecho/v1/"+operation.path, body.raw, map[string]string{"Idempotency-Key": "performance_quote_transport_01"})
			if response.Code != body.want || app.calls != 0 || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s status=%d want=%d calls=%d %s", operation.path, response.Code, body.want, app.calls, response.Body.String())
			}
			if body.want == 422 && !strings.Contains(response.Body.String(), "DREAMECHO_PERFORMANCE_QUOTE_INVALID") {
				t.Fatal(response.Body.String())
			}
		}
	}
}

func TestPerformanceQuoteTransportBoundsActualResponseAndOmitsUndeclaredETag(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	body, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/CreatePerformanceRetailQuoteRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	proof, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/PerformanceRetailQuoteWriteResultV1.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &appFixture{response: operations.PublicResponse{Status: 201, Body: proof, Headers: map[string]string{"ETag": `"not-declared-on-quote-route"`}}}
	h := handlerFixture(t, &authFixture{}, app)
	response := request(h, "POST", "/api/dreamecho/v1/performance-quotes", string(body), map[string]string{"Idempotency-Key": "retail_transport_response_01"})
	if response.Code != 201 || response.Header().Get("ETag") != "" || response.Header().Get("Cache-Control") != "no-store" || app.calls != 1 {
		t.Fatal(response.Code, response.Header(), app.calls, response.Body.String())
	}
	app.response.Body = append([]byte(strings.Repeat(" ", 65536)), proof...)
	response = request(h, "POST", "/api/dreamecho/v1/performance-quotes", string(body), map[string]string{"Idempotency-Key": "retail_transport_response_02"})
	if response.Code != 503 || app.calls != 2 {
		t.Fatal("oversized schema-valid response escaped", response.Code, app.calls)
	}
}

func TestPerformanceQuoteTransportUsesActualRoleBeforeAnyBusinessLookup(t *testing.T) {
	for _, row := range []struct{ path, method, role string }{
		{"performance-quotes", "POST", "PLAYER"},
		{"performance-quote-original-read-queries", "POST", "PLAYER"},
		{"authoring-performance-quotes", "POST", "AUTHOR"},
		{"authoring-performance-quote-original-read-queries", "POST", "AUTHOR"},
		{"authoring-performance-account", "GET", "AUTHOR"},
	} {
		auth := &authFixture{err: identity.ErrForbidden}
		app := &appFixture{}
		h := handlerFixture(t, auth, app)
		response := request(h, row.method, "/api/dreamecho/v1/"+row.path, "{}", nil)
		if response.Code != 403 || auth.role != row.role || app.calls != 0 {
			t.Fatalf("%s status=%d role=%s calls=%d", row.path, response.Code, auth.role, app.calls)
		}
	}
}
