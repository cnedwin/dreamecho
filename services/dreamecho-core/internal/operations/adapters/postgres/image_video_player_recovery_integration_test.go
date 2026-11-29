//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	identityDev "dreamecho.local/core/internal/identity/adapters/development"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestImageVideoPlayerCrossDeviceRecoveryActualPostgres(t *testing.T) {
	playerVisualGeneratedPNGScenarioWithin(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, plan, selector map[string]any, calls *atomic.Int32, png []byte, storySnapshot func() string) bool {
		scope := turn.fixture.playerScope
		token := turn.fixture.player.token
		originalStory := storySnapshot()
		// Inspect actual catalog privileges, including grants inherited by each role.
		for _, table := range []string{"dreamecho_operations.image_video_execution_jobs", "dreamecho_commerce.performance_operation_controls"} {
			var enabled, forced bool
			err := registry.execution.admin.QueryRow(context.Background(), `SELECT relrowsecurity,relforcerowsecurity FROM pg_catalog.pg_class WHERE oid=$1::regclass`, table).Scan(&enabled, &forced)
			if err != nil || !enabled || !forced {
				t.Fatalf("RLS not forced on %s: enabled=%v forced=%v error=%v", table, enabled, forced, err)
			}
		}
		for _, role := range []string{"dreamecho_runtime", "dreamecho_job_discovery"} {
			var canReadTask bool
			err := registry.execution.admin.QueryRow(context.Background(), `SELECT has_column_privilege($1, 'dreamecho_operations.image_video_execution_jobs', 'task_json', 'SELECT')`, role).Scan(&canReadTask)
			if err != nil || canReadTask {
				t.Fatalf("%s can read raw visual task: allowed=%v error=%v", role, canReadTask, err)
			}
		}
		post := func(role, path, key, auth string, body any) *httptest.ResponseRecorder {
			raw, e := json.Marshal(body)
			if e != nil {
				t.Fatal(e)
			}
			req := httptest.NewRequest("POST", "/api/dreamecho/v2/image-video/"+role+"/"+path, bytes.NewReader(raw))
			req.Header.Set("Authorization", "Bearer "+auth)
			req.Header.Set("Content-Type", "application/json")
			if key != "" {
				req.Header.Set("Idempotency-Key", key)
			}
			out := httptest.NewRecorder()
			handler.ServeHTTP(out, req)
			return out
		}
		query := map[string]any{"schemaVersion": "2", "pageSize": 10, "beforeOperationId": nil}
		page := func(body any) ([]domain.ImageVideoReceipt, *string) {
			t.Helper()
			r := post("player", "recovery-queries", "", token, body)
			if r.Code != 200 {
				t.Fatalf("recovery query HTTP %d: %s", r.Code, r.Body.String())
			}
			var v struct {
				SchemaVersion string                     `json:"schemaVersion"`
				Originals     []domain.ImageVideoReceipt `json:"originals"`
				Next          *string                    `json:"nextBeforeOperationId"`
			}
			if json.Unmarshal(r.Body.Bytes(), &v) != nil || v.SchemaVersion != "2" || v.Originals == nil {
				t.Fatalf("invalid page: %s", r.Body.String())
			}
			for _, forbidden := range []string{"sourceManifest", "taskJson", "prompt", "resultBytes", "bearer", "permit"} {
				if bytes.Contains(bytes.ToLower(r.Body.Bytes()), bytes.ToLower([]byte(forbidden))) {
					t.Fatalf("recovery page leaked %s", forbidden)
				}
			}
			return v.Originals, v.Next
		}
		empty, next := page(query)
		if len(empty) != 0 || next != nil {
			t.Fatal("fresh account unexpectedly has originals")
		}
		state := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
		request := map[string]any{"schemaVersion": "2", "source": selector, "capability": "story_image", "modeKey": "quick_chat", "offerKey": "story_image_standard_offer", "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "parameters": map[string]any{"kind": "image", "width": 512, "height": 512}, "procurement": map[string]any{"allowBackup": false, "allowUncertainPrimaryBackup": false, "maxGenerationCalls": 1, "maxReadOnlyPollCalls": 0}}
		q := post("player", "quotes", "cross_device_quote_01", token, request)
		if q.Code != 200 {
			t.Fatalf("quote %d: %s", q.Code, q.Body.String())
		}
		var quote struct {
			PlanHash string `json:"planHash"`
			Quote    struct {
				Quote struct {
					Metadata map[string]any `json:"metadata"`
					Terms    map[string]any `json:"terms"`
				} `json:"quote"`
			} `json:"quote"`
		}
		if json.Unmarshal(q.Body.Bytes(), &quote) != nil || quote.PlanHash == "" {
			t.Fatal("missing quote")
		}
		meta, terms := quote.Quote.Quote.Metadata, quote.Quote.Quote.Terms
		acceptance := map[string]any{"kind": "performance_quote", "quoteId": meta["quoteId"], "quoteTag": meta["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, terms["task"]))}
		create := map[string]any{"schemaVersion": "2", "clientMessageId": typed("clientmsg", t.Name()+"cross-device"), "source": selector, "acceptance": acceptance, "planHash": quote.PlanHash}
		key := "cross_device_create_01"
		// The server commits normally, then its actual TCP connection closes before any acknowledgment.
		var committed []byte
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			if rec.Code == 200 {
				committed = bytes.Clone(rec.Body.Bytes())
				conn, _, e := w.(http.Hijacker).Hijack()
				if e == nil {
					_ = conn.Close()
					return
				}
			}
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
		}))
		raw, _ := json.Marshal(create)
		req, _ := http.NewRequest("POST", proxy.URL+"/api/dreamecho/v2/image-video/player/operations", bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		response, err := proxy.Client().Do(req)
		if response != nil {
			_, _ = io.Copy(io.Discard, response.Body)
			response.Body.Close()
		}
		proxy.Close()
		if err == nil || len(committed) == 0 {
			t.Fatal("expected lost HTTP acknowledgment after actual admission", err)
		}
		var first domain.ImageVideoOriginal
		if json.Unmarshal(committed, &first) != nil || first.Kind != "located" || first.Receipt == nil {
			t.Fatal("missing admitted original")
		}
		// Four same-key concurrent retries must all resolve to the same original.
		var wg sync.WaitGroup
		responses := make([]*httptest.ResponseRecorder, 4)
		for i := range responses {
			wg.Add(1)
			go func(i int) { defer wg.Done(); responses[i] = post("player", "operations", key, token, create) }(i)
		}
		wg.Wait()
		for _, r := range responses {
			var v domain.ImageVideoOriginal
			if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &v) != nil || v.Receipt == nil || v.Receipt.OperationID != first.Receipt.OperationID {
				t.Fatalf("concurrent original: %d %s", r.Code, r.Body.String())
			}
		}
		changed := map[string]any{}
		for k, v := range create {
			changed[k] = v
		}
		changed["clientMessageId"] = typed("clientmsg", t.Name()+"different")
		conflict := post("player", "operations", key, token, changed)
		if conflict.Code != 409 {
			t.Fatalf("changed body HTTP %d", conflict.Code)
		}
		var jobs, admissions, reservations int
		err = registry.execution.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.image_video_execution_jobs WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),(SELECT count(*) FROM dreamecho_commerce.performance_admissions WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),(SELECT count(*) FROM dreamecho_commerce.account_money_reservations WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4))`, scope.TenantID, scope.PrincipalID, scope.Region, first.Receipt.OperationID).Scan(&jobs, &admissions, &reservations)
		if err != nil || jobs != 1 || admissions != 1 || reservations != 1 {
			t.Fatalf("duplicate durable records: %d %d %d %v", jobs, admissions, reservations, err)
		}
		snapshot := func() string {
			t.Helper()
			var s string
			e := registry.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.image_video_execution_jobs x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_admissions x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_money_reservations x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_entries x WHERE (tenant_id,principal_id,region)=($1,$2,$3)))::text`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&s)
			if e != nil {
				t.Fatal(e)
			}
			return s
		}
		before := snapshot()
		found, cursor := page(query)
		if len(found) != 1 || cursor != nil || found[0].OperationID != first.Receipt.OperationID || found[0].IdempotencyKey != key || found[0].RequestFingerprint != first.Receipt.RequestFingerprint {
			t.Fatal("fresh device did not locate exact original")
		}
		older, _ := page(map[string]any{"schemaVersion": "2", "pageSize": 1, "beforeOperationId": first.Receipt.OperationID})
		if len(older) != 0 {
			t.Fatal("seek repeated original")
		}
		for _, bad := range []any{map[string]any{"schemaVersion": "2", "pageSize": 0, "beforeOperationId": nil}, map[string]any{"schemaVersion": "2", "pageSize": 21, "beforeOperationId": nil}, map[string]any{"schemaVersion": "2", "pageSize": 1, "beforeOperationId": "invalid"}, map[string]any{"schemaVersion": "2", "pageSize": 1, "beforeOperationId": nil, "principalId": scope.PrincipalID}} {
			r := post("player", "recovery-queries", "", token, bad)
			if r.Code < 400 || r.Code >= 500 {
				t.Fatalf("invalid query accepted %d", r.Code)
			}
		}
		inspect := post("player", "originals", "", token, map[string]any{"schemaVersion": "2", "idempotencyKey": found[0].IdempotencyKey, "requestFingerprint": found[0].RequestFingerprint})
		var inspected domain.ImageVideoOriginal
		if inspect.Code != 200 || json.Unmarshal(inspect.Body.Bytes(), &inspected) != nil || inspected.Receipt == nil || inspected.Receipt.OperationID != first.Receipt.OperationID {
			t.Fatalf("original inspect: %d %s", inspect.Code, inspect.Body.String())
		}
		issuer, e := identityDev.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
		if e != nil {
			t.Fatal(e)
		}
		other, e := issuer.Issue(identityDomain.Session{TenantID: registry.execution.scope.TenantID, PrincipalID: registry.execution.scope.PrincipalID, Region: registry.execution.scope.Region, SessionEpoch: 17, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Player}}, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		denied := post("player", "recovery-queries", "", other, query)
		if bytes.Contains(denied.Body.Bytes(), []byte(first.Receipt.OperationID)) || bytes.Contains(denied.Body.Bytes(), []byte(key)) {
			t.Fatal("other owner received metadata")
		}
		wrong := post("author", "recovery-queries", "", token, query)
		if wrong.Code != 401 && wrong.Code != 403 && wrong.Code != 404 {
			t.Fatalf("wrong role accepted: %d", wrong.Code)
		}
		if snapshot() != before || storySnapshot() != originalStory || calls.Load() != 0 {
			t.Fatal("discovery or inspection changed durable state")
		}
		if e = svc.Drain(context.Background(), scope, 1); e != nil || calls.Load() != 1 {
			t.Fatalf("single drain: calls %d error %v", calls.Load(), e)
		}
		afterDrain := snapshot()
		result := post("player", "results", "", token, map[string]any{"schemaVersion": "2", "operationId": first.Receipt.OperationID})
		if result.Code != 200 {
			t.Fatalf("result %d: %s", result.Code, result.Body.String())
		}
		var view map[string]any
		if json.Unmarshal(result.Body.Bytes(), &view) != nil {
			t.Fatal("invalid result")
		}
		asset := view["payload"].(map[string]any)["asset"].(map[string]any)
		id := asset["assetId"].(string)
		lease := post("player", "read-leases", "", token, map[string]any{"schemaVersion": "2", "assetId": id})
		if lease.Code != 200 {
			t.Fatalf("lease %d", lease.Code)
		}
		read := httptest.NewRequest("GET", "/api/dreamecho/v2/image-video/player/assets/"+id+"/content", nil)
		read.Header.Set("Authorization", "Bearer "+token)
		read.Header.Set("X-DreamEcho-Visual-Lease", base64.RawURLEncoding.EncodeToString(lease.Body.Bytes()))
		read.Header.Set("Range", fmt.Sprintf("bytes=0-%d", len(png)-1))
		got := httptest.NewRecorder()
		handler.ServeHTTP(got, read)
		if got.Code != 206 || !bytes.Equal(got.Body.Bytes(), png) {
			t.Fatal("range mismatch", got.Code)
		}
		if snapshot() != afterDrain {
			t.Fatal("result, lease or range changed financial state")
		}
		var held, captured string
		var terminals, dispatches int
		e = registry.execution.admin.QueryRow(context.Background(), `SELECT m.held_units::text,m.captured_units::text,(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(m.tenant_id,m.principal_id,m.region,m.operation_id)),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(m.tenant_id,m.principal_id,m.region,m.operation_id)) FROM dreamecho_commerce.account_money_reservations m WHERE (m.tenant_id,m.principal_id,m.region,m.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, first.Receipt.OperationID).Scan(&held, &captured, &terminals, &dispatches)
		if e != nil || held != "0" || captured != "7" || terminals != 1 || dispatches != 1 || storySnapshot() != originalStory {
			t.Fatalf("terminal: held=%s captured=%s terminals=%d dispatches=%d error=%v", held, captured, terminals, dispatches, e)
		}
		return true
	}, 90*time.Second)
}
