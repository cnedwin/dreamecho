//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

type recoveryRLSOwner struct {
	scope   core.Scope
	receipt domain.ImageVideoReceipt
	handler http.Handler
	token   string
	manager *platform.Manager
}

func recoveryRLSPost(t *testing.T, h http.Handler, token, path, key string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, e := json.Marshal(body)
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "/api/dreamecho/v2/image-video/player/"+path, bytes.NewReader(raw))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func recoveryRLSAdmit(t *testing.T, turn *privatePlaytestHTTPTurn, player *httpFixture, handler http.Handler, selector map[string]any, generationCalls ...uint32) recoveryRLSOwner {
	maxCalls := uint32(1)
	if len(generationCalls) > 1 {
		t.Fatal("one explicit generation limit required")
	}
	if len(generationCalls) == 1 {
		maxCalls = generationCalls[0]
	}
	t.Helper()
	token := turn.fixture.player.token
	state := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	request := map[string]any{"schemaVersion": "2", "source": selector, "capability": "story_image", "modeKey": "quick_chat", "offerKey": "story_image_standard_offer", "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "parameters": map[string]any{"kind": "image", "width": 512, "height": 512}, "procurement": map[string]any{"allowBackup": maxCalls > 1, "allowUncertainPrimaryBackup": false, "maxGenerationCalls": maxCalls, "maxReadOnlyPollCalls": 0}}
	q := recoveryRLSPost(t, handler, token, "quotes", "dreamecho_rls_quote_01", request)
	if q.Code != 200 {
		t.Fatalf("quote %d %s", q.Code, q.Body.String())
	}
	var v struct {
		PlanHash string `json:"planHash"`
		Quote    struct {
			Quote struct {
				Metadata map[string]any `json:"metadata"`
				Terms    map[string]any `json:"terms"`
			} `json:"quote"`
		} `json:"quote"`
	}
	if json.Unmarshal(q.Body.Bytes(), &v) != nil || v.PlanHash == "" {
		t.Fatal("missing quote")
	}
	m, x := v.Quote.Quote.Metadata, v.Quote.Quote.Terms
	acceptance := map[string]any{"kind": "performance_quote", "quoteId": m["quoteId"], "quoteTag": m["etag"], "priceVersion": x["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, x["task"]))}
	create := map[string]any{"schemaVersion": "2", "clientMessageId": typed("clientmsg", t.Name()+"rls"), "source": selector, "acceptance": acceptance, "planHash": v.PlanHash}
	w := recoveryRLSPost(t, handler, token, "operations", "dreamecho_rls_create_"+turn.fixture.playerScope.PrincipalID, create)
	var original domain.ImageVideoOriginal
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &original) != nil || original.Receipt == nil {
		t.Fatalf("admission %d %s", w.Code, w.Body.String())
	}
	return recoveryRLSOwner{turn.fixture.playerScope, *original.Receipt, handler, token, turn.fixture.bootstrap}
}

func TestImageVideoPlayerRecoveryTwoOwnerRLSActualPostgres(t *testing.T) {
	playerVisualGeneratedPNGScenarioWithin(t, func(aTurn *privatePlaytestHTTPTurn, _ *core.ImageVideoExecutionService, aReg *productionAuthorRegistryFixture, aPlayer *httpFixture, aHandler http.Handler, _, aSelector map[string]any, aCalls *atomic.Int32, _ []byte, aStory func() string) bool {
		a := recoveryRLSAdmit(t, aTurn, aPlayer, aHandler, aSelector)
		t.Run("second_owner", func(t *testing.T) {
			f := newPrivatePlaytestHTTPUsingCurrentDatabase(t)
			draft := f.draft(t)
			grant := f.grant(t, draft, "dreamecho_rls_grant_b")
			launch := f.launch(t, privatePlaytestGrantID(grant), "dreamecho_rls_launch_b")
			turn := privatePlaytestHTTPTurnFromLaunch(t, f, grant, launch)
			turn, plan, selector := playerVisualCommittedFixtureFromTurn(t, turn)
			playerVisualGeneratedPNGScenarioFromCommitted(t, turn, plan, selector, func(bTurn *privatePlaytestHTTPTurn, _ *core.ImageVideoExecutionService, _ *productionAuthorRegistryFixture, bPlayer *httpFixture, bHandler http.Handler, _, bSelector map[string]any, bCalls *atomic.Int32, _ []byte, bStory func() string) bool {
				b := recoveryRLSAdmit(t, bTurn, bPlayer, bHandler, bSelector)
				if a.scope.PrincipalID == b.scope.PrincipalID || a.receipt.OperationID == b.receipt.OperationID {
					t.Fatal("owners or operations not distinct")
				}
				t.Logf("owner tenant equality: %v; region equality: %v", a.scope.TenantID == b.scope.TenantID, a.scope.Region == b.scope.Region)
				finance := func() string {
					// Snapshot complete owner rows, including ledger values and job state;
					// counts alone cannot detect an in-place mutation.
					rows, e := aReg.execution.admin.Query(context.Background(), `SELECT format('%I.%I',n.nspname,c.relname) FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE c.relkind IN ('r','p') AND n.nspname IN ('dreamecho_commerce','dreamecho_operations','dreamecho_world','dreamecho_interaction','dreamecho_memory','dreamecho_content') AND (SELECT count(*) FROM pg_catalog.pg_attribute a WHERE a.attrelid=c.oid AND a.attname IN ('tenant_id','principal_id','region') AND NOT a.attisdropped)=3 ORDER BY 1`)
					if e != nil {
						t.Fatal(e)
					}
					var tables []string
					for rows.Next() {
						var table string
						if e = rows.Scan(&table); e != nil {
							t.Fatal(e)
						}
						tables = append(tables, table)
					}
					if e = rows.Err(); e != nil {
						t.Fatal(e)
					}
					rows.Close()
					state := make(map[string]string, len(tables))
					for _, table := range tables {
						var raw string
						e = aReg.execution.admin.QueryRow(context.Background(), `SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb)::text FROM `+table+` x WHERE (tenant_id,principal_id,region) IN (($1,$2,$3),($4,$5,$6))`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, b.scope.TenantID, b.scope.PrincipalID, b.scope.Region).Scan(&raw)
						if e != nil {
							t.Fatalf("snapshot %s: %v", table, e)
						}
						state[table] = raw
					}
					encoded, e := json.Marshal(state)
					if e != nil {
						t.Fatal(e)
					}
					return string(encoded)
				}
				beforeFinance := finance()
				beforeA, beforeB := aStory(), bStory()
				for _, table := range []string{"dreamecho_operations.image_video_execution_jobs", "dreamecho_commerce.performance_operation_controls"} {
					var count int
					if e := aReg.execution.admin.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE operation_id IN ($1,$2)", a.receipt.OperationID, b.receipt.OperationID).Scan(&count); e != nil || count != 2 {
						t.Fatalf("actual rows %s %d %v", table, count, e)
					}
					for _, owner := range []recoveryRLSOwner{a, b} {
						expected := owner.receipt.OperationID
						check := func(scope core.Scope, want string) {
							t.Helper()
							k, e := owner.manager.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, func(ctx context.Context) error {
								tx, e := platform.Session(ctx)
								if e != nil {
									return e
								}
								var role, rowSecurity string
								var bypass, owns, enabled, forced bool
								if e = tx.QueryRow(ctx, `SELECT current_user,current_setting('row_security'),r.rolbypassrls OR r.rolsuper,c.relowner=r.oid,c.relrowsecurity,c.relforcerowsecurity FROM pg_roles r,pg_class c WHERE r.rolname=current_user AND c.oid=$1::regclass`, table).Scan(&role, &rowSecurity, &bypass, &owns, &enabled, &forced); e != nil {
									return e
								}
								if role != "dreamecho_core" || rowSecurity != "on" || bypass || owns || !enabled || !forced {
									return fmt.Errorf("unsafe role %s bypass=%v owner=%v", role, bypass, owns)
								}
								rows, e := tx.Query(ctx, "SELECT operation_id FROM "+table+" WHERE operation_id IN ($1,$2)", a.receipt.OperationID, b.receipt.OperationID)
								if e != nil {
									return e
								}
								defer rows.Close()
								var ids []string
								for rows.Next() {
									var id string
									if e = rows.Scan(&id); e != nil {
										return e
									}
									ids = append(ids, id)
								}
								if e = rows.Err(); e != nil {
									return e
								}
								if want == "" && len(ids) != 0 || want != "" && (len(ids) != 1 || ids[0] != want) {
									return fmt.Errorf("unexpected visible operations %v", ids)
								}
								return nil
							})
							if e != nil || k != platform.Committed {
								t.Fatalf("RLS %s: %v %v", table, k, e)
							}
						}
						check(owner.scope, expected)
						bad := owner.scope
						bad.PrincipalID = typed("principal", t.Name()+"missing")
						check(bad, "")
						bad = owner.scope
						bad.TenantID = typed("tenant", t.Name()+"missing")
						check(bad, "")
						bad = owner.scope
						bad.Region = "wrong-region"
						check(bad, "")
					}
				}
				for _, pair := range [][2]recoveryRLSOwner{{a, b}, {b, a}} {
					own, other := pair[0], pair[1]
					page := recoveryRLSPost(t, own.handler, own.token, "recovery-queries", "", map[string]any{"schemaVersion": "2", "pageSize": 10, "beforeOperationId": nil})
					var located domain.ImageVideoOriginalRecoveryPage
					if page.Code != 200 || json.Unmarshal(page.Body.Bytes(), &located) != nil || len(located.Originals) != 1 || located.Originals[0].OperationID != own.receipt.OperationID || located.NextBeforeOperationID != nil {
						t.Fatalf("owner recovery %d %s", page.Code, page.Body.String())
					}
					foreign := recoveryRLSPost(t, own.handler, own.token, "originals", "", map[string]any{"schemaVersion": "2", "idempotencyKey": other.receipt.IdempotencyKey, "requestFingerprint": other.receipt.RequestFingerprint})
					var missing domain.ImageVideoOriginal
					if foreign.Code != 200 || json.Unmarshal(foreign.Body.Bytes(), &missing) != nil || missing.Kind != "not_located" || missing.Receipt != nil {
						t.Fatalf("foreign original not rejected as unlocated: %d", foreign.Code)
					}
				}
				if finance() != beforeFinance || aStory() != beforeA || bStory() != beforeB || aCalls.Load() != 0 || bCalls.Load() != 0 {
					t.Fatal("recovery changed durable state or dispatched")
				}
				return true
			}, time.Minute)
		})
		return true
	}, time.Minute)
}
