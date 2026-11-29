//go:build integration

package postgres_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// This uses the registered backend, real Core admission/worker, Python Runtime,
// a local synthetic vendor and a real local asset store. No provider is billed.
func TestImageVideoGeneratedPNGRealHTTPRuntime(t *testing.T) {
	visualGeneratedPNGScenario(t, nil)
}

func visualGeneratedPNGScenario(t *testing.T, after func(*core.ImageVideoExecutionService, *productionAuthorRegistryFixture, domain.ImageVideoOriginal, http.Handler, string, map[string]any, map[string]any, string, []byte, []byte, []byte, func() string, func() string, *atomic.Int32)) {
	visualGeneratedPNGScenarioForTarget(t, false, after)
}

func visualGeneratedPNGScenarioForTarget(t *testing.T, world bool, after func(*core.ImageVideoExecutionService, *productionAuthorRegistryFixture, domain.ImageVideoOriginal, http.Handler, string, map[string]any, map[string]any, string, []byte, []byte, []byte, func() string, func() string, *atomic.Int32)) {
	var pngBody bytes.Buffer
	im := image.NewRGBA(image.Rect(0, 0, 512, 512))
	im.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&pngBody, im); err != nil {
		t.Fatal(err)
	}
	var vendorCalls atomic.Int32
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vendorCalls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/generate" {
			http.Error(w, "unexpected", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "complete", "mimeType": "image/png", "bodyBase64": base64.StdEncoding.EncodeToString(pngBody.Bytes())})
	}))
	defer vendor.Close()
	var target atomic.Value
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := target.Load()
		if v == nil {
			http.Error(w, "not ready", 503)
			return
		}
		httputil.NewSingleHostReverseProxy(v.(*url.URL)).ServeHTTP(w, r)
	}))
	defer proxy.Close()
	endpoint := proxy.URL + "/internal/dreamecho/v2/image-video-executions"
	endpointHash := performanceHash(performanceCanonical(t, map[string]any{"kind": "dreamecho.image_video.runtime.endpoint.v1", "endpoint": endpoint, "developmentLoopback": true}))
	hooks := &visualLoopHooks{endpoint: endpoint, endpointHash: endpointHash, worldBackground: world}
	slot := "portrait"
	if world {
		slot = "background"
	}
	if world {
		hooks.beforeAdmission = func(_ *core.ImageVideoExecutionService, _ *productionAuthorRegistryFixture, handler http.Handler, author *httpFixture, target map[string]any) bool {
			body, _ := json.Marshal(map[string]any{"schemaVersion": "2", "target": target, "slot": slot})
			req := httptest.NewRequest(http.MethodPost, "/api/dreamecho/v2/image-video/author/adopted-visuals", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+author.token)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			var view map[string]any
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &view) != nil || view["kind"] != "unbound" || view["bindingVersion"] != float64(0) {
				t.Fatalf("world before admission: %d %s", w.Code, w.Body.String())
			}
			return false
		}
	}
	hooks.backend = func(b domain.ImageVideoBackend, region string) {
		runtimeURL := visualImagePythonRuntime(t, vendor.URL, b, region)
		parsed, err := url.Parse(runtimeURL)
		if err != nil {
			t.Fatal(err)
		}
		target.Store(parsed)
	}
	var checked bool
	hooks.lockCheck = func(ctx context.Context, task domain.ImageVideoTask) error {
		if checked {
			return nil
		}
		checked = true
		tx, err := platform.Session(ctx)
		if err != nil {
			return err
		}
		witness, err := json.Marshal(map[string]any{"operationId": task.Receipt.OperationID, "serviceLogin": task.AssignedServiceLogin, "workerId": task.WorkerID, "assignmentId": task.AssignmentID, "writerId": task.WriterID, "fence": task.Fence, "controlVersion": task.ControlVersion, "authorityGeneration": task.AuthorityGeneration, "authorityEvidenceHash": task.WriterEvidenceHash})
		if err != nil {
			return err
		}
		args := []any{task.Scope.TenantID, task.Scope.PrincipalID, task.Scope.Region, task.Receipt.OperationID, string(witness)}
		guard := `SELECT dreamecho_operations.require_author_editor_execution_claim($1,$2,$3,$4,$5::jsonb)`
		if _, err = tx.Exec(ctx, guard, args...); err != nil {
			return fmt.Errorf("real visual claim rejected: %w", err)
		}
		var original string
		if err = tx.QueryRow(ctx, `SELECT current_setting('dreamecho.visual_execution.claim',true)`).Scan(&original); err != nil {
			return err
		}
		var claim map[string]any
		if err = json.Unmarshal([]byte(original), &claim); err != nil {
			return err
		}
		cases := []string{"missing", "operationId", "taskId", "claimId", "leaseEpoch", "taskVersion", "leaseUntil"}
		for _, field := range cases {
			changed := map[string]any{}
			for k, v := range claim {
				changed[k] = v
			}
			value := ""
			if field != "missing" {
				if field == "leaseEpoch" || field == "taskVersion" {
					changed[field] = float64(0)
				} else if field == "leaseUntil" {
					changed[field] = "2000-01-01T00:00:00Z"
				} else {
					changed[field] = "invalid"
				}
				raw, e := json.Marshal(changed)
				if e != nil {
					return e
				}
				value = string(raw)
			}
			if _, err = tx.Exec(ctx, `SAVEPOINT visual_claim_negative`); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `SELECT set_config('dreamecho.visual_execution.claim',$1,true)`, value); err != nil {
				return err
			}
			_, denied := tx.Exec(ctx, guard, args...)
			if _, err = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT visual_claim_negative`); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `RELEASE SAVEPOINT visual_claim_negative`); err != nil {
				return err
			}
			var pgErr *pgconn.PgError
			if !errors.As(denied, &pgErr) || pgErr.Code != "42501" {
				return fmt.Errorf("visual claim %s accepted or wrong error: %v", field, denied)
			}
		}
		if _, err = tx.Exec(ctx, guard, args...); err != nil {
			return fmt.Errorf("real visual claim not restored: %w", err)
		}
		return nil
	}
	hooks.admitted = func(s *core.ImageVideoExecutionService, f *productionAuthorRegistryFixture, original domain.ImageVideoOriginal, handler http.Handler, token string, target map[string]any) {
		if vendorCalls.Load() != 0 {
			t.Fatal("vendor contacted before worker")
		}
		if err := s.Drain(context.Background(), f.execution.scope, 1); err != nil {
			t.Fatalf("visual worker: %v", err)
		}
		if !checked {
			t.Fatal("visual claim negative checks were not executed")
		}
		if vendorCalls.Load() != 1 {
			t.Fatalf("vendor calls: %d", vendorCalls.Load())
		}
		var state string
		err := f.execution.admin.QueryRow(context.Background(), `SELECT state FROM dreamecho_operations.image_video_execution_jobs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`, f.execution.scope.TenantID, f.execution.scope.PrincipalID, f.execution.scope.Region, original.Receipt.OperationID).Scan(&state)
		if err != nil || state != "DONE" {
			t.Fatalf("visual terminal state=%s: %v", state, err)
		}
		post := func(path, key string, body any) *httptest.ResponseRecorder {
			raw, e := json.Marshal(body)
			if e != nil {
				t.Fatal(e)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/dreamecho/v2/image-video/author/"+path, bytes.NewReader(raw))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			if key != "" {
				req.Header.Set("Idempotency-Key", key)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("%s HTTP %d: %s", path, w.Code, w.Body.String())
			}
			return w
		}
		result := post("results", "", map[string]any{"schemaVersion": "2", "operationId": original.Receipt.OperationID})
		var resultBody map[string]any
		if json.Unmarshal(result.Body.Bytes(), &resultBody) != nil {
			t.Fatal("result decode")
		}
		payload, ok := resultBody["payload"].(map[string]any)
		if !ok {
			t.Fatal("missing result payload")
		}
		asset, ok := payload["asset"].(map[string]any)
		if !ok {
			t.Fatal("missing result asset")
		}
		assetID, ok := asset["assetId"].(string)
		if !ok {
			t.Fatal("missing asset ID")
		}
		var persistedRaw []byte
		var persistedTerminal, held, captured string
		var terminalCount, dispatchCount int
		scope := f.execution.scope
		err = f.execution.admin.QueryRow(context.Background(), `SELECT a.asset_json,a.terminal_hash,m.held_units::text,m.captured_units::text,
          (SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id)),
          (SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id))
          FROM dreamecho_operations.image_video_execution_assets a JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id)
          WHERE (a.tenant_id,a.principal_id,a.region,a.operation_id,a.asset_id)=($1,$2,$3,$4,$5) AND a.lifecycle='active'`, scope.TenantID, scope.PrincipalID, scope.Region, original.Receipt.OperationID, assetID).Scan(&persistedRaw, &persistedTerminal, &held, &captured, &terminalCount, &dispatchCount)
		if err != nil || held != "0" || captured != "7" || terminalCount != 1 || dispatchCount != 1 {
			t.Fatalf("terminal finance held=%s captured=%s terminals=%d dispatch=%d: %v", held, captured, terminalCount, dispatchCount, err)
		}
		var persisted domain.ImageVideoProducedAsset
		if json.Unmarshal(persistedRaw, &persisted) != nil || persisted.TerminalHash != persistedTerminal || resultBody["terminalContentHash"] != persistedTerminal || persisted.Reference.ContentHash != digest(string(pngBody.Bytes())) {
			t.Fatal("persisted terminal or PNG hash mismatch")
		}
		rawRef, _ := json.Marshal(persisted.Reference)
		var expectedRef map[string]any
		_ = json.Unmarshal(rawRef, &expectedRef)
		if performanceCanonical(t, asset) != performanceCanonical(t, expectedRef) || performanceCanonical(t, payload) != performanceCanonical(t, json.RawMessage(persisted.CanonicalPayloadJSON)) {
			t.Fatal("public result differs from persisted asset/payload")
		}
		snapshot := func() string {
			t.Helper()
			var raw string
			e := f.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array(
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.accounts x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_entries x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservation_anchors x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_holds x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_money_reservations x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_quota_buckets x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_quota_allocations x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_dispatches x WHERE (tenant_id,principal_id,region)=($1,$2,$3)))::text`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&raw)
			if e != nil {
				t.Fatal("ledger/dispatch snapshot", e)
			}
			return raw
		}
		beforeRead := snapshot()
		lease := post("read-leases", "", map[string]any{"schemaVersion": "2", "assetId": assetID})
		req := httptest.NewRequest(http.MethodGet, "/api/dreamecho/v2/image-video/author/assets/"+assetID+"/content", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-DreamEcho-Visual-Lease", base64.RawURLEncoding.EncodeToString(lease.Body.Bytes()))
		req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", pngBody.Len()-1))
		content := httptest.NewRecorder()
		handler.ServeHTTP(content, req)
		if content.Code != http.StatusPartialContent || !bytes.Equal(content.Body.Bytes(), pngBody.Bytes()) {
			t.Fatalf("generated bytes HTTP %d length %d", content.Code, content.Body.Len())
		}
		query := map[string]any{"schemaVersion": "2", "target": target, "slot": slot}
		unbound := post("adopted-visuals", "", query)
		var unboundView map[string]any
		if json.Unmarshal(unbound.Body.Bytes(), &unboundView) != nil || unboundView["kind"] != "unbound" || unboundView["bindingVersion"] != float64(0) || len(unboundView) != 3 {
			t.Fatal("unexpected unbound adopted visual")
		}
		head := post("adoption-heads", "", map[string]any{"schemaVersion": "2", "target": target, "slot": slot})
		var h map[string]any
		if json.Unmarshal(head.Body.Bytes(), &h) != nil || h["bindingVersion"] != float64(0) {
			t.Fatalf("unexpected adoption head: %s", head.Body.String())
		}
		adoption := map[string]any{"schemaVersion": "2", "operationId": original.Receipt.OperationID, "asset": asset, "target": target, "slot": slot, "expectedBindingVersion": h["bindingVersion"]}
		if snapshot() != beforeRead {
			t.Fatal("read changed ledger or dispatch")
		}
		first := post("adoptions", "visual_creator_adoption_01", adoption)
		replay := post("adoptions", "visual_creator_adoption_01", adoption)
		if first.Body.String() != replay.Body.String() {
			t.Fatal("adoption replay differs")
		}
		var receipt domain.ImageVideoAdoptionReceipt
		if json.Unmarshal(first.Body.Bytes(), &receipt) != nil || receipt.BindingVersion != 1 || receipt.Request.OperationID != original.Receipt.OperationID || receipt.Request.Asset != persisted.Reference || receipt.Request.Slot != slot || performanceCanonical(t, json.RawMessage(receipt.Request.Target)) != performanceCanonical(t, target) || performanceCanonical(t, json.RawMessage(receipt.ResultSource)) != performanceCanonical(t, json.RawMessage(persisted.ResultSourceJSON)) {
			t.Fatal("adoption receipt identity or lineage mismatch")
		}
		bound := post("adopted-visuals", "", query)
		var boundView struct {
			Kind           string                    `json:"kind"`
			BindingVersion uint64                    `json:"bindingVersion"`
			Result         core.ImageVideoResultView `json:"result"`
		}
		if json.Unmarshal(bound.Body.Bytes(), &boundView) != nil || boundView.Kind != "bound" || boundView.BindingVersion != 1 || boundView.Result.OperationID != original.Receipt.OperationID || performanceCanonical(t, boundView.Result.Payload) != performanceCanonical(t, payload) || snapshot() != beforeRead || vendorCalls.Load() != 1 {
			t.Fatal("bound adopted visual identity or read-only invariant mismatch")
		}
		root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		fixture := filepath.Join(root, "work", "full-code-wave", "adopted-visual-display", "actual-bound-view.json")
		if world {
			fixture = filepath.Join(root, "work", "full-code-wave", "adopted-world-visual", "actual-bound-view.json")
		}
		if err := os.MkdirAll(filepath.Dir(fixture), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fixture, bound.Body.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(fixture, 0600); err != nil {
			t.Fatal(err)
		}
		otherSlot := post("adopted-visuals", "", map[string]any{"schemaVersion": "2", "target": target, "slot": "motion"})
		var otherView map[string]any
		if json.Unmarshal(otherSlot.Body.Bytes(), &otherView) != nil || otherView["kind"] != "unbound" || otherView["bindingVersion"] != float64(0) || len(otherView) != 3 {
			t.Fatal("different slot exposed adopted visual")
		}
		unauthorizedBody, _ := json.Marshal(query)
		unauthorizedRequest := httptest.NewRequest(http.MethodPost, "/api/dreamecho/v2/image-video/author/adopted-visuals", bytes.NewReader(unauthorizedBody))
		unauthorizedRequest.Header.Set("Content-Type", "application/json")
		unauthorized := httptest.NewRecorder()
		handler.ServeHTTP(unauthorized, unauthorizedRequest)
		if unauthorized.Code < 400 || bytes.Contains(unauthorized.Body.Bytes(), []byte(assetID)) {
			t.Fatal("unauthorized adopted visual read succeeded or leaked asset")
		}
		var adoptions, heads int
		var version, revision int64
		var sourceID, storedAsset string
		headTable := "dreamecho_content.character_heads"
		headID := "character_asset_id"
		headRevision := "revision"
		if world {
			headTable, headID, headRevision = "dreamecho_content.draft_heads", "package_id", "head_revision"
		}
		err = f.execution.admin.QueryRow(context.Background(), `SELECT
         (SELECT count(*) FROM dreamecho_content.image_video_adoptions WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT count(*) FROM dreamecho_content.image_video_adoption_heads WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT binding_version FROM dreamecho_content.image_video_adoption_heads WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT `+headRevision+` FROM `+headTable+` WHERE (tenant_id,principal_id,region,`+headID+`)=($1,$2,$3,$4)),
         (SELECT result_source_id FROM dreamecho_content.image_video_adoptions WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT asset_id FROM dreamecho_content.image_video_adoptions WHERE (tenant_id,principal_id,region)=($1,$2,$3))`, scope.TenantID, scope.PrincipalID, scope.Region, target["id"]).Scan(&adoptions, &heads, &version, &revision, &sourceID, &storedAsset)
		var source map[string]any
		if json.Unmarshal(persisted.ResultSourceJSON, &source) != nil || err != nil || adoptions != 1 || heads != 1 || version != 1 || float64(revision) != target["revision"] || sourceID != source["sourceId"] || storedAsset != assetID {
			t.Fatalf("adoption persisted identity/head/target: %d %d %d %d %v", adoptions, heads, version, revision, err)
		}
		adoptionState := func() string {
			t.Helper()
			var raw string
			e := f.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_content.image_video_adoptions x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_content.image_video_adoption_heads x WHERE (tenant_id,principal_id,region)=($1,$2,$3)))::text`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&raw)
			if e != nil {
				t.Fatal(e)
			}
			return raw
		}
		beforeNegative := adoptionState()
		conflict := func(key string, expected float64) {
			t.Helper()
			body := map[string]any{}
			for k, v := range adoption {
				body[k] = v
			}
			body["expectedBindingVersion"] = expected
			raw, e := json.Marshal(body)
			if e != nil {
				t.Fatal(e)
			}
			request := httptest.NewRequest(http.MethodPost, "/api/dreamecho/v2/image-video/author/adoptions", bytes.NewReader(raw))
			request.Header.Set("Authorization", "Bearer "+token)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", key)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, request)
			if w.Code != http.StatusConflict {
				t.Fatalf("adoption conflict HTTP %d: %s", w.Code, w.Body.String())
			}
		}
		conflict("visual_creator_adoption_01", 1)
		conflict("visual_creator_adoption_02", 0)
		for _, field := range []string{"assetId", "contentHash", "resultHash"} {
			var v map[string]any
			if json.Unmarshal(lease.Body.Bytes(), &v) != nil {
				t.Fatal("lease decode")
			}
			a := v["asset"].(map[string]any)
			switch field {
			case "assetId":
				a[field] = typed("asset", t.Name()+"different")
			case "contentHash":
				a[field] = digest(t.Name() + "different-content")
			case "resultHash":
				v[field] = digest(t.Name() + "different-result")
			}
			raw, e := json.Marshal(v)
			if e != nil {
				t.Fatal(e)
			}
			request := httptest.NewRequest(http.MethodGet, "/api/dreamecho/v2/image-video/author/assets/"+assetID+"/content", nil)
			request.Header.Set("Authorization", "Bearer "+token)
			request.Header.Set("X-DreamEcho-Visual-Lease", base64.RawURLEncoding.EncodeToString(raw))
			request.Header.Set("Range", fmt.Sprintf("bytes=0-%d", pngBody.Len()-1))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, request)
			if w.Code != http.StatusForbidden || strings.HasPrefix(w.Header().Get("Content-Type"), "image/") || bytes.Contains(w.Body.Bytes(), pngBody.Bytes()) {
				t.Fatalf("tampered %s lease HTTP %d", field, w.Code)
			}
		}
		if adoptionState() != beforeNegative {
			t.Fatal("negative requests changed adoption or head")
		}
		if snapshot() != beforeRead || vendorCalls.Load() != 1 {
			t.Fatal("adoption or replay changed ledger/dispatch or invoked vendor")
		}
		if after != nil {
			after(s, f, original, handler, token, target, adoption, assetID, lease.Body.Bytes(), pngBody.Bytes(), first.Body.Bytes(), snapshot, adoptionState, &vendorCalls)
		}

	}
	imageVideoCreatorQuoteAndAdmission(t, hooks)
}

func visualImagePythonRuntime(t *testing.T, vendor string, b domain.ImageVideoBackend, region string) string {
	return visualImagePythonRuntimeWithin(t, vendor, b, region, 90*time.Second)
}

func visualImagePythonRuntimeWithin(t *testing.T, vendor string, b domain.ImageVideoBackend, region string, lifetime time.Duration) string {
	return visualImagePythonRuntimeWithCapability(t, vendor, b, region, "ugc_image", lifetime)
}

func visualImagePythonRuntimeWithCapability(t *testing.T, vendor string, b domain.ImageVideoBackend, region, capability string, lifetime time.Duration) string {
	t.Helper()
	if capability != "ugc_image" && capability != "story_image" {
		t.Fatal("explicit image capability required")
	}
	if lifetime < 5*time.Second || lifetime > 480*time.Second {
		t.Fatal("bounded owned image Runtime lifetime required")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	provider, python := os.Getenv("DREAMECHO_AUTHOR_PROVIDER_TEST_ROOT"), os.Getenv("DREAMECHO_RUNTIME_TEST_PYTHON")
	if provider == "" || python == "" {
		t.Fatal("frozen Runtime/Python required")
	}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	script := `import os,sys,json
if any(k.upper().startswith(('DREAMECHO_','PG','AWS_','OPENAI_','ANTHROPIC_','AZURE_')) for k in os.environ): raise SystemExit(2)
from pathlib import Path
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters.image_video_execution import HttpImageVideoConfig,HttpImageVideoProvider
from dreamecho_agent_runtime.execution.image_video_execution import ImageVideoRuntimeHTTPConfig,ImageVideoRuntimeBinding,create_image_video_server
b=json.loads(sys.argv[3]); m=b['Model']
v=CanonicalValidator(Path(sys.argv[1])/'contracts/json-schema/dreamecho.schema.json')
p=HttpImageVideoProvider(HttpImageVideoConfig(provider_identity=m['providerIdentity'],generation_endpoint=sys.argv[2]+'/generate',poll_endpoint=sys.argv[2]+'/poll',model=m['providerModelKey'],provider_profile_key=m['providerProfileKey'],credential_reference='owned-secret',capability=sys.argv[5],timeout_seconds=5,development_loopback=True),resolve_secret=lambda _: 'synthetic-secret')
binding=ImageVideoRuntimeBinding(provider=p,configuration_hash=m['configurationHash'],physical_binding_hash=m['physicalBindingHash'],deployment_id=m['deploymentId'],deployment_revision=m['deploymentRevision'],region=sys.argv[4])
s=create_image_video_server(config=ImageVideoRuntimeHTTPConfig(host='127.0.0.1',port=0,mode='development-loopback',service_bearer='b'*32,authorization_hmac_key=b'k'*32),bindings={m['providerProfileKey']:binding},validator=v)
print(s.server_address[1],flush=True)
s.serve_forever()
`
	ctx, cancel := context.WithTimeout(context.Background(), lifetime)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, python, "-X", "utf8", "-u", "-c", script, root, vendor, string(raw), region, capability)
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(key) {
		case "PATH", "SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "TEMP", "TMP", "USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE", "TZ":
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "PYTHONPATH="+filepath.Join(provider, "services/dreamecho-agent-runtime/src"), "PYTHONDONTWRITEBYTECODE=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	ports := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			ports <- scanner.Text()
		} else {
			ports <- ""
		}
	}()
	select {
	case port := <-ports:
		if port == "" {
			t.Fatal("image Runtime unavailable")
		}
		return "http://127.0.0.1:" + port
	case <-time.After(5 * time.Second):
		t.Fatal("image Runtime startup timeout")
	}
	return ""
}
