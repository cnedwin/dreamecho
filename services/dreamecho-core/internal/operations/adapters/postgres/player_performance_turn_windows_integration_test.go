//go:build integration

package postgres_test

import (
	"context"
	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	domain "dreamecho.local/core/internal/operations/domain"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"strings"
	"testing"
	"time"
)

// The explicit fixture variant changes only this reviewed offer's free limits to1 and
// hard limits to3. Every CURRENT window transition below uses real public free
// admission and known-negative release. Only a past counter row is seeded by
// the explicit SQL-superuser fixture path as a historical comparison value.
func TestCorePlayerRetailHistoricalQuotaWindowCannotChargeAfterCurrentFreeReopens(t *testing.T) {
	for _, calendar := range []string{"day", "month"} {
		t.Run(calendar, func(t *testing.T) {
			p := newPlayerRetailFixtureWithQuota(t, "player-retail-history-"+calendar, true)
			rawFree := p.request(t, p.quote, "history-free-input")
			free := decodeContentHTTP(t, p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(rawFree), "player_history_free_01"), 202)
			other := p.newWorld(t, "player_history_other_world")
			paid := p.issueQuote(t, other, "player_history_paid_quote_02")
			q := paid["quote"].(map[string]any)
			terms := q["terms"].(map[string]any)
			meta := q["metadata"].(map[string]any)
			if terms["price"].(map[string]any)["chargeKind"] != "diamonds" || terms["price"].(map[string]any)["chargeUnits"] != "7" {
				t.Fatal("actual free reservation must make next reviewed quote paid", terms["price"])
			}
			decodeContentHTTP(t, p.player.call("POST", "/api/dreamecho/v1/runs/"+free["runId"].(string)+"/cancellations", `{"reason":"user_requested"}`, "player_history_free_cancel_01"), 200)
			var key string
			var freeNow int
			e := p.op.pool.QueryRow(context.Background(), `SELECT q.private_json::jsonb->'plan'->'freeBasis'->'rule'->>'key',(SELECT coalesce(sum(free_used+free_reserved),0)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1)FROM dreamecho_commerce.performance_retail_quotes q WHERE q.tenant_id=$1 AND q.quote_id=$2`, p.scope.TenantID, meta["quoteId"]).Scan(&key, &freeNow)
			if e != nil || key == "" || freeNow != 0 {
				t.Fatal("actual current whole free basis did not reopen", key, freeNow, e)
			}
			now := time.Now().UTC()
			start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -2)
			end := start.AddDate(0, 0, 1)
			if calendar == "month" {
				start = time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, time.UTC)
				end = start.AddDate(0, 1, 0)
			}
			if _, e = p.op.pool.Exec(context.Background(), `INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end,hard_used,hard_reserved,free_used,free_reserved)VALUES($1,$2,$3,$4,$5,$6,$7,1,0,1,0)`, p.scope.TenantID, p.scope.PrincipalID, p.scope.Region, key, calendar, start, end); e != nil {
				t.Fatal("controlled past-window counter fixture", e)
			}
			raw := p.request(t, paid, "history-raw-paid-input")
			var request struct {
				ClientMessageID string          `json:"clientMessageId"`
				Intent          json.RawMessage `json:"intent"`
			}
			if json.Unmarshal(raw, &request) != nil {
				t.Fatal("actual captured request")
			}
			c := p.op.command("history-raw-paid")
			c.ClientMessageID = request.ClientMessageID
			c.Locale = "en-US"
			c.ExpectedRevision = 0
			c.RequestJSON = raw
			c.IntentJSON = request.Intent
			c.Identity.InputFingerprint, _ = core.RequestFingerprint(other, c)
			actor := commerce.PlayerTurnActor{Scope: commerce.PlayerTurnScope(other), SessionEpoch: 19, AuthorizationVersion: 1, SubjectExpiresAt: time.Now().UTC().Add(10 * time.Minute).Format(time.RFC3339Nano)}
			store := commerceDB.NewPlayerTurnStore()
			quotes := commerce.NewPerformanceQuoteService(commerceDB.NewPerformanceQuoteStore(), loadHTTPValidator(t), commerce.PerformanceQuoteOptions{})
			before := retailFinancialCounts(t, p.player)
			k, e := p.op.config.UnitOfWork.Within(context.Background(), other, func(ctx context.Context) error {
				if _, e := quotes.ReadFundingInputs(ctx, commerce.ChargeActor{TenantID: other.TenantID, PrincipalID: other.PrincipalID, Region: other.Region, InstanceID: other.InstanceID, BranchID: other.BranchID, RequiredRole: "PLAYER", SessionEpoch: 19, AuthorizationVersion: 1, Intent: "quote_create", PurposeKind: "world_turn"}); e != nil {
					return e
				}
				if _, e := p.op.config.Memory.LockGovernance(ctx, memory.Scope(other)); e != nil {
					return e
				}
				branch, e := p.op.config.World.LockBranch(ctx, world.Scope(other))
				if e != nil {
					return e
				}
				authority, e := p.op.config.Store.Authority(ctx, other, true)
				if e != nil {
					return e
				}
				intent := performanceCanonical(t, json.RawMessage(c.IntentJSON))
				if _, e = p.op.config.Memory.CreateInputSource(ctx, memory.Scope(other), memory.InputSource{SourceID: c.InputSourceID, Kind: "message", Text: intent, BodyHash: digest(intent)}); e != nil {
					return e
				}
				if _, e = p.op.config.Interaction.Accept(ctx, interaction.Scope(other), interaction.Admission{Identity: c.Identity, OperationID: c.OperationID, ClientMessageID: c.ClientMessageID, IdempotencyKey: c.IdempotencyKey, ExpectedRevision: 0, AcceptedRevision: 0, RetailQuoteID: meta["quoteId"].(string), ReservedUnits: 7, InputSourceID: c.InputSourceID, Locale: "en-US", AuthorityGeneration: authority.Generation, Fence: c.Fence}); e != nil {
					return e
				}
				locked, e := store.LockPlayerTurnFunding(ctx, actor, meta["quoteId"].(string))
				if e != nil {
					return e
				}
				_, e = store.AppendPlayerTurnAdmission(ctx, commerce.PlayerTurnCommand{Actor: actor, Identity: commerce.PlayerTurnIdentity{TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, OperationID: c.OperationID, CommitKey: c.Identity.CommitKey, RequestFingerprint: c.Identity.InputFingerprint}, Acceptance: commerce.PlayerTurnAcceptance{QuoteID: meta["quoteId"].(string), QuoteTag: meta["etag"].(string), PriceVersion: terms["price"].(map[string]any)["priceVersion"].(string), TaskHash: digest(performanceCanonical(t, terms["task"]))}, InputSourceID: c.InputSourceID, InputHash: digest(string(p.input)), InputCanonicalBytes: uint64(len(p.input)), AuthorityGeneration: authority.Generation, CanonicalRouteJSON: p.logicalRoute(t)}, locked)
				if e != nil {
					return e
				}
				if e = p.op.config.World.SetActiveTurn(ctx, world.Scope(other), branch.Revision, "", c.Identity.TurnID); e != nil {
					return e
				}
				return p.op.config.Store.RegisterAccepted(ctx, domain.AcceptedWork{Location: domain.Location{Scope: other, Identity: domain.Identity(c.Identity), OperationID: c.OperationID, SessionEpoch: 19}, JobID: c.JobID, OutboxEventID: c.AcceptedEventID, Fence: c.Fence})
			})
			if k == core.Committed {
				t.Fatal("historical " + calendar + " bucket authorized actual paid World admission despite reopened current free basis")
			}
			var pgerr *pgconn.PgError
			if e == nil || k != core.KnownNotCommitted || !errors.As(e, &pgerr) || pgerr.Code != "23514" || !strings.Contains(pgerr.Message, "Paid World quote gained free capacity") {
				t.Fatalf("must fail actual current-window SQL fair-pricing guard: knowledge=%v error=%v pg=%+v", k, e, pgerr)
			}
			if before != retailFinancialCounts(t, p.player) {
				t.Fatal("rejected historical-window attempt changed wallet/turn/quota resources")
			}
		})
	}
}
