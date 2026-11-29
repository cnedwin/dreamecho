//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func TestImageVideoGeneratedPNGSourceErasureRealHTTPRuntime(t *testing.T) {
	visualGeneratedPNGScenario(t, func(service *core.ImageVideoExecutionService, f *productionAuthorRegistryFixture, original domain.ImageVideoOriginal, handler http.Handler, token string, target, adoption map[string]any, assetID string, lease, png, firstAdoption []byte, financial, adoptionState func() string, calls *atomic.Int32) {
		ctx := context.Background()
		scope := f.execution.scope
		immutable := func() string {
			t.Helper()
			var raw string
			err := f.execution.admin.QueryRow(ctx, `SELECT jsonb_build_array(
              (SELECT jsonb_build_array(state,task_json) FROM dreamecho_operations.image_video_execution_jobs WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),
              (SELECT jsonb_build_array(asset_json,terminal_hash) FROM dreamecho_operations.image_video_execution_assets WHERE (tenant_id,principal_id,region,operation_id,asset_id)=($1,$2,$3,$4,$5)),
              (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE tenant_id=$1),
              (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_billing_invoice_bindings x WHERE tenant_id=$1),
              (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.cost_disputes x WHERE tenant_id=$1))::text`, scope.TenantID, scope.PrincipalID, scope.Region, original.Receipt.OperationID, assetID).Scan(&raw)
			if err != nil {
				t.Fatal("immutable snapshot", err)
			}
			return raw
		}
		beforeFinance, beforeAdoption, beforeImmutable := financial(), adoptionState(), immutable()
		asset, ok := target["id"].(string)
		revision, revOK := target["revision"].(float64)
		if !ok || !revOK || asset == "" || revision < 1 {
			t.Fatal("missing source revision")
		}
		characters := content.NewCharacterService(contentDB.NewStore(), definition.NewDecoder(loadHTTPValidator(t)), nil)
		k, err := f.execution.within(func(tx context.Context) error {
			_, e := characters.EraseVersion(tx, content.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, content.CharacterErasureCommand{CharacterAssetID: asset, Revision: uint64(revision), ErasureID: typed("erasure", t.Name()+"visual")})
			return e
		})
		if err != nil || k != platform.Committed {
			t.Fatalf("source erasure knowledge=%v: %v", k, err)
		}
		request := func(method, path, key string, body any) *httptest.ResponseRecorder {
			var data []byte
			if body != nil {
				var e error
				data, e = json.Marshal(body)
				if e != nil {
					t.Fatal(e)
				}
			}
			req := httptest.NewRequest(method, "/api/dreamecho/v2/image-video/author/"+path, bytes.NewReader(data))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			if key != "" {
				req.Header.Set("Idempotency-Key", key)
			}
			if method == http.MethodGet {
				req.Header.Set("X-DreamEcho-Visual-Lease", base64.RawURLEncoding.EncodeToString(lease))
				req.Header.Set("Range", "bytes=0-32")
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			return w
		}
		var leaseView core.ImageVideoReadLease
		if json.Unmarshal(lease, &leaseView) != nil || !leaseView.ExpiresAt.After(time.Now()) {
			t.Fatal("old lease expired before erasure check")
		}
		next := map[string]any{}
		for key, value := range adoption {
			next[key] = value
		}
		next["expectedBindingVersion"] = 1
		checkDenied := func() {
			t.Helper()
			checks := []*httptest.ResponseRecorder{
				request(http.MethodGet, "assets/"+assetID+"/content", "", nil),
				request(http.MethodPost, "results", "", map[string]any{"schemaVersion": "2", "operationId": original.Receipt.OperationID}),
				request(http.MethodPost, "read-leases", "", map[string]any{"schemaVersion": "2", "assetId": assetID}),
				request(http.MethodPost, "adopted-visuals", "", map[string]any{"schemaVersion": "2", "target": target, "slot": "portrait"}),
				request(http.MethodPost, "adoptions", "visual_creator_erased_new_key", next),
			}
			for i, w := range checks {
				if w.Code < 400 || strings.HasPrefix(w.Header().Get("Content-Type"), "image/") || bytes.Contains(w.Body.Bytes(), png) || bytes.Contains(w.Body.Bytes(), []byte(assetID)) || bytes.Contains(w.Body.Bytes(), lease) {
					t.Fatalf("post-erasure request %d leaked or succeeded: HTTP %d", i, w.Code)
				}
			}
		}
		checkDenied()
		replay := request(http.MethodPost, "adoptions", "visual_creator_adoption_01", adoption)
		if replay.Code != http.StatusOK || !bytes.Equal(replay.Body.Bytes(), firstAdoption) {
			t.Fatalf("original adoption replay changed: HTTP %d", replay.Code)
		}
		if financial() != beforeFinance || adoptionState() != beforeAdoption || immutable() != beforeImmutable || calls.Load() != 1 {
			t.Fatal("erasure changed original financial, dispatch, adoption, asset or task identity")
		}
		if err := service.ErasePending(ctx, scope, 4); err != nil {
			t.Fatalf("physical erasure: %v", err)
		}
		var stages, assets, acks int
		readErased := func() {
			t.Helper()
			err := f.execution.admin.QueryRow(ctx, `SELECT
              (SELECT count(*) FROM dreamecho_operations.image_video_execution_stages WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4) AND state='erased'),
              (SELECT count(*) FROM dreamecho_operations.image_video_execution_assets WHERE (tenant_id,principal_id,region,operation_id,asset_id)=($1,$2,$3,$4,$5) AND lifecycle='erased'),
              (SELECT count(*) FROM dreamecho_operations.image_video_execution_erasure_acks a JOIN dreamecho_operations.image_video_execution_stages s USING(tenant_id,principal_id,region,provider_call_id) WHERE (s.tenant_id,s.principal_id,s.region,s.operation_id)=($1,$2,$3,$4))`, scope.TenantID, scope.PrincipalID, scope.Region, original.Receipt.OperationID, assetID).Scan(&stages, &assets, &acks)
			if err != nil || stages != 1 || assets != 1 || acks != 1 {
				t.Fatalf("physical erasure stages=%d assets=%d acks=%d: %v", stages, assets, acks, err)
			}
		}
		readErased()
		if err := service.ErasePending(ctx, scope, 4); err != nil {
			t.Fatalf("repeat physical erasure: %v", err)
		}
		readErased()
		checkDenied()
		if financial() != beforeFinance || adoptionState() != beforeAdoption || immutable() != beforeImmutable || calls.Load() != 1 {
			t.Fatal("physical erasure changed originals")
		}
	})
}
