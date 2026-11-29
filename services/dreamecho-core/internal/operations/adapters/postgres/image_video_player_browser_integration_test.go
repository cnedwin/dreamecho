//go:build integration && !dreamecho_engineering

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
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

// The only generated media comes from the local, synthetic PNG runtime.
func TestImageVideoPlayerOriginalRecoveryBrowserActualPostgres(t *testing.T) {
	visualPlayerOriginalRecoveryBrowser(t, false)
}

func TestImageVideoPlayerCrossDeviceBrowserActualPostgres(t *testing.T) {
	visualPlayerOriginalRecoveryBrowser(t, true)
}

func visualPlayerOriginalRecoveryBrowser(t *testing.T, crossDevice bool) {
	runtimeLife := 240 * time.Second
	browserLife := 220 * time.Second
	if crossDevice {
		runtimeLife = 480 * time.Second
		browserLife = 420 * time.Second
	}
	playerVisualGeneratedPNGScenarioWithin(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, visual http.Handler, plan, selector map[string]any, calls *atomic.Int32, png []byte, story func() string) bool {
		root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		control := filepath.Join(root, "work", "full-code-wave", "player-original-recovery")
		if crossDevice {
			control = filepath.Join(root, "work", "full-code-wave", "player-cross-device-recovery")
		}
		if err := os.MkdirAll(control, 0700); err != nil {
			t.Fatal(err)
		}
		active, done := filepath.Join(control, "active.json"), filepath.Join(control, "done.signal")
		committed := filepath.Join(control, "committed.json")
		grant := privatePlaytestGrantID(turn.grant)
		if _, err := os.Stat(done); !os.IsNotExist(err) {
			t.Fatal("done signal already exists or inaccessible")
		}
		if _, err := os.Stat(committed); !os.IsNotExist(err) {
			t.Fatal("committed marker already exists or inaccessible")
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		host := listener.Addr().String()
		bootstrap, _ := json.Marshal(map[string]any{"principalId": turn.fixture.playerScope.PrincipalID, "sessionEpoch": 23, "accessToken": player.token, "contentHash": turn.fixture.starterHash})
		scope := domain.Scope{TenantID: turn.fixture.playerScope.TenantID, PrincipalID: turn.fixture.playerScope.PrincipalID, Region: turn.fixture.playerScope.Region}
		originalStory := story()
		snapshot := func() (string, error) {
			var raw string
			err := registry.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array(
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
			return raw, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), browserLife)
		defer cancel()
		var creates, quotes, reloads, inspections, ranges atomic.Int32
		var recoveryQueries, quotesAtAdmission atomic.Int32
		var once sync.Once
		var mu sync.Mutex
		var firstOriginal domain.ImageVideoOriginal
		var firstSnapshot string
		var asyncErr error
		var committedBytes []byte
		t.Cleanup(func() {
			mu.Lock()
			own := bytes.Clone(committedBytes)
			mu.Unlock()
			if b, e := os.ReadFile(committed); own != nil && e == nil && bytes.Equal(b, own) {
				_ = os.Remove(committed)
			}
		})
		workerDone := make(chan struct{})
		startWorker := func() {
			once.Do(func() {
				go func() {
					e := svc.Drain(ctx, scope, 1)
					snap, se := snapshot()
					mu.Lock()
					if e != nil {
						asyncErr = e
					} else if se != nil {
						asyncErr = se
					}
					firstSnapshot = snap
					mu.Unlock()
					close(workerDone)
				}()
			})
		}
		api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, transport.ImageVideoExecutionPrefix) {
				if strings.HasPrefix(r.URL.Path, "/api/dreamecho/v1/performance-") {
					player.handler.ServeHTTP(w, r)
				} else {
					turn.fixture.player.handler.ServeHTTP(w, r)
				}
				return
			}
			path := r.URL.Path
			if strings.HasSuffix(path, "/recovery-queries") {
				recoveryQueries.Add(1)
			}
			if strings.HasSuffix(path, "/quotes") {
				quotes.Add(1)
			}
			if strings.HasSuffix(path, "/operations") && r.Method == http.MethodPost {
				if creates.Add(1) != 1 {
					http.Error(w, "duplicate create", 409)
					return
				}
				quotesAtAdmission.Store(quotes.Load())
				rec := httptest.NewRecorder()
				visual.ServeHTTP(rec, r)
				var v domain.ImageVideoOriginal
				if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &v) != nil || v.Kind != "located" || v.Receipt == nil {
					mu.Lock()
					asyncErr = fmt.Errorf("create failed: %d", rec.Code)
					mu.Unlock()
					http.Error(w, "create failed", 500)
					return
				}
				mu.Lock()
				firstOriginal = v
				mu.Unlock()
				marker, _ := json.Marshal(map[string]string{"operationId": v.Receipt.OperationID, "grantId": grant})
				file, markerErr := os.OpenFile(committed, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if markerErr == nil {
					var n int
					n, markerErr = file.Write(marker)
					if markerErr == nil && n != len(marker) {
						markerErr = fmt.Errorf("short committed marker write")
					}
					mu.Lock()
					committedBytes = bytes.Clone(marker[:n])
					mu.Unlock()
					if closeErr := file.Close(); markerErr == nil {
						markerErr = closeErr
					}
				}
				if markerErr != nil {
					mu.Lock()
					asyncErr = fmt.Errorf("committed marker: %w", markerErr)
					mu.Unlock()
					http.Error(w, "marker unavailable", 500)
					return
				}
				// The normal asynchronous worker starts on admission, independently of device B.
				if crossDevice {
					startWorker()
				}
				// Commit has completed; withhold all response bytes until browser disconnects.
				<-r.Context().Done()
				return
			}
			if strings.HasSuffix(path, "/originals") {
				rec := httptest.NewRecorder()
				visual.ServeHTTP(rec, r)
				var v domain.ImageVideoOriginal
				mu.Lock()
				expected := firstOriginal
				mu.Unlock()
				if reloads.Load() > 0 && rec.Code == 200 && json.Unmarshal(rec.Body.Bytes(), &v) == nil && v.Kind == "located" && v.Receipt != nil && expected.Receipt != nil && v.Receipt.OperationID == expected.Receipt.OperationID {
					inspections.Add(1)
					startWorker()
				}
				for k, vs := range rec.Header() {
					for _, v := range vs {
						w.Header().Add(k, v)
					}
				}
				w.WriteHeader(rec.Code)
				_, _ = w.Write(rec.Body.Bytes())
				return
			}
			if strings.HasSuffix(path, "/results") || strings.HasSuffix(path, "/read-leases") || strings.HasSuffix(path, "/content") {
				select {
				case <-workerDone:
				case <-ctx.Done():
					http.Error(w, "deadline", 504)
					return
				}
			}
			if strings.HasSuffix(path, "/content") && r.Header.Get("Range") != "" {
				ranges.Add(1)
			}
			visual.ServeHTTP(w, r)
		})
		playerHost, err := composition.NewDevelopmentHostHandler(composition.DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: host, PlayerDirectory: filepath.Join(root, "apps", "dreamecho-player-web", "dist"), BootstrapJSON: bootstrap, API: api, PrivatePlaytestEnabled: true, PlayerRetailTurnsEnabled: true, MediaEnabled: true})
		if err != nil {
			t.Fatal(err)
		}
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet && r.URL.Path == "/" && creates.Load() > 0 {
				reloads.Add(1)
			}
			playerHost.ServeHTTP(w, r)
		}), ReadHeaderTimeout: 5 * time.Second}
		serveDone := make(chan error, 1)
		go func() { serveDone <- server.Serve(listener) }()
		defer func() {
			cancel()
			c, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_ = server.Shutdown(c)
			<-serveDone
		}()
		creation := json.RawMessage(privatePlaytestOriginalQuery(t, turn.launch["receipt"].(map[string]any)))
		manifest, _ := json.Marshal(map[string]any{"url": "http://" + host, "grantId": grant, "creationOriginal": creation, "instanceId": turn.location.Scope.InstanceID, "runId": turn.location.Identity.RunID})
		f, err := os.OpenFile(active, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(manifest); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if b, e := os.ReadFile(active); e == nil && bytes.Equal(b, manifest) {
				_ = os.Remove(active)
			}
			if b, e := os.ReadFile(done); e == nil && strings.TrimSpace(string(b)) == grant {
				_ = os.Remove(done)
			}
		}()
		for {
			select {
			case <-ctx.Done():
				t.Fatal("browser deadline")
			case <-time.After(200 * time.Millisecond):
				b, e := os.ReadFile(done)
				if e == nil {
					if strings.TrimSpace(string(b)) != grant {
						t.Fatal("foreign done signal")
					}
					goto complete
				}
				if !os.IsNotExist(e) {
					t.Fatal(e)
				}
			}
		}
	complete:
		select {
		case <-workerDone:
		case <-ctx.Done():
			t.Fatal("worker did not complete")
		}
		mu.Lock()
		initial, workerErr, original := firstSnapshot, asyncErr, firstOriginal
		mu.Unlock()
		final, e := snapshot()
		if workerErr != nil || e != nil || initial == "" || initial != final || story() != originalStory {
			t.Fatalf("read changed snapshot or worker failed: %v %v", workerErr, e)
		}
		var jobs, admissions, dispatches, terminals int
		var state, held, captured string
		var raw []byte
		err = registry.execution.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.image_video_execution_jobs WHERE (tenant_id,principal_id,region)=($1,$2,$3)),(SELECT count(*) FROM dreamecho_commerce.performance_admissions WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),j.state,m.held_units::text,m.captured_units::text,a.asset_json FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_operations.image_video_execution_assets a USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4) AND a.lifecycle='active'`, scope.TenantID, scope.PrincipalID, scope.Region, original.Receipt.OperationID).Scan(&jobs, &admissions, &dispatches, &terminals, &state, &held, &captured, &raw)
		var asset domain.ImageVideoProducedAsset
		decode := json.Unmarshal(raw, &asset)
		quotesValid := quotes.Load() == 1
		if crossDevice {
			quotesValid = quotesAtAdmission.Load() > 0 && quotes.Load() == quotesAtAdmission.Load()
		}
		if crossDevice && recoveryQueries.Load() < 1 {
			t.Fatal("fresh device did not discover its own original from Core")
		}
		if err != nil || decode != nil || calls.Load() != 1 || jobs != 1 || admissions != 1 || dispatches != 1 || terminals != 1 || state != "DONE" || held != "0" || captured != "7" || asset.Reference.ContentHash != digest(string(png)) || creates.Load() != 1 || !quotesValid || reloads.Load() < 1 || inspections.Load() < 1 || ranges.Load() < 1 {
			t.Fatalf("browser outcome: %v decode=%v calls=%d jobs=%d admissions=%d dispatches=%d terminals=%d state=%s held=%s captured=%s create=%d quote=%d reload=%d inspect=%d range=%d", err, decode, calls.Load(), jobs, admissions, dispatches, terminals, state, held, captured, creates.Load(), quotes.Load(), reloads.Load(), inspections.Load(), ranges.Load())
		}
		evidence, err := json.Marshal(map[string]any{"operationId": original.Receipt.OperationID, "grantId": grant, "providerCalls": calls.Load(), "jobs": jobs, "admissions": admissions, "dispatches": dispatches, "terminals": terminals, "state": state, "held": held, "captured": captured, "pngHash": asset.Reference.ContentHash, "createRequests": creates.Load(), "quoteRequests": quotes.Load(), "reloads": reloads.Load(), "inspections": inspections.Load(), "ranges": ranges.Load(), "snapshotStable": true, "recoveryQueries": recoveryQueries.Load(), "quotesAtAdmission": quotesAtAdmission.Load()})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(control, "browser-database.json"), evidence, 0600); err != nil {
			t.Fatal(err)
		}
		return true
	}, runtimeLife)
}
