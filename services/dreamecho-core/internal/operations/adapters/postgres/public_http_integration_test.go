//go:build integration

package postgres_test

import (
	"context"
	dev "dreamecho.local/core/internal/identity/adapters/development"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	cursor "dreamecho.local/core/internal/operations/adapters/cursor"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type httpFixture struct {
	*fixture
	loginPool *pgxpool.Pool
	handler   http.Handler
	token     string
	login     string
}
type observedHTTPUnitOfWork struct {
	inner ports.UnitOfWork
	t     *testing.T
}
type observedHTTPValidator struct {
	inner *wire.Validator
	t     *testing.T
}

func (v observedHTTPValidator) Validate(ref string, raw []byte) error {
	e := v.inner.Validate(ref, raw)
	if e != nil {
		v.t.Logf("synthetic HTTP projection schema: %v", e)
	}
	return e
}

func (u observedHTTPUnitOfWork) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	knowledge, err := u.inner.Within(ctx, scope, func(tx context.Context) error {
		e := fn(tx)
		if e != nil {
			u.t.Logf("synthetic HTTP fixture transaction: %v", e)
			var databaseError *pgconn.PgError
			if errors.As(e, &databaseError) {
				u.t.Logf("synthetic HTTP SQL context: %s", databaseError.Where)
			}
		}
		return e
	})
	if err != nil {
		u.t.Logf("synthetic HTTP fixture transaction outcome %v: %v", knowledge, err)
	}
	return knowledge, err
}

func realHTTP(t *testing.T, f *fixture) *httpFixture {
	return realHTTPConfigured(t, f, nil)
}
func realHTTPConfigured(t *testing.T, f *fixture, configure func(*core.PublicCoreConfig)) *httpFixture {
	t.Helper()
	now := time.Now().UTC()
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,11,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'PLAYER',1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "http"), now.Add(time.Hour))
		return e
	})
	return realHTTPUsingRole(t, f, 11, identityDomain.Player, configure)
}

func realHTTPUsingExistingIdentity(t *testing.T, f *fixture, epoch uint64) *httpFixture {
	return realHTTPUsingRole(t, f, epoch, identityDomain.Player, nil)
}

func realHTTPUsingRole(t *testing.T, f *fixture, epoch uint64, tokenRole identityDomain.Role, configure func(*core.PublicCoreConfig)) *httpFixture {
	t.Helper()
	var database string
	if e := f.pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&database); e != nil {
		t.Fatal(e)
	}
	roleLabel := database
	if tokenRole != identityDomain.Player {
		roleLabel += string(tokenRole)
	}
	role := "dreamecho_http_" + strings.TrimPrefix(f.id("role", roleLabel), "de_role_")
	quoted := pgx.Identifier{role}.Sanitize()
	password := fixtureLoginPassword(t)
	if _, e := f.pool.Exec(context.Background(), "CREATE ROLE "+quoted+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); e != nil {
		t.Fatal("failed to create fixture login")
	}
	t.Cleanup(func() {
		if _, e := f.pool.Exec(context.Background(), "DROP ROLE "+quoted); e != nil {
			t.Error(e)
		}
	})
	if _, e := f.pool.Exec(context.Background(), "GRANT dreamecho_core TO "+quoted); e != nil {
		t.Fatal(e)
	}
	pool, e := httpLoginPool(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"), role, password)
	if e != nil {
		t.Fatal("unsafe or unavailable application login")
	}
	return realHTTPWithPool(t, f, epoch, tokenRole, configure, role, pool)
}

// realHTTPWithExistingLogin never creates or grants a cluster role. Its caller
// must establish the intended database and independently validate the login.
func realHTTPWithExistingLogin(t *testing.T, f *fixture, epoch uint64, tokenRole identityDomain.Role, configure func(*core.PublicCoreConfig), role string) *httpFixture {
	t.Helper()
	pool, e := existingHTTPLoginPool(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"), role)
	if e != nil {
		t.Fatal("unsafe or unavailable application login")
	}
	return realHTTPWithPool(t, f, epoch, tokenRole, configure, role, pool)
}

func realHTTPWithPool(t *testing.T, f *fixture, epoch uint64, tokenRole identityDomain.Role, configure func(*core.PublicCoreConfig), role string, pool *pgxpool.Pool) *httpFixture {
	t.Helper()
	now := time.Now().UTC()
	t.Cleanup(pool.Close)
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	issuer, e := dev.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	identityService := identity.NewService(issuer, identityDB.NewMembershipReader())
	guard := observedHTTPUnitOfWork{composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(manager), identityService, time.Now), t}
	cc := f.config
	cc.UnitOfWork = guard
	coordinator := core.New(cc)
	validator := loadHTTPValidator(t)
	streamCursors, e := cursor.NewCodec([]byte(strings.Repeat("s", 32)), validator)
	if e != nil {
		t.Fatal(e)
	}
	publicConfig := core.PublicCoreConfig{UnitOfWork: guard, Identity: identityService, World: cc.World, Memory: cc.Memory, Coordinator: coordinator, Commerce: cc.Commerce, WalletCurrency: "CREDIT", Validator: observedHTTPValidator{validator, t}, StreamCursors: streamCursors, PresentationAdmitter: presentation.NewAdmitter(validator, time.Now)}
	if configure != nil {
		configure(&publicConfig)
	}
	application := core.NewPublicCore(publicConfig)
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, e := os.ReadFile(filepath.Join(root, "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	api, e := os.ReadFile(filepath.Join(root, "contracts", "openapi", "public.openapi.json"))
	if e != nil {
		t.Fatal(e)
	}
	handler, e := transport.New(transport.Config{SchemaJSON: schema, OpenAPIJSON: api, Authorizer: composition.NewSessionAuthorizer(manager, identityService, time.Now), Application: application})
	if e != nil {
		t.Fatal(e)
	}
	token, e := issuer.Issue(identityDomain.Session{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region, SessionEpoch: epoch, AuthorizationVersion: 1, Roles: []identityDomain.Role{tokenRole}}, now)
	if e != nil {
		t.Fatal(e)
	}
	return &httpFixture{fixture: f, loginPool: pool, handler: handler, token: token, login: role}
}

func existingHTTPLoginPool(dsn, role string) (*pgxpool.Pool, error) {
	return httpLoginPool(dsn, role, "")
}

func httpLoginPool(dsn, role, password string) (*pgxpool.Pool, error) {
	config, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		return nil, errors.New("invalid database configuration")
	}
	config.ConnConfig.User = role
	config.ConnConfig.Password = password
	config.ConnConfig.Tracer = a14QueryTracer()
	pool, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		return nil, errors.New("database unavailable")
	}
	if composition.ValidateApplicationConnection(context.Background(), pool) != nil {
		pool.Close()
		return nil, errors.New("unsafe application login")
	}
	var actualLogin string
	if e := pool.QueryRow(context.Background(), "SELECT session_user").Scan(&actualLogin); e != nil || actualLogin != role {
		pool.Close()
		return nil, errors.New("application login identity mismatch")
	}
	return pool, nil
}
func (h *httpFixture) call(method, path, body, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+h.token)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, r)
	return w
}
func loadHTTPValidator(t *testing.T) *wire.Validator {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func decodeHTTP(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if w.Code < 200 || w.Code >= 300 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
	}
	var body map[string]any
	if json.Unmarshal(w.Body.Bytes(), &body) != nil {
		t.Fatal("invalid JSON")
	}
	return body
}
func TestAuthenticatedHTTPProjectsOriginalCommitAndRejectsWrongRecoveryIdentity(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("http-original")
	c.SessionEpoch = 11
	f.accept(c)
	p := f.prepare(c)
	if result, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p)); e != nil || result.Knowledge != core.Committed {
		t.Fatal(result, e)
	}
	h := realHTTP(t, f)
	body := decodeHTTP(t, h.call("GET", "/api/dreamecho/v1/runs/"+c.Identity.RunID, "", ""))
	if body["status"] != "committed" {
		t.Fatal(body)
	}
	operation := body["operation"].(map[string]any)
	if operation["sessionEpoch"] != float64(11) {
		t.Fatal("originating epoch changed")
	}
	receipt := body["result"].(map[string]any)["receipt"].(map[string]any)
	var actual time.Time
	if e := f.pool.QueryRow(context.Background(), `SELECT occurred_at FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1`, c.Identity.TurnID).Scan(&actual); e != nil {
		t.Fatal(e)
	}
	if receipt["committedAt"] != actual.UTC().Format("2006-01-02T15:04:05.000000Z") {
		t.Fatal("fabricated commit time")
	}
	query, _ := json.Marshal(map[string]any{"kind": "operation_id", "operationId": c.OperationID, "operationType": "turn.create", "targetId": f.scope.BranchID, "payloadHash": digest("different")})
	if w := h.call("POST", "/api/dreamecho/v1/operation-recovery-queries", string(query), ""); w.Code != 409 {
		t.Fatalf("wrong original identity accepted: %d %s", w.Code, w.Body.String())
	}
	wallet := decodeHTTP(t, h.call("GET", "/api/dreamecho/v1/wallets/current", "", ""))
	if wallet["postedBalance"] != "75" || wallet["heldUnits"] != "0" {
		t.Fatal(wallet)
	}
	if _, e := f.pool.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET session_epoch=12 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
		t.Fatal(e)
	}
	if w := h.call("GET", "/api/dreamecho/v1/runs/"+c.Identity.RunID, "", ""); w.Code != 401 {
		t.Fatal("revoked HTTP session read original body")
	}
}
func TestAuthenticatedHTTPCancellationUsesDurableOriginalClaimAndInstalledFence(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("http-cancel")
	c.IdempotencyKey = "dreamecho_original_http_cancel_key"
	c.SessionEpoch = 11
	f.accept(c)
	h := realHTTP(t, f)
	path := "/api/dreamecho/v1/runs/" + c.Identity.RunID + "/cancellations"
	key := "http_cancel_original_key"
	body := decodeHTTP(t, h.call("POST", path, `{"reason":"user_requested"}`, key))
	if body["status"] != "cancelled" {
		t.Fatal(body)
	}
	receipt := body["receipt"].(map[string]any)
	var fence uint64
	var occurred time.Time
	if e := f.pool.QueryRow(context.Background(), `SELECT closed_fence,occurred_at FROM dreamecho_interaction.abort_decision_receipts WHERE turn_id=$1`, c.Identity.TurnID).Scan(&fence, &occurred); e != nil {
		t.Fatal(e)
	}
	if receipt["closedFence"] != float64(fence) || receipt["abortedAt"] != occurred.UTC().Format("2006-01-02T15:04:05.000000Z") {
		t.Fatal("wire abort evidence differs from installed database fence/time")
	}
	repeated := decodeHTTP(t, h.call("POST", path, `{"reason":"user_requested"}`, key))
	if repeated["receipt"].(map[string]any)["abortDecisionId"] != receipt["abortDecisionId"] {
		t.Fatal("new abort receipt minted")
	}
	if w := h.call("POST", path, `{"reason":"session_closed"}`, key); w.Code != 409 {
		t.Fatal("cancel key accepted changed body")
	}
	other := f.command("http-second")
	other.IdempotencyKey = "dreamecho_original_http_second_key"
	other.SessionEpoch = 11
	f.accept(other)
	if w := h.call("POST", "/api/dreamecho/v1/runs/"+other.Identity.RunID+"/cancellations", `{"reason":"user_requested"}`, key); w.Code != 409 {
		t.Fatalf("cancel key targeted second original: %d %s", w.Code, w.Body.String())
	}
}
