//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	development "dreamecho.local/core/internal/identity/adapters/development"
	identity "dreamecho.local/core/internal/identity/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	candidates "dreamecho.local/core/internal/operations/adapters/candidate"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5/pgxpool"
)

// This fault hides only the local acknowledgement after a real database COMMIT.
// It neither supplies authority evidence nor fabricates any business row.
type privatePlaytestHTTPKnowledgeFault struct {
	inner                   ports.UnitOfWork
	read                    bool
	objectReadOnly          bool
	afterSuccessfulDispatch func()
	successfulDispatchFired atomic.Bool
	table, key              string
	fired                   atomic.Bool
}

func (u *privatePlaytestHTTPKnowledgeFault) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	inserted := false
	successfulDispatchInserted := false
	k, e := u.inner.Within(ctx, s, func(txctx context.Context) error {
		count := func() (int, error) {
			if u.key == "" {
				return 0, nil
			}
			query := ""
			switch u.table {
			case "grant":
				query = `SELECT count(*) FROM dreamecho_content.private_playtest_operation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`
			case "launch":
				query = `SELECT count(*) FROM dreamecho_world.creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_type='playtest.world.create' AND idempotency_key=$4`
			}
			if query == "" {
				return 0, nil
			}
			tx, _ := platform.Session(txctx)
			var n int
			e := tx.QueryRow(txctx, query, s.TenantID, s.PrincipalID, s.Region, u.key).Scan(&n)
			return n, e
		}
		successfulDispatchCount := func() (int, error) {
			if u.afterSuccessfulDispatch == nil {
				return 0, nil
			}
			tx, _ := platform.Session(txctx)
			var n int
			e := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_operations.dispatch_outcomes WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND outcome='SUCCEEDED'`, s.TenantID, s.PrincipalID, s.Region).Scan(&n)
			return n, e
		}
		successfulBefore, e := successfulDispatchCount()
		if e != nil {
			return e
		}
		before, e := count()
		if e != nil {
			return e
		}
		if e = fn(txctx); e != nil {
			return e
		}
		after, e := count()
		if e != nil {
			return e
		}
		successfulAfter, e := successfulDispatchCount()
		successfulDispatchInserted = successfulAfter > successfulBefore
		inserted = after > before
		return e
	})
	if e == nil && k == domain.Committed && successfulDispatchInserted && u.successfulDispatchFired.CompareAndSwap(false, true) {
		u.afterSuccessfulDispatch()
	}
	if e == nil && k == domain.Committed && (inserted || (u.read && (!u.objectReadOnly || s.InstanceID != ""))) && u.fired.CompareAndSwap(false, true) {
		return domain.Reconciling, core.ErrReconciliationRequired
	}
	return k, e
}
func (u *privatePlaytestHTTPKnowledgeFault) armRead() {
	u.read = true
	u.objectReadOnly = false
	u.key = ""
	u.table = ""
	u.fired.Store(false)
}
func (u *privatePlaytestHTTPKnowledgeFault) armObjectRead() { u.armRead(); u.objectReadOnly = true }
func (u *privatePlaytestHTTPKnowledgeFault) armWrite(table, key string) {
	u.read = false
	u.objectReadOnly = false
	u.table = table
	u.key = key
	u.fired.Store(false)
}
func (u *privatePlaytestHTTPKnowledgeFault) clear() {
	u.read = false
	u.objectReadOnly = false
	u.key = ""
	u.table = ""
	u.fired.Store(false)
}

type privatePlaytestHTTPFixture struct {
	author, player *httpFixture
	content        *content.Service
	fault          *privatePlaytestHTTPKnowledgeFault
	draftBody      []byte
	coordinator    *core.Service
	validator      *wire.Validator
	playerSubject  identity.Subject
	identity       *identity.Service
	playerScope    core.Scope
	bootstrap      *platform.Manager
	authorityFault *privatePlaytestHTTPAuthorityFault
	starterHash    string
	storeFault     *privatePlaytestHTTPStoreFault
}

// This narrow fault removes only the application counter. All operations and
// storage remain the real PostgreSQL Store so the database boundary can be tested.
type privatePlaytestHTTPStoreFault struct {
	*adapter.Store
	forgetTurnCount bool
}

func (s *privatePlaytestHTTPStoreFault) CountPlaytestAcceptedTurns(ctx context.Context, scope domain.Scope) (uint64, error) {
	if s.forgetTurnCount {
		return 0, nil
	}
	return s.Store.CountPlaytestAcceptedTurns(ctx, scope)
}

// Normal verification always uses the real attached primary witness. Failure
// modes remove evidence; they cannot manufacture authority or database facts.
type privatePlaytestHTTPAuthorityFault struct {
	inner ports.AuthorityVerifier
	mode  string
}

func (v *privatePlaytestHTTPAuthorityFault) Verify(ctx context.Context, s domain.Scope, a domain.Authority) (domain.AuthorityEvidence, error) {
	e, err := v.inner.Verify(ctx, s, a)
	if err != nil {
		return e, err
	}
	switch v.mode {
	case "error":
		return domain.AuthorityEvidence{}, core.ErrAuthority
	case "history":
		e.HistoryVerified = false
	case "hash":
		e.EvidenceHash = ""
	}
	return e, nil
}

func newPrivatePlaytestHTTP(t *testing.T, configure ...func(*core.Config)) *privatePlaytestHTTPFixture {
	t.Helper()
	privatePlaytestOwnedDatabase(t)
	return newPrivatePlaytestHTTPUsingCurrentDatabase(t, configure...)
}

func newPrivatePlaytestHTTPWithPublicConfig(t *testing.T, configureCore func(*core.Config), configurePublic func(*core.PublicCoreConfig)) *privatePlaytestHTTPFixture {
	t.Helper()
	privatePlaytestOwnedDatabase(t)
	var configure []func(*core.Config)
	if configureCore != nil {
		configure = append(configure, configureCore)
	}
	return newPrivatePlaytestHTTPUsingCurrentDatabaseConfigured(t, configurePublic, configure...)
}

func newPrivatePlaytestHTTPUsingCurrentDatabase(t *testing.T, configure ...func(*core.Config)) *privatePlaytestHTTPFixture {
	t.Helper()
	return newPrivatePlaytestHTTPUsingCurrentDatabaseConfigured(t, nil, configure...)
}

func newPrivatePlaytestHTTPUsingCurrentDatabaseConfigured(t *testing.T, configurePublic func(*core.PublicCoreConfig), configure ...func(*core.Config)) *privatePlaytestHTTPFixture {
	t.Helper()
	f := newScopedFixture(t, false, "private-playtest-http")
	attached, ok := f.config.Authority.(*adapter.AttachedPrimaryWitness)
	if !ok {
		t.Fatal("real attached primary witness required")
	}
	viewer := core.Scope{TenantID: f.scope.TenantID, PrincipalID: f.id("principal", "paired-player"), Region: f.scope.Region}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,17,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,'AUTHOR',1,clock_timestamp()+interval '1 hour')`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "paired-author"))
		return e
	})
	k, e := f.config.UnitOfWork.Within(context.Background(), viewer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, viewer.TenantID, viewer.PrincipalID, viewer.Region); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,23,1,true)`, viewer.TenantID, viewer.PrincipalID, viewer.Region); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,'PLAYER',1,clock_timestamp()+interval '1 hour')`, viewer.TenantID, viewer.PrincipalID, viewer.Region, f.id("membership", "paired-player")); e != nil {
			return e
		}
		return attached.InitializeDevelopmentAuthority(ctx, viewer, time.Now().Add(time.Hour))
	})
	if e != nil || k != core.Committed {
		t.Fatal("actual paired authority initialization", k, e)
	}
	validator := loadHTTPValidator(t)
	result := &privatePlaytestHTTPFixture{content: content.NewService(contentDB.NewStore(), definition.NewDecoder(validator)), validator: validator, playerScope: viewer}
	var ids *identity.Service
	h := realHTTPUsingRole(t, f, 17, identityDomain.Author, func(c *core.PublicCoreConfig) {
		ids = c.Identity
		result.identity = c.Identity
		c.Content = result.content
		c.PrivatePlaytestEnabled = true
		result.fault = &privatePlaytestHTTPKnowledgeFault{inner: c.UnitOfWork}
		c.UnitOfWork = result.fault
		result.authorityFault = &privatePlaytestHTTPAuthorityFault{inner: f.config.Authority}
		actualStore, ok := f.config.Store.(*adapter.Store)
		if !ok {
			t.Fatal("actual PostgreSQL Store required")
		}
		result.storeFault = &privatePlaytestHTTPStoreFault{Store: actualStore}
		gate := core.NewPrivatePlaytestGate(c.Identity, c.Content, c.World, result.storeFault, result.authorityFault)
		c.EntryGate = gate
		policy, e := composition.NewDevelopmentPricePolicy(true)
		if e != nil {
			t.Fatal(e)
		}
		cc := f.config
		cc.UnitOfWork = c.UnitOfWork
		cc.EntryGate = gate
		cc.Authority = result.authorityFault
		cc.Store = result.storeFault
		cc.PricePolicy = policy
		cc.CandidateDecoder = candidates.NewDecoder(validator)
		cc.PresentationCompiler = presentation.NewCompiler(validator, presentation.Config{DevelopmentFixture: true, ContentVersion: digest("forbidden-global-starter-version")})
		for _, apply := range configure {
			apply(&cc)
		}
		c.Coordinator = core.New(cc)
		result.coordinator = c.Coordinator
		c.Quotes = core.NewQuoteIssuer(c.Commerce, policy, time.Now)
		storyRaw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "D1DevelopmentStory.json"))
		if e != nil {
			t.Fatal(e)
		}
		story, e := composition.NewDevelopmentStory(true, storyRaw, validator, c.PresentationAdmitter)
		if e != nil {
			t.Fatal(e)
		}
		c.WorldEntries = story
		result.starterHash = story.ContentHash()
		if configurePublic != nil {
			configurePublic(c)
		}
		if c.PublicationUGC != nil {
			gate.ConfigureApprovedExperiment(c.PublicationUGC, c.Coordinator)
		}
	})
	issuer, e := development.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	playerToken, e := issuer.Issue(identityDomain.Session{TenantID: viewer.TenantID, PrincipalID: viewer.PrincipalID, Region: viewer.Region, SessionEpoch: 23, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Player}}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	result.author = h
	player := *h
	player.token = playerToken
	result.player = &player
	configuration := digest("private-playtest-real-http-pair:" + f.id("record", "pair"))
	seed, e := f.pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer seed.Rollback(context.Background())
	if _, e = seed.Exec(context.Background(), `SET LOCAL ROLE dreamecho_migration_owner`); e != nil {
		t.Fatal(e)
	}
	if _, e = seed.Exec(context.Background(), `INSERT INTO dreamecho_identity.playtest_pair_assignments(tenant_id,region,author_principal_id,viewer_principal_id,author_membership_id,viewer_membership_id,core_login,configuration_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, f.scope.TenantID, f.scope.Region, f.scope.PrincipalID, viewer.PrincipalID, f.id("membership", "paired-author"), f.id("membership", "paired-player"), h.login, configuration); e != nil {
		t.Fatal(e)
	}
	if e = seed.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	// Bootstrap through the same non-owner login, before ordinary HTTP guarded
	// transactions lock identity parents. Decode creates the actual private proof.
	if h.loginPool == nil {
		t.Fatal("actual application login pool required")
	}
	cfg := h.loginPool.Config()
	if cfg.ConnConfig.User != h.login {
		t.Fatal("participant bootstrap login mismatch")
	}
	bootstrap, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(bootstrap.Close)
	manager, e := platform.NewManager(bootstrap, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	result.bootstrap = manager
	for _, token := range []string{h.token, playerToken} {
		subject, e := ids.Decode(token, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		k, e := manager.Within(context.Background(), platform.Scope{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region}, func(ctx context.Context) error {
			_, e := ids.InitializePlaytestParticipant(ctx, subject, configuration)
			return e
		})
		if e != nil || k != platform.Committed {
			t.Fatal("real Subject participant bootstrap", k, e)
		}
	}
	result.playerSubject, e = ids.Decode(playerToken, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "D1DevelopmentStory.json"))
	if e != nil {
		t.Fatal(e)
	}
	var definition map[string]any
	if json.Unmarshal(raw, &definition) != nil {
		t.Fatal("invalid fixed author definition")
	}
	definition["title"] = "HTTP actual creator world"
	definition["synopsis"] = "Source text must never appear in an unknown-read response."
	for n, c := range definition["characters"].([]any) {
		if n == 0 {
			c.(map[string]any)["displayName"] = "HTTP actual first"
		} else {
			c.(map[string]any)["displayName"] = "HTTP actual second"
		}
	}
	result.draftBody, _ = json.Marshal(map[string]any{"locale": "en-US", "definition": definition})
	return result
}
func privatePlaytestJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, e := json.Marshal(value)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func privatePlaytestHTTPValue(t *testing.T, w *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	var v map[string]any
	if w.Code != status || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("private playtest HTTP %d want %d: %s", w.Code, status, w.Body.String())
	}
	return v
}
func (f *privatePlaytestHTTPFixture) draft(t *testing.T) map[string]any {
	return privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/content-packages", string(f.draftBody), "private_playtest_http_draft_01"), 201)
}
func (f *privatePlaytestHTTPFixture) grantBody(t *testing.T, draft map[string]any) []byte {
	return privatePlaytestJSON(t, map[string]any{"revision": draft["revision"], "contentHash": draft["contentHash"], "viewer": "paired_development_player", "validForSeconds": 600})
}
func (f *privatePlaytestHTTPFixture) grant(t *testing.T, draft map[string]any, key string) map[string]any {
	return privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/content-packages/"+draft["packageId"].(string)+"/private-playtest-grants", string(f.grantBody(t, draft)), key), 201)
}
func privatePlaytestGrantID(value map[string]any) string {
	return value["receipt"].(map[string]any)["grant"].(map[string]any)["grantId"].(string)
}
func (f *privatePlaytestHTTPFixture) launchBody(t *testing.T) []byte {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "CreatePrivatePlaytestWorldRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func (f *privatePlaytestHTTPFixture) launch(t *testing.T, grant, key string) map[string]any {
	return privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+grant+"/world-instances", string(f.launchBody(t)), key), 201)
}
func privatePlaytestOriginalQuery(t *testing.T, receipt map[string]any) []byte {
	return privatePlaytestJSON(t, map[string]any{"operationType": receipt["operationType"], "targetId": receipt["targetId"], "idempotencyKey": receipt["idempotencyKey"], "requestFingerprint": receipt["requestFingerprint"]})
}

func TestPrivatePlaytestHTTPRealPairSevenOperationsAndOriginals(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grant := f.grant(t, draft, "private_playtest_http_grant_01")
	grantID := privatePlaytestGrantID(grant)
	descriptor := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/private-playtests/"+grantID, "", ""), 200)
	if descriptor["kind"] != "available" || strings.Contains(string(privatePlaytestJSON(t, descriptor)), "HTTP actual first") {
		t.Fatal("descriptor did not remain bodyless grant metadata")
	}
	launched := f.launch(t, grantID, "private_playtest_http_launch_01")
	receipt := launched["receipt"].(map[string]any)
	instance := receipt["instance"].(map[string]any)["instanceId"].(string)
	entry := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+instance+"/entry-view", "", ""), 200)
	if entry["kind"] != "available" || !strings.Contains(string(privatePlaytestJSON(t, entry)), "HTTP actual first") {
		t.Fatal("entry did not expose actual governed public creator projection")
	}
	replay := f.launch(t, grantID, "private_playtest_http_launch_01")
	if string(privatePlaytestJSON(t, replay["receipt"])) != string(privatePlaytestJSON(t, receipt)) {
		t.Fatal("same launch key replaced original metadata")
	}
	grantReceipt := grant["receipt"].(map[string]any)
	grantQuery := privatePlaytestOriginalQuery(t, grantReceipt)
	grantOriginal := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/private-playtest-grant-original-read-queries", string(grantQuery), ""), 200)
	if string(privatePlaytestJSON(t, grantOriginal["receipt"])) != string(privatePlaytestJSON(t, grantReceipt)) {
		t.Fatal("grant original changed")
	}
	revoked := privatePlaytestHTTPValue(t, contentRevisionCall(f.author, "POST", "/api/dreamecho/v1/private-playtest-grants/"+grantID+"/revocations", []byte(`{"reason":"owner_requested"}`), "private_playtest_http_revoke_01", grantReceipt["etag"].(string)), 200)
	if revoked["receipt"].(map[string]any)["grantRevision"] != float64(2) {
		t.Fatal("explicit revocation did not create revision two")
	}
	revokeOriginal := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/private-playtest-grant-original-read-queries", string(privatePlaytestOriginalQuery(t, revoked["receipt"].(map[string]any))), ""), 200)
	if string(privatePlaytestJSON(t, revokeOriginal["receipt"])) != string(privatePlaytestJSON(t, revoked["receipt"])) {
		t.Fatal("revoke original query changed exact metadata")
	}
	grantAfter := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/private-playtest-grant-original-read-queries", string(grantQuery), ""), 200)
	if string(privatePlaytestJSON(t, grantAfter["receipt"])) != string(privatePlaytestJSON(t, grantReceipt)) || grantAfter["availability"].(map[string]any)["availability"] != "unavailable" {
		t.Fatal("grant original metadata and current availability were confused")
	}
	original := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/private-playtest-world-creation-read-queries", string(privatePlaytestOriginalQuery(t, receipt)), ""), 200)
	if string(privatePlaytestJSON(t, original["receipt"])) != string(privatePlaytestJSON(t, receipt)) || original["entryView"].(map[string]any)["kind"] != "unavailable" {
		t.Fatal("revocation rewrote world original or retained body")
	}
	after := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+instance+"/entry-view", "", ""), 200)
	if after["kind"] != "unavailable" {
		t.Fatal("revoked entry leaked source body")
	}
	var ingress, changes, turns, dispatches int
	if e := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.content_ingress_origins WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_memory.source_changes WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_interaction.turns WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1)`, instance).Scan(&ingress, &changes, &turns, &dispatches); e != nil || ingress != 1 || changes != 17 || turns != 0 || dispatches != 0 {
		t.Fatal("HTTP launch did not create one actual zero-dispatch ingress", ingress, changes, turns, dispatches, e)
	}
}

func TestPrivatePlaytestHTTPSecondKeyConsumed(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grant := f.grant(t, draft, "private_playtest_http_grant_01")
	grantID := privatePlaytestGrantID(grant)
	f.launch(t, grantID, "private_playtest_http_launch_01")
	consumed := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+grantID+"/world-instances", string(f.launchBody(t)), "private_playtest_http_launch_02"), 409)
	if consumed["errorCode"] != "DREAMECHO_PRIVATE_PLAYTEST_GRANT_CONSUMED" || consumed["details"].(map[string]any)["reason"] != "private_playtest_grant_consumed" {
		t.Fatal("second key did not retain typed grant-consumed distinction", consumed)
	}
}
func TestPrivatePlaytestHTTPAllSevenOperationsRejectOppositeActualRole(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grant := f.grant(t, draft, "private_playtest_http_grant_01")
	grantID := privatePlaytestGrantID(grant)
	launched := f.launch(t, grantID, "private_playtest_http_launch_01")
	receipt := launched["receipt"].(map[string]any)
	instance := receipt["instance"].(map[string]any)["instanceId"].(string)
	for _, w := range []*httptest.ResponseRecorder{
		f.author.call("GET", "/api/dreamecho/v1/private-playtests/"+grantID, "", ""),
		f.author.call("POST", "/api/dreamecho/v1/private-playtests/"+grantID+"/world-instances", string(f.launchBody(t)), "private_playtest_wrong_role_01"),
		f.player.call("POST", "/api/dreamecho/v1/content-packages/"+draft["packageId"].(string)+"/private-playtest-grants", string(f.grantBody(t, draft)), "private_playtest_wrong_role_02"),
		contentRevisionCall(f.player, "POST", "/api/dreamecho/v1/private-playtest-grants/"+grantID+"/revocations", []byte(`{"reason":"owner_requested"}`), "private_playtest_wrong_role_03", grant["receipt"].(map[string]any)["etag"].(string)),
		f.player.call("POST", "/api/dreamecho/v1/private-playtest-grant-original-read-queries", string(privatePlaytestOriginalQuery(t, grant["receipt"].(map[string]any))), ""),
		f.author.call("POST", "/api/dreamecho/v1/private-playtest-world-creation-read-queries", string(privatePlaytestOriginalQuery(t, receipt)), ""),
		f.author.call("GET", "/api/dreamecho/v1/world-instances/"+instance+"/entry-view", "", ""),
	} {
		if w.Code != 403 {
			t.Fatalf("wrong actual principal role allowed: %d %s", w.Code, w.Body.String())
		}
	}
}

func assertPrivatePlaytestReadWithheld(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	v := privatePlaytestHTTPValue(t, w, 503)
	if v["errorCode"] != "DREAMECHO_SERVICE_UNAVAILABLE" {
		t.Fatal("read-only unknown impersonated a write operation", v)
	}
	for _, forbidden := range []string{"operationId", "receipt", "projection", "not_located", "HTTP actual", "entryBinding"} {
		if strings.Contains(w.Body.String(), forbidden) {
			t.Fatalf("read ACK loss released prepared %s: %s", forbidden, w.Body.String())
		}
	}
}
func TestPrivatePlaytestHTTPReadAcknowledgementUnknownWithholdsPreparedResults(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grant := f.grant(t, draft, "private_playtest_http_grant_01")
	grantID := privatePlaytestGrantID(grant)
	launched := f.launch(t, grantID, "private_playtest_http_launch_01")
	f.fault.armRead()
	assertPrivatePlaytestReadWithheld(t, f.author.call("POST", "/api/dreamecho/v1/private-playtest-grant-original-read-queries", string(privatePlaytestOriginalQuery(t, grant["receipt"].(map[string]any))), ""))
	if !f.fault.fired.Load() {
		t.Fatal("grant read did not reach actual commit")
	}
	f.fault.clear()
	f.fault.armRead()
	assertPrivatePlaytestReadWithheld(t, f.player.call("POST", "/api/dreamecho/v1/private-playtest-world-creation-read-queries", string(privatePlaytestOriginalQuery(t, launched["receipt"].(map[string]any))), ""))
	if !f.fault.fired.Load() {
		t.Fatal("world read did not reach actual commit")
	}
	f.fault.clear()
	missing := map[string]any{"operationType": "playtest.world.create", "targetId": grantID, "idempotencyKey": "private_playtest_never_written_01", "requestFingerprint": digest("never written")}
	f.fault.armRead()
	assertPrivatePlaytestReadWithheld(t, f.player.call("POST", "/api/dreamecho/v1/private-playtest-world-creation-read-queries", string(privatePlaytestJSON(t, missing)), ""))
	f.fault.clear()
	receipt := launched["receipt"].(map[string]any)
	instance := receipt["instance"].(map[string]any)["instanceId"].(string)
	f.fault.armObjectRead()
	assertPrivatePlaytestReadWithheld(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+instance+"/entry-view", "", ""))
	if !f.fault.fired.Load() {
		t.Fatal("entry read fault did not occur after actual body transaction")
	}
	f.fault.clear()
	f.fault.armObjectRead()
	assertPrivatePlaytestReadWithheld(t, f.player.call("POST", "/api/dreamecho/v1/private-playtest-world-creation-read-queries", string(privatePlaytestOriginalQuery(t, receipt)), ""))
	if !f.fault.fired.Load() {
		t.Fatal("world original entry read fault did not occur after actual body transaction")
	}
	f.fault.clear()
}

func privatePlaytestUnknownOperation(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	v := privatePlaytestHTTPValue(t, w, 503)
	if v["errorCode"] != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" {
		t.Fatal("real write commit knowledge loss mislabeled", v)
	}
	details, ok := v["details"].(map[string]any)
	if !ok || details["recoveryAction"] != "inspect_original" {
		t.Fatal("unknown write lost original recovery reference", v)
	}
	op, ok := details["operationId"].(string)
	if !ok || !strings.HasPrefix(op, "de_operation_") {
		t.Fatal("unknown write fabricated/omitted operation identity", v)
	}
	if strings.Contains(w.Body.String(), "HTTP actual") {
		t.Fatal("write unknown released body")
	}
	return op
}
func TestPrivatePlaytestHTTPGrantWriteUnknownRecoversExactOperationWithoutAnotherGrant(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	key := "private_playtest_unknown_grant_01"
	body := f.grantBody(t, draft)
	f.fault.armWrite("grant", key)
	op := privatePlaytestUnknownOperation(t, f.author.call("POST", "/api/dreamecho/v1/content-packages/"+draft["packageId"].(string)+"/private-playtest-grants", string(body), key))
	if !f.fault.fired.Load() {
		t.Fatal("did not lose real write acknowledgement")
	}
	f.fault.clear()
	decoded, e := f.content.DecodePlaytestGrantCreate(draft["packageId"].(string), body)
	if e != nil {
		t.Fatal(e)
	}
	q := map[string]any{"operationType": decoded.OperationType, "targetId": decoded.TargetID, "idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint}
	first := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/private-playtest-grant-original-read-queries", string(privatePlaytestJSON(t, q)), ""), 200)
	if first["receipt"].(map[string]any)["operationId"] != op {
		t.Fatal("recovered grant differs from real unknown operation")
	}
	replay := f.grant(t, draft, key)
	if string(privatePlaytestJSON(t, replay["receipt"])) != string(privatePlaytestJSON(t, first["receipt"])) {
		t.Fatal("same key allocated a second unknown grant")
	}
	var n int
	if e = f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_content.private_playtest_operation_receipts WHERE operation_id=$1`, op).Scan(&n); e != nil || n != 1 {
		t.Fatal("unknown grant identity was not a real single original", n, e)
	}
}
func TestPrivatePlaytestHTTPWorldWriteUnknownRecoversExactOperationWithoutAnotherIngress(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grantID := privatePlaytestGrantID(f.grant(t, draft, "private_playtest_http_grant_01"))
	key := "private_playtest_unknown_world_01"
	body := f.launchBody(t)
	f.fault.armWrite("launch", key)
	op := privatePlaytestUnknownOperation(t, f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+grantID+"/world-instances", string(body), key))
	if !f.fault.fired.Load() {
		t.Fatal("did not lose actual world COMMIT acknowledgement")
	}
	f.fault.clear()
	fp, e := world.PlaytestCreationFingerprint(grantID, body)
	if e != nil {
		t.Fatal(e)
	}
	q := map[string]any{"operationType": "playtest.world.create", "targetId": grantID, "idempotencyKey": key, "requestFingerprint": fp}
	original := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/private-playtest-world-creation-read-queries", string(privatePlaytestJSON(t, q)), ""), 200)
	receipt := original["receipt"].(map[string]any)
	if receipt["operationId"] != op {
		t.Fatal("world original lookup returned a different operation")
	}
	replay := f.launch(t, grantID, key)
	if string(privatePlaytestJSON(t, replay["receipt"])) != string(privatePlaytestJSON(t, receipt)) {
		t.Fatal("unknown launch was repeated")
	}
	var n int
	if e = f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_memory.content_ingress_origins WHERE creation_operation_id=$1`, op).Scan(&n); e != nil || n != 1 {
		t.Fatal("write unknown produced duplicate or fictitious ingress", n, e)
	}
}

func TestPrivatePlaytestHTTPRevokeWriteUnknownRetainsRealOriginalAndOneMarker(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grant := f.grant(t, draft, "private_playtest_http_grant_01")
	grantID := privatePlaytestGrantID(grant)
	grantReceipt := grant["receipt"].(map[string]any)
	key := "private_playtest_unknown_revoke_01"
	raw := []byte(`{"reason":"owner_requested"}`)
	tag := grantReceipt["etag"].(string)
	f.fault.armWrite("grant", key)
	op := privatePlaytestUnknownOperation(t, contentRevisionCall(f.author, "POST", "/api/dreamecho/v1/private-playtest-grants/"+grantID+"/revocations", raw, key, tag))
	if !f.fault.fired.Load() {
		t.Fatal("revoke did not commit before lost knowledge")
	}
	f.fault.clear()
	d, e := f.content.DecodePlaytestGrantRevoke(grantID, tag, raw)
	if e != nil {
		t.Fatal(e)
	}
	q := map[string]any{"operationType": d.OperationType, "targetId": d.TargetID, "idempotencyKey": key, "requestFingerprint": d.RequestFingerprint}
	got := privatePlaytestHTTPValue(t, f.author.call("POST", "/api/dreamecho/v1/private-playtest-grant-original-read-queries", string(privatePlaytestJSON(t, q)), ""), 200)
	if got["receipt"].(map[string]any)["operationId"] != op || got["receipt"].(map[string]any)["grantRevision"] != float64(2) {
		t.Fatal("revoke recovered wrong original")
	}
	replay := privatePlaytestHTTPValue(t, contentRevisionCall(f.author, "POST", "/api/dreamecho/v1/private-playtest-grants/"+grantID+"/revocations", raw, key, tag), 200)
	if string(privatePlaytestJSON(t, replay["receipt"])) != string(privatePlaytestJSON(t, got["receipt"])) {
		t.Fatal("revoke unknown replay changed metadata")
	}
	var n int
	if e = f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_content.private_playtest_revocations WHERE grant_id=$1 AND kind='explicit_revocation'`, grantID).Scan(&n); e != nil || n != 1 {
		t.Fatal("revoke repeated its terminal marker", n, e)
	}
}

func TestPrivatePlaytestHTTPTwentySameKeyLaunchesUseOneActualWorld(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grantID := privatePlaytestGrantID(f.grant(t, draft, "private_playtest_http_grant_01"))
	body := string(f.launchBody(t))
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 20)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+grantID+"/world-instances", body, "private_playtest_http_twenty_launch_01")
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	var receipt []byte
	for w := range results {
		v := privatePlaytestHTTPValue(t, w, 201)
		raw := privatePlaytestJSON(t, v["receipt"])
		if receipt == nil {
			receipt = raw
		}
		if string(raw) != string(receipt) {
			t.Fatal("concurrent same original replaced actual launch receipt")
		}
	}
	var bindings, ingress, journal int
	if e := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_world.instance_entry_bindings WHERE grant_id=$1),(SELECT count(*) FROM dreamecho_memory.content_ingress_origins WHERE grant_id=$1),(SELECT count(*) FROM dreamecho_memory.source_changes c JOIN dreamecho_memory.content_ingress_origins o USING(tenant_id,principal_id,region,instance_id,branch_id,source_id) WHERE o.grant_id=$1)`, grantID).Scan(&bindings, &ingress, &journal); e != nil || bindings != 1 || ingress != 1 || journal != 17 {
		t.Fatal("concurrent original produced repeated launch effects", bindings, ingress, journal, e)
	}
}
