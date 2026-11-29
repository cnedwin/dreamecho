package httptransport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	identity "dreamecho.local/core/internal/identity/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
)

func generationTransportFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", name+".json"))
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func TestPerformanceGenerationTransportEnforcesExactRequestBudgets(t *testing.T) {
	for _, row := range []struct {
		path, fixture string
		limit         int
	}{
		{"authoring-performance-operations", "CreateAuthoringPerformanceOperationRequestV1", 278528},
		{"authoring-performance-operation-original-read-queries", "PerformanceAdmissionOriginalReadQueryV1", 4096},
		{"authoring-performance-operation-terminal-read-queries", "PerformanceTerminalOriginalReadQueryV1", 4096},
		{"authoring-performance-operations/de_perfop_" + strings.Repeat("0", 26) + "/cancellation-requests", "RequestAuthoringPerformanceCancellationV1", 4096},
		{"authoring-performance-cancellation-original-read-queries", "PerformanceCancellationOriginalReadQueryV1", 4096},
		{"authoring-performance-result-body-read-queries", "PerformanceAuthorResultBodyReadQueryV1", 4096},
	} {
		t.Run(row.path, func(t *testing.T) {
			app := &appFixture{}
			h := handlerFixture(t, &authFixture{}, app)
			response := request(h, "POST", "/api/dreamecho/v1/"+row.path, strings.Repeat(" ", row.limit)+string(generationTransportFixture(t, row.fixture)), map[string]string{"Idempotency-Key": "generation_transport_key_01"})
			if response.Code != 400 || app.calls != 0 {
				t.Fatal("raw body budget reached application", response.Code, app.calls)
			}
		})
	}
}
func TestPerformanceGenerationTransportEnforcesMetadataAndResultEnvelopeBudgets(t *testing.T) {
	for _, row := range []struct {
		path, method, input, output string
		status, limit               int
	}{
		{"authoring-performance-operations", "POST", "CreateAuthoringPerformanceOperationRequestV1", "PerformanceAdmissionWriteResultV1", 202, 262144},
		{"authoring-performance-generation-readiness", "GET", "", "PerformanceGenerationReadinessV1", 200, 262144},
		{"authoring-performance-wallet", "GET", "", "PerformanceAuthorWalletV1", 200, 4096},
		{"authoring-performance-result-body-read-queries", "POST", "PerformanceAuthorResultBodyReadQueryV1", "PerformanceAuthorResultBodyV1", 200, 1052672},
	} {
		t.Run(row.output, func(t *testing.T) {
			input := ""
			if row.input != "" {
				input = string(generationTransportFixture(t, row.input))
			}
			proof := generationTransportFixture(t, row.output)
			app := &appFixture{response: operations.PublicResponse{Status: row.status, Body: proof, Headers: map[string]string{"ETag": `"must-not-escape"`}}}
			h := handlerFixture(t, &authFixture{}, app)
			headers := map[string]string{"Idempotency-Key": "generation_transport_key_01"}
			response := request(h, row.method, "/api/dreamecho/v1/"+row.path, input, headers)
			if response.Code != row.status || response.Header().Get("ETag") != "" || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("valid bounded response or noETag failed", response.Code, response.Header())
			}
			app.response.Body = append([]byte(strings.Repeat(" ", row.limit)), proof...)
			response = request(h, row.method, "/api/dreamecho/v1/"+row.path, input, headers)
			if response.Code != 503 {
				t.Fatal("schema-valid oversized body escaped", response.Code)
			}
		})
	}
}
func TestPerformanceGenerationTransportActualAuthorRolePrecedesBodyLookup(t *testing.T) {
	apiRaw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "openapi", "public.openapi.json"))
	if e != nil {
		t.Fatal(e)
	}
	var api struct {
		Paths map[string]map[string]struct {
			ID string `json:"operationId"`
		}
	}
	if json.Unmarshal(apiRaw, &api) != nil {
		t.Fatal("contract")
	}
	count := 0
	for path, methods := range api.Paths {
		for method, op := range methods {
			if !strings.HasPrefix(op.ID, "createAuthoringPerformanceOperation") && !strings.Contains(path, "authoring-performance-operation") && !strings.Contains(path, "authoring-performance-cancellation") && !strings.Contains(path, "authoring-performance-result-body") && !strings.Contains(path, "authoring-performance-wallet") && !strings.Contains(path, "authoring-performance-generation-readiness") {
				continue
			}
			path = strings.ReplaceAll(path, "{operationId}", "de_perfop_"+strings.Repeat("0", 26))
			auth := &authFixture{err: identity.ErrForbidden}
			app := &appFixture{}
			h := handlerFixture(t, auth, app)
			response := request(h, strings.ToUpper(method), path, "{}", nil)
			if response.Code != 403 || auth.role != "AUTHOR" || app.calls != 0 {
				t.Fatal(op.ID, response.Code, auth.role, app.calls)
			}
			count++
		}
	}
	if count != 9 {
		t.Fatal("new route role coverage drift", count)
	}
}
