//go:build integration

package postgres_test

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func (f *privatePlaytestHTTPFixture) starterBody(t *testing.T) []byte {
	var request struct {
		Locale             string
		ClientCapabilities json.RawMessage
	}
	if json.Unmarshal(f.launchBody(t), &request) != nil {
		t.Fatal("invalid fixed capabilities")
	}
	return privatePlaytestJSON(t, map[string]any{"publishedContentVersion": f.starterHash, "locale": request.Locale, "clientCapabilities": request.ClientCapabilities})
}
func TestPrivatePlaytestHTTPWorldOriginalKeysCannotCrossOperation(t *testing.T) {
	for _, first := range []string{"starter", "private"} {
		t.Run(first, func(t *testing.T) {
			f := newPrivatePlaytestHTTP(t)
			draft := f.draft(t)
			grantID := privatePlaytestGrantID(f.grant(t, draft, "private_playtest_http_grant_01"))
			key := "shared_world_original_key_01"
			if first == "starter" {
				privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/world-instances", string(f.starterBody(t)), key), 201)
			} else {
				f.launch(t, grantID, key)
			}
			var value map[string]any
			if first == "starter" {
				value = privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+grantID+"/world-instances", string(f.launchBody(t)), key), 409)
			} else {
				value = privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/world-instances", string(f.starterBody(t)), key), 409)
			}
			if value["errorCode"] != "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT" {
				t.Fatal("world key crossed operation domain", value)
			}
			var n int
			if e := f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_world.creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND idempotency_key=$3`, f.playerScope.TenantID, f.playerScope.PrincipalID, key).Scan(&n); e != nil || n != 1 {
				t.Fatal("cross-operation key created two original worlds", n, e)
			}
		})
	}
}
func TestPrivatePlaytestHTTPConcurrentCrossOperationKeyHasOneWinner(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grantID := privatePlaytestGrantID(f.grant(t, draft, "private_playtest_http_grant_01"))
	key := "shared_world_concurrent_key_01"
	start := make(chan struct{})
	results := make(chan struct {
		status int
		body   string
	}, 2)
	for _, private := range []bool{false, true} {
		go func(private bool) {
			<-start
			path := "/api/dreamecho/v1/world-instances"
			body := f.starterBody(t)
			if private {
				path = "/api/dreamecho/v1/private-playtests/" + grantID + "/world-instances"
				body = f.launchBody(t)
			}
			w := f.player.call("POST", path, string(body), key)
			results <- struct {
				status int
				body   string
			}{w.Code, w.Body.String()}
		}(private)
	}
	close(start)
	winners, conflicts := 0, 0
	for i := 0; i < 2; i++ {
		r := <-results
		switch r.status {
		case 201:
			winners++
		case 409:
			conflicts++
			if !strings.Contains(r.body, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT") {
				t.Fatal("race lost operation distinction", r.body)
			}
		default:
			t.Fatal("cross-operation race unexpected status", r.status, r.body)
		}
	}
	if winners != 1 || conflicts != 1 {
		t.Fatal("cross-operation race did not yield exactly one admission", winners, conflicts)
	}
	var n int
	if e := f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_world.creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND idempotency_key=$3`, f.playerScope.TenantID, f.playerScope.PrincipalID, key).Scan(&n); e != nil || n != 1 {
		t.Fatal("race committed duplicate originals", n, e)
	}
}

func TestPrivatePlaytestHTTPUnknownAuthorityProofNeverBecomesKnownUnavailable(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	result, e := p.engine(t, realPythonRuntime(t, f.validator)).Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || result.Snapshot.Receipt == nil {
		t.Fatal("actual active source plan required", e)
	}
	var request struct{ ClientCapabilities json.RawMessage }
	_ = json.Unmarshal(f.launchBody(t), &request)
	for _, mode := range []string{"error", "history", "hash"} {
		t.Run(mode, func(t *testing.T) {
			f.authorityFault.mode = mode
			calls := []struct{ method, path, body string }{
				{"GET", "/api/dreamecho/v1/private-playtests/" + privatePlaytestGrantID(p.grant), ""},
				{"GET", "/api/dreamecho/v1/world-instances/" + p.location.Scope.InstanceID + "/entry-view", ""},
				{"POST", "/api/dreamecho/v1/presentation-read-queries", string(privatePlaytestJSON(t, map[string]any{"runId": p.location.Identity.RunID, "clientCapabilities": request.ClientCapabilities}))},
			}
			for _, call := range calls {
				w := f.player.call(call.method, call.path, call.body, "")
				v := privatePlaytestHTTPValue(t, w, 503)
				if v["kind"] != nil || strings.Contains(w.Body.String(), "HTTP actual") || strings.Contains(w.Body.String(), `"receipt"`) || strings.Contains(w.Body.String(), `"projection"`) {
					t.Fatal("unknown proof released prepared current state", w.Body.String())
				}
			}
			f.authorityFault.mode = ""
		})
	}
	current := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+p.location.Scope.InstanceID+"/entry-view", "", ""), 200)
	if current["kind"] != "available" {
		t.Fatal("read-only proof fault changed actual source/grant")
	}
}

func TestPrivatePlaytestHTTPBothLeasesRespectActualIssuerAuthorizationDeadline(t *testing.T) {
	for _, limit := range []string{"membership", "authority_proof"} {
		t.Run(limit, func(t *testing.T) {
			f := newPrivatePlaytestHTTP(t)
			draft := f.draft(t)
			var deadline time.Time
			s := f.author.scope
			k, e := f.bootstrap.Within(context.Background(), platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				if limit == "membership" {
					return tx.QueryRow(ctx, `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '8 seconds' WHERE membership_id=$1 RETURNING valid_until`, f.author.id("membership", "paired-author")).Scan(&deadline)
				}
				return tx.QueryRow(ctx, `UPDATE dreamecho_operations.authority_continuity SET proof_expires_at=clock_timestamp()+interval '8 seconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 RETURNING proof_expires_at`, s.TenantID, s.PrincipalID, s.Region).Scan(&deadline)
			})
			if e != nil || k != platform.Committed {
				t.Fatal("real issuer deadline update", k, e)
			}
			grant := f.grant(t, draft, "private_playtest_http_grant_01")
			launch := f.launch(t, privatePlaytestGrantID(grant), "private_playtest_http_launch_01")
			entry := launch["entryView"].(map[string]any)
			expires, e := time.Parse(time.RFC3339Nano, entry["lease"].(map[string]any)["expiresAt"].(string))
			if e != nil || expires.After(deadline) {
				t.Fatal("entry lease outlived actual issuer deadline", expires, deadline, e)
			}
			p := privatePlaytestHTTPTurnFromLaunch(t, f, grant, launch)
			result, e := p.engine(t, realPythonRuntime(t, f.validator)).Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
			if e != nil || result.Snapshot.Receipt == nil {
				t.Fatal("actual fixture plan within live short authorization", e)
			}
			var request struct{ ClientCapabilities json.RawMessage }
			_ = json.Unmarshal(f.launchBody(t), &request)
			view := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/presentation-read-queries", string(privatePlaytestJSON(t, map[string]any{"runId": p.location.Identity.RunID, "clientCapabilities": request.ClientCapabilities})), ""), 200)
			if view["kind"] != "ready" {
				t.Fatal("live short authorization hid completed plan", view)
			}
			expires, e = time.Parse(time.RFC3339Nano, view["admission"].(map[string]any)["expiresAt"].(string))
			if e != nil || expires.After(deadline) {
				t.Fatal("presentation lease outlived actual issuer deadline", expires, deadline, e)
			}
		})
	}
}

func TestPrivatePlaytestHTTPActualIssuerSessionDisableAbortsUnpurchasedOriginal(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	s := f.author.scope
	k, e := f.bootstrap.Within(context.Background(), platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, s.TenantID, s.PrincipalID, s.Region)
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("real author session deactivation", k, e)
	}
	result, e := p.engine(t, realPythonRuntime(t, f.validator)).Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e == nil || result.Knowledge != core.Committed || result.Snapshot.BusinessOutcome != "ABORTED" || result.Snapshot.AbortReceipt == nil || result.Snapshot.HeldUnits != 0 || result.Snapshot.ReleasedUnits != 1 {
		t.Fatalf("actual peer session disable lost known closure %+v %v", result, e)
	}
	var calls int
	if e = f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1`, p.location.Identity.TurnID).Scan(&calls); e != nil || calls != 0 {
		t.Fatal("disabled peer still purchased work", calls, e)
	}
	run := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/runs/"+p.location.Identity.RunID, "", ""), 200)
	if run["businessOutcome"] != "aborted" {
		t.Fatal("PLAYER lost original metadata after AUTHOR session disable", run)
	}
}
