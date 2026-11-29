//go:build integration && !dreamecho_engineering

package postgres_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"dreamecho.local/core/internal/operations/adapters/composition"
	"dreamecho.local/core/internal/operations/domain"
	transport "dreamecho.local/core/internal/operations/transport/http"
)

//go:embed testdata/browser-controls/*/controls.js
var playerPhoneBrowserControls embed.FS

// A disposable loopback fault host, using real Core handlers and owned PostgreSQL.
// Only the fixture control/static endpoints remain reachable during the API partition.
func TestImageVideoPlayerPhoneSessionBoundaryBrowserActualPostgres(t *testing.T) {
	playerPhoneSessionBoundaryBrowser(t, "player-phone-session-boundary")
}

func TestImageVideoPlayerOfflineRetryBrowserActualPostgres(t *testing.T) {
	playerPhoneSessionBoundaryBrowser(t, "player-offline-recovery-retry")
}

func TestImageVideoPlayerStorageLateBrowserActualPostgres(t *testing.T) {
	playerPhoneSessionBoundaryBrowser(t, "player-storage-late-boundary")
}

func TestImageVideoPlayerGetterAsyncBrowserActualPostgres(t *testing.T) {
	playerPhoneSessionBoundaryBrowser(t, "player-getter-async-boundary")
}

func playerPhoneSessionBoundaryBrowser(t *testing.T, directory string) {
	if directory != "player-phone-session-boundary" && directory != "player-offline-recovery-retry" && directory != "player-storage-late-boundary" && directory != "player-getter-async-boundary" {
		t.Fatal("unsupported browser fixture directory")
	}
	withPlayerPhoneAccounts(t, func(a, b playerPhoneAccount) {
		root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(root, "work", "full-code-wave", directory)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		active, done := filepath.Join(dir, "active.json"), filepath.Join(dir, "done.signal")
		for _, p := range []string{active, done} {
			if _, e := os.Stat(p); !os.IsNotExist(e) {
				t.Fatal("foreign control marker", p)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 420*time.Second)
		defer cancel()
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		host := listener.Addr().String()
		defer listener.Close()
		grant := privatePlaytestGrantID(a.Turn.grant)
		nonce := rand.Text()
		bootstrap := func(x playerPhoneAccount, epoch int) map[string]any {
			return map[string]any{"principalId": x.Turn.fixture.playerScope.PrincipalID, "sessionEpoch": epoch, "accessToken": x.Player.token, "contentHash": x.Turn.fixture.starterHash}
		}
		boots := map[string]any{"a": bootstrap(a, 23), "b": bootstrap(b, 23)}
		boot, _ := json.Marshal(boots["a"])
		var creates, quotes, quotesAtAdmission, inspections, ranges, reloads, bQueries, partitions, heldCount, canceled, released atomic.Int32
		var offline, hold atomic.Bool
		var accountMu sync.Mutex
		account := "A"
		var stateMu sync.Mutex
		var original domain.ImageVideoOriginal
		var asyncErr error
		var firstSnapshot string
		var actions []string
		var createBody []byte
		var createKey string
		accountLate := directory == "player-getter-async-boundary"
		strictLate := directory == "player-storage-late-boundary" || accountLate
		var expectedLateHash string
		var lateDelivered atomic.Int32
		type storageProof struct {
			Entries int      `json:"entries"`
			Hashes  []string `json:"hashes"`
		}
		var storageProofs []storageProof
		release := make(chan struct{})
		var releaseOnce, workerOnce sync.Once
		workerDone := make(chan struct{})
		storyA, storyB := a.Story(), b.Story()
		// Stable owner-scoped accounting/dispatch data; legitimate UI telemetry is excluded.
		snapshot := func() (string, error) {
			out := map[string]json.RawMessage{}
			for name, x := range map[string]playerPhoneAccount{"a": a, "b": b} {
				s := x.Turn.fixture.playerScope
				for _, table := range []string{"dreamecho_commerce.accounts", "dreamecho_commerce.ledger_transactions", "dreamecho_commerce.ledger_entries", "dreamecho_commerce.reservations", "dreamecho_commerce.reservation_anchors", "dreamecho_commerce.account_holds", "dreamecho_commerce.account_money_reservations", "dreamecho_commerce.performance_quota_buckets", "dreamecho_commerce.performance_quota_allocations", "dreamecho_commerce.provider_usage_receipts", "dreamecho_commerce.performance_terminal_receipts", "dreamecho_operations.capability_execution_dispatches"} {
					var raw []byte
					e := x.Registry.execution.admin.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM %s x WHERE (tenant_id,principal_id,region)=($1,$2,$3)`, table), s.TenantID, s.PrincipalID, s.Region).Scan(&raw)
					if e != nil {
						return "", e
					}
					out[name+":"+table] = raw
				}
			}
			raw, e := json.Marshal(out)
			return string(raw), e
		}
		startWorker := func() {
			workerOnce.Do(func() {
				go func() {
					s := a.Turn.fixture.playerScope
					e := a.Service.Drain(ctx, domain.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, 1)
					snap, se := snapshot()
					stateMu.Lock()
					if e != nil {
						asyncErr = e
					} else if se != nil {
						asyncErr = se
					}
					firstSnapshot = snap
					stateMu.Unlock()
					close(workerDone)
				}()
			})
		}
		cut := func(w http.ResponseWriter) {
			if h, ok := w.(http.Hijacker); ok {
				c, _, e := h.Hijack()
				if e == nil {
					_ = c.Close()
					return
				}
			}
			http.Error(w, "fixture network partition", 503)
		}
		copyResponse := func(w http.ResponseWriter, r *httptest.ResponseRecorder) {
			for k, vs := range r.Header() {
				for _, v := range vs {
					w.Header().Add(k, v)
				}
			}
			w.WriteHeader(r.Code)
			_, _ = w.Write(r.Body.Bytes())
		}
		api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if offline.Load() {
				partitions.Add(1)
				cut(w)
				return
			}
			x, isA := a, true
			if r.Header.Get("Authorization") == "Bearer "+b.Player.token {
				x, isA = b, false
			}
			path := r.URL.Path
			if accountLate && isA && path == "/api/dreamecho/v1/performance-account" && r.Method == "GET" && hold.CompareAndSwap(true, false) {
				rec := httptest.NewRecorder()
				x.Player.handler.ServeHTTP(rec, r)
				if rec.Code != 200 {
					stateMu.Lock()
					asyncErr = fmt.Errorf("held account read failed: %d", rec.Code)
					stateMu.Unlock()
					copyResponse(w, rec)
					return
				}
				stateMu.Lock()
				expectedLateHash = digest(rec.Body.String())
				stateMu.Unlock()
				heldCount.Add(1)
				select {
				case <-r.Context().Done():
					canceled.Add(1)
				case <-ctx.Done():
					return
				case <-release:
				}
				select {
				case <-release:
				case <-ctx.Done():
					return
				}
				released.Add(1)
				copyResponse(w, rec)
				return
			}
			if !strings.HasPrefix(path, transport.ImageVideoExecutionPrefix) {
				if strings.HasPrefix(path, "/api/dreamecho/v1/performance-") {
					x.Player.handler.ServeHTTP(w, r)
				} else {
					x.Turn.fixture.player.handler.ServeHTTP(w, r)
				}
				return
			}
			if !isA && strings.HasSuffix(path, "/recovery-queries") {
				bQueries.Add(1)
			}
			if strings.HasSuffix(path, "/quotes") {
				quotes.Add(1)
			}
			if strings.HasSuffix(path, "/operations") && r.Method == http.MethodPost {
				if creates.Add(1) != 1 || !isA {
					x.Handler.ServeHTTP(w, r)
					return
				}
				var body bytes.Buffer
				if _, e := body.ReadFrom(http.MaxBytesReader(w, r.Body, 65536)); e != nil {
					http.Error(w, "invalid fixture request", 400)
					return
				}
				createBody = bytes.Clone(body.Bytes())
				createKey = r.Header.Get("Idempotency-Key")
				r.Body = io.NopCloser(bytes.NewReader(createBody))
				quotesAtAdmission.Store(quotes.Load())
				rec := httptest.NewRecorder()
				x.Handler.ServeHTTP(rec, r)
				var v domain.ImageVideoOriginal
				if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &v) != nil || v.Kind != "located" || v.Receipt == nil {
					stateMu.Lock()
					asyncErr = fmt.Errorf("create failed: %d %s", rec.Code, rec.Body.String())
					stateMu.Unlock()
					copyResponse(w, rec)
					return
				}
				stateMu.Lock()
				original = v
				stateMu.Unlock()
				marker, _ := json.Marshal(map[string]string{"operationId": v.Receipt.OperationID, "grantId": grant})
				if e := os.WriteFile(filepath.Join(dir, "committed.json"), marker, 0600); e != nil {
					stateMu.Lock()
					asyncErr = e
					stateMu.Unlock()
				}
				offline.Store(true)
				startWorker()
				cut(w)
				return
			}
			if isA && strings.HasSuffix(path, "/originals") {
				rec := httptest.NewRecorder()
				x.Handler.ServeHTTP(rec, r)
				if rec.Code == 200 {
					inspections.Add(1)
				}
				if !accountLate && hold.CompareAndSwap(true, false) {
					stateMu.Lock()
					expectedLateHash = digest(rec.Body.String())
					stateMu.Unlock()
					heldCount.Add(1)
					select {
					case <-r.Context().Done():
						canceled.Add(1)
					case <-ctx.Done():
						return
					case <-release:
					}
					select {
					case <-release:
					case <-ctx.Done():
						return
					}
					released.Add(1)
				}
				copyResponse(w, rec)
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
			x.Handler.ServeHTTP(w, r)
		})
		playerHost, err := composition.NewDevelopmentHostHandler(composition.DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: host, PlayerDirectory: filepath.Join(root, "apps", "dreamecho-player-web", "dist"), BootstrapJSON: boot, API: api, PrivatePlaytestEnabled: true, PlayerRetailTurnsEnabled: true, MediaEnabled: true})
		if err != nil {
			t.Fatal(err)
		}
		server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/dreamecho-fixture/") {
				remote, _, e := net.SplitHostPort(r.RemoteAddr)
				if e != nil || !net.ParseIP(remote).IsLoopback() || r.Host != host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host) {
					http.Error(w, "denied", 403)
					return
				}
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				if r.URL.Path == "/dreamecho-fixture/controls.js" && r.Method == "GET" {
					w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
					raw, e := playerPhoneBrowserControls.ReadFile("testdata/browser-controls/" + directory + "/controls.js")
					if e != nil {
						http.Error(w, "missing controls", 500)
						return
					}
					_, _ = w.Write(raw)
					return
				}
				if r.Header.Get("X-DreamEcho-Fixture-Control") != nonce {
					http.Error(w, "denied", 403)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/dreamecho-fixture/bootstraps":
					if r.Method != "GET" {
						w.WriteHeader(405)
						return
					}
					_ = json.NewEncoder(w).Encode(boots)
				case "/dreamecho-fixture/status":
					accountMu.Lock()
					name := account
					accountMu.Unlock()
					_ = json.NewEncoder(w).Encode(map[string]any{"account": name, "online": !offline.Load(), "committed": creates.Load(), "held": heldCount.Load(), "released": released.Load(), "lateDelivered": lateDelivered.Load()})
				case "/dreamecho-fixture/storage-proof":
					if !strictLate || r.Method != "POST" {
						w.WriteHeader(405)
						return
					}
					var proof storageProof
					if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&proof) != nil || proof.Entries < 1 || proof.Entries > 4 || len(proof.Hashes) != proof.Entries {
						w.WriteHeader(400)
						return
					}
					for _, h := range proof.Hashes {
						if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(h) {
							w.WriteHeader(400)
							return
						}
					}
					stateMu.Lock()
					storageProofs = append(storageProofs, proof)
					stateMu.Unlock()
					_, _ = w.Write([]byte(`{}`))
				case "/dreamecho-fixture/control":
					if r.Method != "POST" {
						w.WriteHeader(405)
						return
					}
					var v struct {
						Action   string `json:"action"`
						Status   int    `json:"status"`
						BodyHash string `json:"bodyHash"`
					}
					if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&v) != nil {
						w.WriteHeader(400)
						return
					}
					switch v.Action {
					case "account-a":
						accountMu.Lock()
						account = "A"
						accountMu.Unlock()
					case "account-b":
						accountMu.Lock()
						account = "B"
						accountMu.Unlock()
					case "online":
						offline.Store(false)
					case "offline":
						offline.Store(true)
					case "hold-a-original", "hold-a-account":
						if (v.Action == "hold-a-account") != accountLate {
							w.WriteHeader(403)
							return
						}
						hold.Store(true)
					case "release-a-original", "release-a-account":
						if (v.Action == "release-a-account") != accountLate {
							w.WriteHeader(403)
							return
						}
						releaseOnce.Do(func() { close(release) })
					case "late-original-delivered", "late-account-delivered":
						if (v.Action == "late-account-delivered") != accountLate {
							w.WriteHeader(403)
							return
						}
						stateMu.Lock()
						expected := expectedLateHash
						stateMu.Unlock()
						accountMu.Lock()
						current := account
						accountMu.Unlock()
						if !strictLate || current != "B" || released.Load() != 1 || v.Status != 200 || expected == "" || v.BodyHash != expected {
							w.WriteHeader(409)
							return
						}
						lateDelivered.Add(1)
					default:
						w.WriteHeader(400)
						return
					}
					stateMu.Lock()
					actions = append(actions, v.Action)
					stateMu.Unlock()
					_, _ = w.Write([]byte(`{}`))
				default:
					http.NotFound(w, r)
				}
				return
			}
			if r.Method == "GET" && r.URL.Path == "/" {
				if creates.Load() > 0 {
					reloads.Add(1)
				}
				rec := httptest.NewRecorder()
				playerHost.ServeHTTP(rec, r)
				if rec.Code == 200 {
					var raw []byte
					if strictLate {
						raw = bytes.Replace(rec.Body.Bytes(), []byte("<head>"), []byte(`<head><script src="/dreamecho-fixture/controls.js" data-control="`+nonce+`"></script>`), 1)
					} else {
						raw = bytes.Replace(rec.Body.Bytes(), []byte("</body>"), []byte(`<script defer src="/dreamecho-fixture/controls.js" data-control="`+nonce+`"></script></body>`), 1)
					}
					rec.Body = bytes.NewBuffer(raw)
					rec.Header().Del("Content-Length")
				}
				copyResponse(w, rec)
				return
			}
			playerHost.ServeHTTP(w, r)
		})}
		serveDone := make(chan error, 1)
		go func() { serveDone <- server.Serve(listener) }()
		defer func() {
			cancel()
			releaseOnce.Do(func() { close(release) })
			c, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_ = server.Shutdown(c)
			<-serveDone
		}()
		manifest, _ := json.Marshal(map[string]any{"url": "http://" + host, "grantIdA": grant, "creationOriginalA": json.RawMessage(privatePlaytestOriginalQuery(t, a.Turn.launch["receipt"].(map[string]any))), "instanceIdA": a.Turn.location.Scope.InstanceID, "runIdA": a.Turn.location.Identity.RunID, "principalIdA": a.Turn.fixture.playerScope.PrincipalID, "principalIdB": b.Turn.fixture.playerScope.PrincipalID})
		f, e := os.OpenFile(active, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write(manifest); e != nil {
			f.Close()
			t.Fatal(e)
		}
		if e = f.Close(); e != nil {
			t.Fatal(e)
		}
		defer func() {
			if raw, e := os.ReadFile(active); e == nil && bytes.Equal(raw, manifest) {
				_ = os.Remove(active)
			}
			if raw, e := os.ReadFile(done); e == nil && strings.TrimSpace(string(raw)) == grant {
				_ = os.Remove(done)
			}
		}()
		for {
			select {
			case <-ctx.Done():
				t.Fatal("browser deadline")
			case <-time.After(200 * time.Millisecond):
				raw, e := os.ReadFile(done)
				if e == nil {
					if strings.TrimSpace(string(raw)) != grant {
						t.Fatal("foreign done")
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
			t.Fatal("worker deadline")
		}
		stateMu.Lock()
		before, workerErr, v, trace := firstSnapshot, asyncErr, original, append([]string(nil), actions...)
		stateMu.Unlock()
		if v.Receipt == nil {
			t.Fatal("no admitted original")
		}
		wantActions := []string{"online", "hold-a-original", "account-b", "release-a-original", "account-a"}
		if accountLate {
			wantActions = []string{"online", "hold-a-account", "account-b", "release-a-account", "late-account-delivered", "account-a"}
		}
		at := 0
		for _, action := range trace {
			if at < len(wantActions) && action == wantActions[at] {
				at++
			}
		}
		if at != len(wantActions) {
			t.Fatal("missing account/network/held-response sequence", trace)
		}
		if strictLate {
			stateMu.Lock()
			proofs := append([]storageProof(nil), storageProofs...)
			stateMu.Unlock()
			if lateDelivered.Load() != 1 || canceled.Load() != 0 || len(proofs) < 2 {
				t.Fatal("missing delivered-late/storage proof", lateDelivered.Load(), canceled.Load(), len(proofs))
			}
			first, _ := json.Marshal(proofs[0])
			for _, p := range proofs[1:] {
				current, _ := json.Marshal(p)
				if !bytes.Equal(first, current) {
					t.Fatal("original storage digest changed")
				}
			}
		}
		post := func(x playerPhoneAccount, path, token, key string, body []byte) *httptest.ResponseRecorder {
			r := httptest.NewRequest("POST", transport.ImageVideoExecutionPrefix+"player/"+path, bytes.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			if token != "" {
				r.Header.Set("Authorization", "Bearer "+token)
			}
			if key != "" {
				r.Header.Set("Idempotency-Key", key)
			}
			rec := httptest.NewRecorder()
			x.Handler.ServeHTTP(rec, r)
			return rec
		}
		replay := post(a, "operations", a.Player.token, createKey, createBody)
		var replayOriginal domain.ImageVideoOriginal
		if replay.Code != 200 || json.Unmarshal(replay.Body.Bytes(), &replayOriginal) != nil || replayOriginal.Receipt == nil || replayOriginal.Receipt.OperationID != v.Receipt.OperationID {
			t.Fatal("Core did not recover exact admitted request", replay.Code)
		}
		query, _ := json.Marshal(domain.ImageVideoOriginalQuery{SchemaVersion: "2", IdempotencyKey: v.Receipt.IdempotencyKey, RequestFingerprint: v.Receipt.RequestFingerprint})
		foreign := post(b, "originals", b.Player.token, "", query)
		var hidden domain.ImageVideoOriginal
		if foreign.Code != 200 || json.Unmarshal(foreign.Body.Bytes(), &hidden) != nil || hidden.Kind == "located" || hidden.Receipt != nil || bytes.Contains(foreign.Body.Bytes(), []byte(v.Receipt.OperationID)) {
			t.Fatal("foreign original leaked", foreign.Code)
		}
		for _, token := range []string{"", "de_local_invalid"} {
			denied := post(a, "originals", token, "", query)
			if denied.Code != 401 {
				t.Fatal("invalid bearer was not denied", denied.Code)
			}
		}
		after, e := snapshot()
		if workerErr != nil || e != nil || before == "" || before != after || storyA != a.Story() || storyB != b.Story() {
			t.Fatalf("read-only recovery changed state: worker=%v snapshot=%v", workerErr, e)
		}
		s := a.Turn.fixture.playerScope
		var jobs, admissions, dispatches, terminals int
		var state, held, captured string
		var raw []byte
		err = a.Registry.execution.admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_operations.image_video_execution_jobs WHERE (tenant_id,principal_id,region)=($1,$2,$3)),(SELECT count(*) FROM dreamecho_commerce.performance_admissions WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),j.state,m.held_units::text,m.captured_units::text,a.asset_json FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_operations.image_video_execution_assets a USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4) AND a.lifecycle='active'`, s.TenantID, s.PrincipalID, s.Region, v.Receipt.OperationID).Scan(&jobs, &admissions, &dispatches, &terminals, &state, &held, &captured, &raw)
		var asset domain.ImageVideoProducedAsset
		decode := json.Unmarshal(raw, &asset)
		if err != nil || decode != nil || a.Calls.Load() != 1 || b.Calls.Load() != 0 || jobs != 1 || admissions != 1 || dispatches != 1 || terminals != 1 || state != "DONE" || held != "0" || captured != "7" || asset.Reference.ContentHash != digest(string(a.PNG)) || creates.Load() != 1 || quotesAtAdmission.Load() < 1 || quotes.Load() != quotesAtAdmission.Load() || reloads.Load() < 1 || inspections.Load() < 2 || ranges.Load() < 1 || bQueries.Load() < 1 || partitions.Load() < 1 || heldCount.Load() != 1 || released.Load() != 1 {
			t.Fatalf("phone evidence mismatch err=%v decode=%v a/b=%d/%d job/admit/dispatch/terminal=%d/%d/%d/%d state=%s held=%s captured=%s create/quote/baseline/reload/inspect/range/bquery/partition/held/released=%d/%d/%d/%d/%d/%d/%d/%d/%d/%d", err, decode, a.Calls.Load(), b.Calls.Load(), jobs, admissions, dispatches, terminals, state, held, captured, creates.Load(), quotes.Load(), quotesAtAdmission.Load(), reloads.Load(), inspections.Load(), ranges.Load(), bQueries.Load(), partitions.Load(), heldCount.Load(), released.Load())
		}
		evidence, _ := json.MarshalIndent(map[string]any{"operationId": v.Receipt.OperationID, "grantIdA": grant, "providerCallsA": a.Calls.Load(), "providerCallsB": b.Calls.Load(), "jobs": jobs, "admissions": admissions, "dispatches": dispatches, "terminals": terminals, "state": state, "held": held, "captured": captured, "pngHash": asset.Reference.ContentHash, "createRequests": creates.Load(), "quoteRequests": quotes.Load(), "quotesAtAdmission": quotesAtAdmission.Load(), "reloads": reloads.Load(), "inspections": inspections.Load(), "ranges": ranges.Load(), "bRecoveryQueries": bQueries.Load(), "partitions": partitions.Load(), "heldResponses": heldCount.Load(), "releasedResponses": released.Load(), "canceledHeldResponses": canceled.Load(), "bothOwnerSnapshotsStable": true, "storySnapshotsStable": true, "actions": trace}, "", "  ")
		if e = os.WriteFile(filepath.Join(dir, "browser-database.json"), evidence, 0600); e != nil {
			t.Fatal(e)
		}
		if strictLate {
			stateMu.Lock()
			proof := map[string]any{"lateDelivered": lateDelivered.Load(), "canceledHeldResponses": canceled.Load(), "deliveredResponseHash": expectedLateHash, "storageProofs": storageProofs, "accountReadVariant": accountLate}
			stateMu.Unlock()
			raw, e := json.MarshalIndent(proof, "", "  ")
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, "browser-boundaries.json"), raw, 0600); e != nil {
				t.Fatal(e)
			}
		}
	})
}
