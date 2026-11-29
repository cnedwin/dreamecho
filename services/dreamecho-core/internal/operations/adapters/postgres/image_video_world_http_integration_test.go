//go:build integration

package postgres_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestImageVideoWorldBackgroundRealHTTPRuntime(t *testing.T) {
	visualGeneratedPNGScenarioForTarget(t, true, func(_ *core.ImageVideoExecutionService, _ *productionAuthorRegistryFixture, _ domain.ImageVideoOriginal, handler http.Handler, token string, target, _ map[string]any, assetID string, _, _, _ []byte, snapshot, adoptionState func() string, calls *atomic.Int32) {
		send := func(candidate map[string]any) *httptest.ResponseRecorder {
			body, err := json.Marshal(map[string]any{"schemaVersion": "2", "target": candidate, "slot": "background"})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/dreamecho/v2/image-video/author/adopted-visuals", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			return w
		}
		clone := func() map[string]any {
			c := map[string]any{}
			for k, v := range target {
				c[k] = v
			}
			return c
		}
		finance, adopted := snapshot(), adoptionState()
		first := send(target)
		second := send(target)
		if first.Code != http.StatusOK || first.Body.String() != second.Body.String() {
			t.Fatal("repeat world read differs")
		}
		other := clone()
		other["sceneId"] = "de_scene_00000000000000000000000002"
		response := send(other)
		var view map[string]any
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &view) != nil || view["kind"] != "unbound" || view["bindingVersion"] != float64(0) || bytes.Contains(response.Body.Bytes(), []byte(assetID)) {
			t.Fatalf("other saved scene read: %d %s", response.Code, response.Body.String())
		}
		invalid := clone()
		invalid["sceneId"] = "de_scene_00000000000000000000000003"
		stale := clone()
		stale["revision"] = target["revision"].(float64) + 1
		for _, candidate := range []map[string]any{invalid, stale} {
			denied := send(candidate)
			if denied.Code < 400 || bytes.Contains(denied.Body.Bytes(), []byte(assetID)) {
				t.Fatalf("invalid world target allowed: %d %s", denied.Code, denied.Body.String())
			}
		}
		if snapshot() != finance || adoptionState() != adopted || calls.Load() != 1 {
			t.Fatal("world reads changed finance, dispatch, adoption, or vendor calls")
		}
	})
}
