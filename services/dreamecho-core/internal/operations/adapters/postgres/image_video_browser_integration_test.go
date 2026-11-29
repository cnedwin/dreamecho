//go:build integration && !dreamecho_engineering

package postgres_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"dreamecho.local/core/internal/operations/adapters/composition"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	transport "dreamecho.local/core/internal/operations/transport/http"
)

// The active manifest is exclusively created, contains no bearer, and the done
// signal must contain its target ID. Neither a pre-existing manifest nor a
// foreign done signal is removed by this test.
func TestImageVideoConnectedStudioBrowserActualPostgres(t *testing.T) {
	visualConnectedStudioBrowser(t, false)
}

func TestImageVideoWorldBackgroundConnectedStudioBrowserActualPostgres(t *testing.T) {
	visualConnectedStudioBrowser(t, true)
}

func visualConnectedStudioBrowser(t *testing.T, worldBackground bool) {
	var pngBody bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 512, 512))
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			c := color.RGBA{R: 240, G: 120, B: 40, A: 255}
			if (x < 256) != (y < 256) {
				c = color.RGBA{R: 20, G: 90, B: 200, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	if err := png.Encode(&pngBody, img); err != nil {
		t.Fatal(err)
	}
	var vendorCalls atomic.Int32
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := vendorCalls.Add(1)
		if n > 1 || r.Method != http.MethodPost || r.URL.Path != "/generate" {
			http.Error(w, "unexpected vendor request", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "complete", "mimeType": "image/png", "bodyBase64": base64.StdEncoding.EncodeToString(pngBody.Bytes())})
	}))
	defer vendor.Close()
	var runtimeTarget atomic.Value
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := runtimeTarget.Load()
		if v == nil {
			http.Error(w, "not ready", 503)
			return
		}
		httputil.NewSingleHostReverseProxy(v.(*url.URL)).ServeHTTP(w, r)
	}))
	defer proxy.Close()
	endpoint := proxy.URL + "/internal/dreamecho/v2/image-video-executions"
	hooks := &visualLoopHooks{endpoint: endpoint, endpointHash: performanceHash(performanceCanonical(t, map[string]any{"kind": "dreamecho.image_video.runtime.endpoint.v1", "endpoint": endpoint, "developmentLoopback": true}))}
	hooks.worldBackground = worldBackground
	hooks.backend = func(b domain.ImageVideoBackend, region string) {
		// The browser scenario has its own 220-second bound. Its Runtime must
		// survive that window and is still cancelled and joined by test cleanup.
		u, e := url.Parse(visualImagePythonRuntimeWithin(t, vendor.URL, b, region, 240*time.Second))
		if e != nil {
			t.Fatal(e)
		}
		runtimeTarget.Store(u)
	}
	hooks.beforeAdmission = func(service *core.ImageVideoExecutionService, f *productionAuthorRegistryFixture, visual http.Handler, author *httpFixture, target map[string]any) bool {
		root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		control := filepath.Join(root, "work", "full-code-wave", "visual-connected-browser")
		if worldBackground {
			control = filepath.Join(root, "work", "full-code-wave", "adopted-world-visual")
		}
		if err := os.MkdirAll(control, 0700); err != nil {
			t.Fatal(err)
		}
		active, done := filepath.Join(control, "active.json"), filepath.Join(control, "done.signal")
		if _, err := os.Stat(done); !os.IsNotExist(err) {
			t.Fatal("done signal already exists or inaccessible")
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		host := listener.Addr().String()
		player := "127.0.0.1:1"
		if host == player {
			player = "127.0.0.1:2"
		}
		bootstrap, err := json.Marshal(map[string]any{"kind": "authoring", "principalId": f.execution.scope.PrincipalID, "sessionEpoch": 19, "accessToken": author.token})
		if err != nil {
			t.Fatal(err)
		}
		scope := f.execution.scope
		snapshot := func() (string, error) {
			var raw string
			e := f.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array(
   (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.accounts x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_entries x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_money_reservations x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_dispatches x WHERE (tenant_id,principal_id,region)=($1,$2,$3)))::text`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&raw)
			return raw, e
		}
		var mu sync.Mutex
		var beforeRead string
		var snapshotErr error
		api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, transport.ImageVideoExecutionPrefix) {
				if strings.Contains(r.URL.Path, "/results") || strings.Contains(r.URL.Path, "/read-leases") || strings.Contains(r.URL.Path, "/adoption") {
					mu.Lock()
					if beforeRead == "" && snapshotErr == nil {
						beforeRead, snapshotErr = snapshot()
					}
					mu.Unlock()
				}
				visual.ServeHTTP(w, r)
				return
			}
			author.handler.ServeHTTP(w, r)
		})
		studio, err := composition.NewDevelopmentStudioHostHandler(composition.DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: host, PlayerHost: player, StudioDirectory: filepath.Join(root, "apps", "dreamecho-studio", "dist"), BootstrapJSON: bootstrap, API: api})
		if err != nil {
			t.Fatal(err)
		}
		server := &http.Server{Handler: studio, ReadHeaderTimeout: 5 * time.Second}
		serveDone := make(chan error, 1)
		go func() { serveDone <- server.Serve(listener) }()
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Shutdown(ctx)
			<-serveDone
		}()
		targetID, ok := target["id"].(string)
		if !ok {
			t.Fatal("target ID missing")
		}
		manifestFields := map[string]string{"url": "http://" + host, "syntheticCharacterId": targetID}
		if worldBackground {
			sceneID, valid := target["sceneId"].(string)
			if !valid || sceneID == "" {
				t.Fatal("world scene ID missing")
			}
			manifestFields = map[string]string{"url": "http://" + host, "syntheticWorldId": targetID, "sceneId": sceneID}
		}
		manifest, _ := json.Marshal(manifestFields)
		file, err := os.OpenFile(active, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal("active manifest must not already exist:", err)
		}
		if _, err = file.Write(manifest); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err = file.Close(); err != nil {
			t.Fatal(err)
		}
		defer func() {
			b, e := os.ReadFile(active)
			if e == nil && bytes.Equal(b, manifest) {
				_ = os.Remove(active)
			}
			b, e = os.ReadFile(done)
			if e == nil && strings.TrimSpace(string(b)) == targetID {
				_ = os.Remove(done)
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 220*time.Second)
		defer cancel()
		workerDone := make(chan error, 1)
		go func() {
			ticker := time.NewTicker(300 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					workerDone <- nil
					return
				case <-ticker.C:
					if e := service.Drain(ctx, scope, 1); e != nil {
						workerDone <- e
						return
					}
				}
			}
		}()
		var workerErr error
		waiting := true
		for waiting {
			select {
			case <-ctx.Done():
				workerErr = fmt.Errorf("browser signal deadline: %w", ctx.Err())
				waiting = false
			case e := <-workerDone:
				workerErr = fmt.Errorf("worker stopped: %v", e)
				workerDone = nil
				waiting = false
			case <-time.After(200 * time.Millisecond):
				b, e := os.ReadFile(done)
				if e == nil {
					if strings.TrimSpace(string(b)) != targetID {
						workerErr = fmt.Errorf("foreign done signal")
					}
					waiting = false
				} else if !os.IsNotExist(e) {
					workerErr = e
					waiting = false
				}
			}
		}
		cancel()
		if workerDone != nil {
			if e := <-workerDone; e != nil && !errors.Is(e, context.Canceled) && workerErr == nil {
				workerErr = e
			}
		}
		if workerErr != nil {
			t.Fatal(workerErr)
		}
		var jobs, terminals, dispatches, adoptions, heads int
		var state, held, captured, assetID, sourceID, storedAsset, storedSource string
		var version, revision int64
		var raw []byte
		revisionQuery := `SELECT revision FROM dreamecho_content.character_heads WHERE (tenant_id,principal_id,region,character_asset_id)=($1,$2,$3,$4)`
		if worldBackground {
			revisionQuery = `SELECT head_revision FROM dreamecho_content.draft_heads WHERE (tenant_id,principal_id,region,package_id)=($1,$2,$3,$4)`
		}
		if err := f.execution.admin.QueryRow(context.Background(), revisionQuery, scope.TenantID, scope.PrincipalID, scope.Region, targetID).Scan(&revision); err != nil {
			t.Fatal("current target revision", err)
		}
		err = f.execution.admin.QueryRow(context.Background(), `SELECT
   (SELECT count(*) FROM dreamecho_operations.image_video_execution_jobs WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   j.state,m.held_units::text,m.captured_units::text,a.asset_json,a.asset_id,
   (SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT count(*) FROM dreamecho_content.image_video_adoptions WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT count(*) FROM dreamecho_content.image_video_adoption_heads WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT binding_version FROM dreamecho_content.image_video_adoption_heads WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT result_source_id FROM dreamecho_content.image_video_adoptions WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
   (SELECT asset_id FROM dreamecho_content.image_video_adoptions WHERE (tenant_id,principal_id,region)=($1,$2,$3))
   FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_operations.image_video_execution_assets a USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) WHERE (j.tenant_id,j.principal_id,j.region)=($1,$2,$3) AND a.lifecycle='active'`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&jobs, &state, &held, &captured, &raw, &assetID, &terminals, &dispatches, &adoptions, &heads, &version, &storedSource, &storedAsset)
		var persisted domain.ImageVideoProducedAsset
		var source map[string]any
		if err != nil || json.Unmarshal(raw, &persisted) != nil || json.Unmarshal(persisted.ResultSourceJSON, &source) != nil {
			t.Fatalf("terminal/adoption query: %v", err)
		}
		sourceID, _ = source["sourceId"].(string)
		if vendorCalls.Load() != 1 || jobs != 1 || state != "DONE" || held != "0" || captured != "7" || terminals != 1 || dispatches != 1 || adoptions != 1 || heads != 1 || version != 1 || float64(revision) != target["revision"] || sourceID == "" || sourceID != storedSource || assetID != storedAsset || persisted.Reference.ContentHash != digest(string(pngBody.Bytes())) {
			t.Fatalf("unexpected browser outcome calls=%d jobs=%d state=%s held=%s captured=%s terminal=%d dispatch=%d adoptions=%d heads=%d", vendorCalls.Load(), jobs, state, held, captured, terminals, dispatches, adoptions, heads)
		}
		var adoptionRaw []byte
		if err := f.execution.admin.QueryRow(context.Background(), `SELECT receipt_json FROM dreamecho_content.image_video_adoptions WHERE (tenant_id,principal_id,region)=($1,$2,$3)`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&adoptionRaw); err != nil {
			t.Fatal("exact saved binding receipt", err)
		}
		var adoption domain.ImageVideoAdoptionReceipt
		expectedSlot := "portrait"
		if worldBackground {
			expectedSlot = "background"
		}
		if json.Unmarshal(adoptionRaw, &adoption) != nil || adoption.Request.Slot != expectedSlot || performanceCanonical(t, json.RawMessage(adoption.Request.Target)) != performanceCanonical(t, target) || adoption.Request.Asset != persisted.Reference || performanceCanonical(t, json.RawMessage(adoption.ResultSource)) != performanceCanonical(t, json.RawMessage(persisted.ResultSourceJSON)) {
			t.Fatal("browser adoption target/slot/asset/lineage mismatch")
		}
		mu.Lock()
		initial, initialErr := beforeRead, snapshotErr
		mu.Unlock()
		final, err := snapshot()
		if initialErr != nil || err != nil || initial == "" || initial != final {
			t.Fatalf("read/adoption altered financial or dispatch state: %v %v", initialErr, err)
		}
		return true
	}
	imageVideoCreatorQuoteAndAdmission(t, hooks)
}
