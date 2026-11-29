//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	development "dreamecho.local/core/internal/identity/adapters/development"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	memory "dreamecho.local/core/internal/memory/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
)

// The token is signed by the real development issuer; only its lifetime is
// short. The actual pair, session, membership, authority and grant stay valid.
func playtestShortSession(t *testing.T, f *privatePlaytestHTTPFixture) (string, *identity.Service, identity.Subject) {
	t.Helper()
	issuer, err := development.NewIssuer([]byte(strings.Repeat("h", 32)), true, 750*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	issued := time.Now().UTC()
	token, err := issuer.Issue(identityDomain.Session{TenantID: f.playerScope.TenantID, PrincipalID: f.playerScope.PrincipalID, Region: f.playerScope.Region, SessionEpoch: 23, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Player}}, issued)
	if err != nil {
		t.Fatal(err)
	}
	ids := identity.NewService(issuer, identityDB.NewMembershipReader())
	subject, err := ids.Decode(token, issued)
	if err != nil {
		t.Fatal("real short PLAYER Subject", err)
	}
	return token, ids, subject
}

func playtestExpiryScope(scope core.Scope) platform.Scope {
	return platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}
}

func playtestLockBranch(t *testing.T, f *privatePlaytestHTTPFixture, scope core.Scope) (pgx.Tx, int) {
	t.Helper()
	locker, err := f.author.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = locker.Rollback(context.Background()) })
	var pid, rows int
	if err = locker.QueryRow(context.Background(), `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if err = locker.QueryRow(context.Background(), `SELECT 1 FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 FOR UPDATE`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID).Scan(&rows); err != nil || rows != 1 {
		t.Fatal("actual exact private branch lock", rows, err)
	}
	return locker, pid
}

// Observe the actual non-owner LOGIN waiting on this exact blocker's row lock
// while the signed token is still valid. Release only after PostgreSQL's own
// clock crossed its expiry; no mocked clock or pretend waiting notification.
func playtestWaitAcrossSessionExpiry(t *testing.T, f *privatePlaytestHTTPFixture, blocker int, subject identity.Subject) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	seenBefore, waiting, expired := false, false, false
	for time.Now().Before(deadline) {
		if err := f.author.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_stat_activity a WHERE a.datname=current_database() AND a.usename=$1 AND $2=ANY(pg_blocking_pids(a.pid)) AND a.wait_event_type='Lock'),clock_timestamp()>$3::timestamptz`, f.author.login, blocker, subject.ExpiresAt).Scan(&waiting, &expired); err != nil {
			t.Fatal(err)
		}
		seenBefore = seenBefore || (waiting && !expired)
		if waiting && expired {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !seenBefore || !waiting || !expired {
		t.Fatalf("real short Subject did not enter branch wait before expiry: before=%v waiting=%v expired=%v", seenBefore, waiting, expired)
	}
	t.Log("Observed actual configured Core LOGIN waiting before JWT expiry and remaining blocked after DB-clock expiry.")
}

func playtestAssertOtherDeadlinesLive(t *testing.T, f *privatePlaytestHTTPFixture, grant string) {
	t.Helper()
	var active int
	if err := f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_identity.playtest_participant_witnesses WHERE tenant_id=$1 AND region=$2 AND (principal_id=$3 OR principal_id=$4) AND session_present AND session_active AND membership_present AND membership_valid_until>clock_timestamp()+interval '1 minute' AND authority_present AND authority_ready AND proof_expires_at>clock_timestamp()+interval '1 minute'`, f.playerScope.TenantID, f.playerScope.Region, f.author.scope.PrincipalID, f.playerScope.PrincipalID).Scan(&active); err != nil || active != 2 {
		t.Fatal("test changed a real participant gate instead of just the JWT deadline", active, err)
	}
	var future bool
	if err := f.author.pool.QueryRow(context.Background(), `SELECT expires_at>clock_timestamp()+interval '1 minute' AND projection_json IS NOT NULL FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1`, grant).Scan(&future); err != nil || !future {
		t.Fatal("grant naturally expired or lost its projection", future, err)
	}
}

// Compare the actual persisted rows, including the accepted input body and
// source journal, rather than inferring rollback from the HTTP response. The
// table names are fixed test constants; each fixture owns its isolated DB.
func playtestExpiryPersistedRows(t *testing.T, f *privatePlaytestHTTPFixture, scope core.Scope) map[string]string {
	t.Helper()
	rows := make(map[string]string)
	for _, table := range []string{
		"dreamecho_memory.sources", "dreamecho_memory.source_changes", "dreamecho_memory.projection_clocks",
		"dreamecho_memory.context_receipts", "dreamecho_memory.lineage_plans",
		"dreamecho_interaction.turns", "dreamecho_interaction.turn_controls",
		"dreamecho_commerce.reservations", "dreamecho_commerce.provider_usage_receipts",
		"dreamecho_operations.dispatch_authorizations", "dreamecho_world.branches",
	} {
		var body string
		query := fmt.Sprintf(`SELECT coalesce(jsonb_agg(to_jsonb(s) ORDER BY to_jsonb(s)::text),'[]'::jsonb)::text FROM %s s WHERE instance_id=$1`, table)
		if err := f.author.pool.QueryRow(context.Background(), query, scope.InstanceID).Scan(&body); err != nil {
			t.Fatal("read actual persisted expiry boundary", table, err)
		}
		rows[table] = body
	}
	return rows
}

func playtestAssertExpiryRollback(t *testing.T, before, after map[string]string) {
	t.Helper()
	for table, original := range before {
		if after[table] != original {
			t.Errorf("expired Subject changed actual persisted %s rows\nbefore: %s\nafter:  %s", table, original, after[table])
		}
	}
}

func TestPrivatePlaytestHTTPSessionExpiryAtAcceptTailRollsBackActualTurnAndHold(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grant := f.grant(t, draft, "private_session_tail_grant_01")
	grantID := privatePlaytestGrantID(grant)
	launch := f.launch(t, grantID, "private_session_tail_launch_01")
	instance := launch["receipt"].(map[string]any)["instance"].(map[string]any)
	scope := f.playerScope
	scope.InstanceID = instance["instanceId"].(string)
	scope.BranchID = instance["rootBranchId"].(string)
	k, err := f.bootstrap.Within(context.Background(), playtestExpiryScope(scope), func(ctx context.Context) error {
		_, e := f.author.config.Commerce.SeedDevelopmentCredits(ctx, commerce.Scope(scope), "CREDIT", "private-session-expiry-test-wallet", 100)
		return e
	})
	if err != nil || k != platform.Committed {
		t.Fatal("actual test wallet seed", k, err)
	}
	intent := map[string]any{"type": "say", "text": "This response must not be accepted after this token expires."}
	action := map[string]any{"branchId": scope.BranchID, "intent": intent, "expectedWorldRevision": 0}
	quote := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "private_session_tail_quote_01"), 201)
	command := map[string]any{"clientMessageId": f.author.id("clientmsg", "private-session-expiry"), "locale": "en-US", "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": intent}
	before := playtestExpiryPersistedRows(t, f, scope)
	locker, pid := playtestLockBranch(t, f, scope)
	token, _, subject := playtestShortSession(t, f)
	shortHTTP := *f.player
	shortHTTP.token = token
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- shortHTTP.call("POST", "/api/dreamecho/v1/timeline-branches/"+scope.BranchID+"/turns", string(privatePlaytestJSON(t, command)), "private_session_tail_turn_01")
	}()
	playtestWaitAcrossSessionExpiry(t, f, pid, subject)
	if err = locker.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	var response *httptest.ResponseRecorder
	select {
	case response = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("expired HTTP transaction did not finish after the actual lock release")
	}
	playtestAssertOtherDeadlinesLive(t, f, grantID)
	playtestAssertExpiryRollback(t, before, playtestExpiryPersistedRows(t, f, scope))
	var turns, reservations, dispatches, provider, active int
	if err = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_interaction.turns WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_commerce.reservations WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_world.branches WHERE instance_id=$1 AND active_turn_id IS NOT NULL)`, scope.InstanceID).Scan(&turns, &reservations, &dispatches, &provider, &active); err != nil {
		t.Fatal(err)
	}
	var held int64
	k, err = f.bootstrap.Within(context.Background(), playtestExpiryScope(scope), func(ctx context.Context) error {
		wallet, e := f.author.config.Commerce.Wallet(ctx, commerce.Scope(scope), "CREDIT")
		held = int64(wallet.Held)
		return e
	})
	if err != nil || k != platform.Committed {
		t.Fatal("inspect real unchanged wallet", k, err)
	}
	if response.Code != 401 || turns != 0 || reservations != 0 || dispatches != 0 || provider != 0 || active != 0 || held != 0 {
		t.Fatalf("JWT expired during an admitted branch wait but write escaped: HTTP=%d turns=%d reservations=%d dispatches=%d provider=%d active=%d held=%d body=%s", response.Code, turns, reservations, dispatches, provider, active, held, response.Body.String())
	}
	t.Log("Expired Accept rolled back actual input/source journal/projection clocks/turn/control/reservation/branch rows; held=0, dispatch=0, provider=0.")
}

func TestPrivatePlaytestHTTPSessionExpiryAtDispatchTailNeverMintsPermitOrConsumesBudget(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	scope := p.location.Scope
	id := core.Identity(p.location.Identity)
	inspection, err := f.coordinator.InspectOriginalCommit(p.ctx, scope, id)
	if err != nil || inspection.Snapshot.Accepted.InputSourceID == "" {
		t.Fatal("actual accepted original required", err)
	}
	var compiled memory.CompiledContext
	var input memory.SourceContent
	k, err := f.bootstrap.Within(context.Background(), playtestExpiryScope(scope), func(ctx context.Context) error {
		state, e := f.author.config.World.Read(ctx, world.Scope(scope))
		if e != nil {
			return e
		}
		compiled, e = f.author.config.Memory.Compile(ctx, memory.Scope(scope), memory.CompileCommand{ContextID: f.author.id("context", "private-session-tail-dispatch"), RunID: id.RunID, TurnID: id.TurnID, SceneID: state.SceneID, Role: "actor", Projection: "public", ObserverID: state.PresentCharacterIDs[0], Purpose: "character_response", PolicyVersion: digest("private-session-tail-policy"), BudgetVersion: digest("private-session-tail-budget"), ParticipantCharacterIDs: state.PresentCharacterIDs, World: memory.WorldPerception{SceneID: state.SceneID, WorldRevision: state.Revision, VisibleCharacterIDs: state.PresentCharacterIDs, VisibleItemIDs: []string{}, AllowedActions: []string{"say", "choose", "explore", "use_item"}, ObservationRefs: []string{}, Sources: []memory.SourceRef{}}, MaxBytes: 65536})
		if e != nil {
			return e
		}
		input, e = f.author.config.Memory.ReadSourceBody(ctx, memory.Scope(scope), inspection.Snapshot.Accepted.InputSourceID)
		return e
	})
	if err != nil || k != platform.Committed {
		t.Fatal("compile real mandatory private ingress context", k, err)
	}
	builder, err := bridge.NewAssembler(f.validator, []byte(strings.Repeat("k", 32)), bridge.StepInput{Context: compiled, Input: input, IntentJSON: []byte(input.Text), ProviderIdentity: "deterministic-fixture:test-only", ProviderIdempotencyKey: "private-session-tail-provider", CostUpperBound: "0", CostCurrency: "USD", Lifetime: 90 * time.Second})
	if err != nil {
		t.Fatal("real runtime-boundary assembler", err)
	}
	command := builder.Bind(core.DispatchCommand{Identity: id, DispatchID: f.author.id("dispatch", "private-session-tail"), ProviderCallID: f.author.id("providercall", "private-session-tail"), StepID: f.author.id("step", "private-session-tail"), ConsumptionOperationID: f.author.id("operation", "private-session-tail"), RouteHash: digest("fixture-route"), PlanRevision: 1, CallAttempt: 1, Fence: inspection.Snapshot.Fence, AuthorityGeneration: inspection.Snapshot.AuthorityGeneration, ExpectedRevision: inspection.Snapshot.Accepted.AcceptedRevision, BudgetKind: "NORMAL"})
	command.LineagePlan = &memory.LineagePlan{Identity: memory.LineagePlanIdentity{TurnID: id.TurnID, RunID: id.RunID, CommitKey: id.CommitKey, Fence: command.Fence, AuthorityGeneration: command.AuthorityGeneration, PlanRevision: 1}, CandidateSourceID: f.author.id("source", "private-session-tail-candidate"), DeliverySourceID: f.author.id("source", "private-session-tail-delivery"), ContextBindingHash: digest("private-session-tail-context-binding"), Sources: builder.Manifest().Sources}
	before := playtestExpiryPersistedRows(t, f, scope)
	locker, pid := playtestLockBranch(t, f, scope)
	_, ids, subject := playtestShortSession(t, f)
	config := f.author.config
	config.UnitOfWork = composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(f.bootstrap), ids, time.Now)
	config.EntryGate = core.NewPrivatePlaytestGate(ids, f.content, config.World, config.Store, config.Authority)
	service := core.New(config)
	type outcome struct {
		admission core.DispatchAdmission
		err       error
	}
	done := make(chan outcome, 1)
	go func() {
		a, e := service.AdmitDispatch(core.WithSubject(context.Background(), subject, "PLAYER"), scope, command, builder)
		done <- outcome{a, e}
	}()
	playtestWaitAcrossSessionExpiry(t, f, pid, subject)
	if err = locker.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	var result outcome
	select {
	case result = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("expired dispatch transaction did not finish after the actual lock release")
	}
	playtestAssertOtherDeadlinesLive(t, f, privatePlaytestGrantID(p.grant))
	playtestAssertExpiryRollback(t, before, playtestExpiryPersistedRows(t, f, scope))
	var used, dispatches, provider int
	if err = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT normal_calls_used+extra_calls_used FROM dreamecho_interaction.turn_controls WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE turn_id=$1)`, id.TurnID).Scan(&used, &dispatches, &provider); err != nil {
		t.Fatal(err)
	}
	if result.admission.Knowledge != core.KnownNotCommitted || result.admission.Permit != nil || !errors.Is(result.err, identity.ErrUnauthorized) || used != 0 || dispatches != 0 || provider != 0 {
		t.Fatalf("JWT expiry consumed a private supplier dispatch: knowledge=%v permit=%v error=%v used=%d authorizations=%d provider=%d", result.admission.Knowledge, result.admission.Permit != nil, result.err, used, dispatches, provider)
	}
	// The old accepted original remains known and funded. Expiry is neither an
	// abort receipt nor evidence authorizing a refund of its existing hold.
	after, err := f.coordinator.InspectOriginalCommit(p.ctx, scope, id)
	if err != nil || after.Snapshot.Accepted.Identity != id || after.Snapshot.HeldUnits != 1 || after.Snapshot.AbortReceipt != nil || after.Snapshot.Receipt != nil {
		t.Fatal("expired dispatch rewrote the accepted original or refunded its hold", after, err)
	}
	t.Log("Expired dispatch rolled back actual input/source journal/lineage/control/dispatch rows; original hold=1, used=0, permit=false, provider=0, no terminal/refund receipt.")
}
