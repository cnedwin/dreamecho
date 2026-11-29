//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	identityDev "dreamecho.local/core/internal/identity/adapters/development"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestImageVideoPlayerRecoveryPagingActualPostgres(t *testing.T) {
	playerVisualGeneratedPNGScenarioWithin(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, plan, selector map[string]any, calls *atomic.Int32, png []byte, storySnapshot func() string) bool {
		scope := turn.fixture.playerScope
		token := turn.fixture.player.token
		post := func(path, key, auth string, body any) *httptest.ResponseRecorder {
			t.Helper()
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", "/api/dreamecho/v2/image-video/player/"+path, bytes.NewReader(raw))
			req.Header.Set("Authorization", "Bearer "+auth)
			req.Header.Set("Content-Type", "application/json")
			if key != "" {
				req.Header.Set("Idempotency-Key", key)
			}
			out := httptest.NewRecorder()
			handler.ServeHTTP(out, req)
			return out
		}
		state := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
		request := map[string]any{"schemaVersion": "2", "source": selector, "capability": "story_image", "modeKey": "quick_chat", "offerKey": "story_image_standard_offer", "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "parameters": map[string]any{"kind": "image", "width": 512, "height": 512}, "procurement": map[string]any{"allowBackup": false, "allowUncertainPrimaryBackup": false, "maxGenerationCalls": 1, "maxReadOnlyPollCalls": 0}}
		originals := map[string]domain.ImageVideoReceipt{}
		admit := func(i int) {
			q := post("quotes", fmt.Sprintf("dreamecho_paging_quote_%02d", i), token, request)
			var quote struct {
				PlanHash string `json:"planHash"`
				Quote    struct {
					Quote struct {
						Metadata map[string]any `json:"metadata"`
						Terms    map[string]any `json:"terms"`
					} `json:"quote"`
				} `json:"quote"`
			}
			if q.Code != 200 || json.Unmarshal(q.Body.Bytes(), &quote) != nil || quote.PlanHash == "" {
				t.Fatalf("quote %d: %d %s", i, q.Code, q.Body.String())
			}
			meta, terms := quote.Quote.Quote.Metadata, quote.Quote.Quote.Terms
			acceptance := map[string]any{"kind": "performance_quote", "quoteId": meta["quoteId"], "quoteTag": meta["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, terms["task"]))}
			create := map[string]any{"schemaVersion": "2", "clientMessageId": typed("clientmsg", fmt.Sprintf("%s-paging-%d", t.Name(), i)), "source": selector, "acceptance": acceptance, "planHash": quote.PlanHash}
			r := post("operations", fmt.Sprintf("dreamecho_paging_create_%02d", i), token, create)
			var original domain.ImageVideoOriginal
			if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &original) != nil || original.Kind != "located" || original.Receipt == nil {
				t.Fatalf("admission %d: %d %s", i, r.Code, r.Body.String())
			}
			originals[original.Receipt.OperationID] = *original.Receipt
		}
		for i := 0; i < 3; i++ {
			admit(i)
		}
		if len(originals) != 3 {
			t.Fatal("admissions did not yield three distinct originals")
		}
		// Snapshot every owner-scoped commerce table plus every owner-scoped visual job table.
		snapshot := func() string {
			t.Helper()
			rows, err := registry.execution.admin.Query(context.Background(), `SELECT format('%I.%I',n.nspname,c.relname) FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE c.relkind IN ('r','p') AND (n.nspname='dreamecho_commerce' OR (n.nspname='dreamecho_operations' AND c.relname LIKE 'image_video%')) AND (SELECT count(*) FROM pg_catalog.pg_attribute a WHERE a.attrelid=c.oid AND a.attname IN ('tenant_id','principal_id','region') AND NOT a.attisdropped)=3 ORDER BY 1`)
			if err != nil {
				t.Fatal(err)
			}
			var tables []string
			for rows.Next() {
				var name string
				if err = rows.Scan(&name); err != nil {
					t.Fatal(err)
				}
				tables = append(tables, name)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				t.Fatal(err)
			}
			var result strings.Builder
			for _, table := range tables {
				var value string
				err = registry.execution.admin.QueryRow(context.Background(), `SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb)::text FROM `+table+` x WHERE (tenant_id,principal_id,region)=($1,$2,$3)`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&value)
				if err != nil {
					t.Fatalf("snapshot %s: %v", table, err)
				}
				result.WriteString(table)
				result.WriteString(value)
			}
			return result.String()
		}
		before, story := snapshot(), storySnapshot()
		page := func(auth string, size int, cursor any) domain.ImageVideoOriginalRecoveryPage {
			t.Helper()
			r := post("recovery-queries", "", auth, map[string]any{"schemaVersion": "2", "pageSize": size, "beforeOperationId": cursor})
			var v domain.ImageVideoOriginalRecoveryPage
			if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &v) != nil || v.SchemaVersion != "2" || v.Originals == nil {
				t.Fatalf("page: %d %s", r.Code, r.Body.String())
			}
			for _, forbidden := range []string{"sourceManifest", "taskJson", "prompt", "resultBytes", "bearer", "permit"} {
				if bytes.Contains(bytes.ToLower(r.Body.Bytes()), bytes.ToLower([]byte(forbidden))) {
					t.Fatalf("page leaked %s", forbidden)
				}
			}
			return v
		}
		expected := make([]string, 0, 3)
		for id := range originals {
			expected = append(expected, id)
		}
		sort.Sort(sort.Reverse(sort.StringSlice(expected)))
		for _, size := range []int{1, 2} {
			var got []string
			var cursor any
			seen := map[string]bool{}
			for {
				p := page(token, size, cursor)
				for _, receipt := range p.Originals {
					if seen[receipt.OperationID] {
						t.Fatal("duplicate original")
					}
					seen[receipt.OperationID] = true
					if !reflect.DeepEqual(receipt, originals[receipt.OperationID]) {
						t.Fatal("receipt changed")
					}
					got = append(got, receipt.OperationID)
				}
				if p.NextBeforeOperationID == nil {
					break
				}
				if len(p.Originals) != size || *p.NextBeforeOperationID != p.Originals[len(p.Originals)-1].OperationID {
					t.Fatal("invalid last cursor")
				}
				// Reusing a cursor is a pure position; it does not consume a page.
				a, b := page(token, size, *p.NextBeforeOperationID), page(token, size, *p.NextBeforeOperationID)
				if !reflect.DeepEqual(a, b) {
					t.Fatal("cursor consumed or mutated")
				}
				cursor = *p.NextBeforeOperationID
				if len(got) > 3 {
					t.Fatal("paging failed to terminate")
				}
			}
			if !reflect.DeepEqual(got, expected) {
				t.Fatalf("order or traversal mismatch: %v vs %v", got, expected)
			}
			exhausted := page(token, size, expected[len(expected)-1])
			if len(exhausted.Originals) != 0 || exhausted.NextBeforeOperationID != nil {
				t.Fatal("cursor not exhausted")
			}
			first := page(token, size, nil)
			if len(first.Originals) == 0 || first.Originals[0].OperationID != expected[0] {
				t.Fatal("first page did not refresh")
			}
		}
		issuer, err := identityDev.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		other, err := issuer.Issue(identityDomain.Session{TenantID: registry.execution.scope.TenantID, PrincipalID: registry.execution.scope.PrincipalID, Region: registry.execution.scope.Region, SessionEpoch: 17, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Player}}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		// The registry is installed for this PLAYER. Epoch17 is stale relative
		// to the actual epoch23 session; this is authentication, not two-owner RLS.
		denied := post("recovery-queries", "", other, map[string]any{"schemaVersion": "2", "pageSize": 2, "beforeOperationId": nil})
		if denied.Code != http.StatusUnauthorized {
			t.Fatalf("stale session accepted: %d", denied.Code)
		}
		if snapshot() != before || storySnapshot() != story || calls.Load() != 0 {
			t.Fatal("recovery reads changed finance, jobs, story, or dispatched")
		}
		// A new admission between pages is visible only if it sorts below the
		// cursor. This is keyset traversal, not a stable snapshot.
		first := page(token, 1, nil)
		if len(first.Originals) != 1 || first.NextBeforeOperationID == nil {
			t.Fatal("missing initial seek cursor")
		}
		cursor := *first.NextBeforeOperationID
		admit(3)
		if len(originals) != 4 {
			t.Fatal("fourth admission did not create a distinct original")
		}
		afterAdmission, afterStory := snapshot(), storySnapshot()
		var remainingExpected []string
		for id := range originals {
			if id < cursor {
				remainingExpected = append(remainingExpected, id)
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(remainingExpected)))
		var remaining []string
		seen := map[string]bool{first.Originals[0].OperationID: true}
		for {
			p := page(token, 1, cursor)
			for _, receipt := range p.Originals {
				if seen[receipt.OperationID] {
					t.Fatal("duplicate across insertion boundary")
				}
				seen[receipt.OperationID] = true
				remaining = append(remaining, receipt.OperationID)
			}
			if p.NextBeforeOperationID == nil {
				break
			}
			if len(p.Originals) != 1 || *p.NextBeforeOperationID != p.Originals[0].OperationID || len(remaining) > 4 {
				t.Fatal("invalid cursor after insertion")
			}
			cursor = *p.NextBeforeOperationID
		}
		if !reflect.DeepEqual(remaining, remainingExpected) {
			t.Fatalf("seek after insertion: %v vs %v", remaining, remainingExpected)
		}
		refreshed := page(token, 10, nil)
		var refreshedIDs []string
		for _, receipt := range refreshed.Originals {
			refreshedIDs = append(refreshedIDs, receipt.OperationID)
		}
		allExpected := make([]string, 0, len(originals))
		for id := range originals {
			allExpected = append(allExpected, id)
		}
		sort.Sort(sort.Reverse(sort.StringSlice(allExpected)))
		if !reflect.DeepEqual(refreshedIDs, allExpected) || refreshed.NextBeforeOperationID != nil {
			t.Fatal("refreshed first page did not contain all four originals")
		}
		if snapshot() != afterAdmission || storySnapshot() != afterStory || calls.Load() != 0 {
			t.Fatal("reads after admission changed durable state or dispatched")
		}
		return true
	}, 90*time.Second)
}
