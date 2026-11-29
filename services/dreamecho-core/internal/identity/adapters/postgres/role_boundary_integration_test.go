//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	dev "dreamecho.local/core/internal/identity/adapters/development"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/operations/adapters/composition"
	operations "dreamecho.local/core/internal/operations/application/facade"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/hex"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type deniedRoleApplication struct{ calls int }

func (p *deniedRoleApplication) Execute(context.Context, operations.PublicRequest) (operations.PublicResponse, error) {
	p.calls++
	return operations.PublicResponse{}, errors.New("business lookup must not run")
}
func roleBoundaryPool(t *testing.T, admin *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	role := "dreamecho_role_boundary_" + hex.EncodeToString(nonce[:])
	var passwordBytes [32]byte
	if _, err := rand.Read(passwordBytes[:]); err != nil {
		t.Fatal("fixture password generation failed")
	}
	password := hex.EncodeToString(passwordBytes[:])
	quoted := pgx.Identifier{role}.Sanitize()
	if _, err := admin.Exec(context.Background(), "CREATE ROLE "+quoted+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP ROLE "+quoted); err != nil {
			t.Error(err)
		}
	})
	if _, err := admin.Exec(context.Background(), "GRANT dreamecho_core TO "+quoted); err != nil {
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.User = role
	config.ConnConfig.Password = password
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err = composition.ValidateApplicationConnection(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}
func roleBoundaryHandler(t *testing.T, pool *pgxpool.Pool) (http.Handler, *dev.Issuer, *deniedRoleApplication) {
	t.Helper()
	manager, err := platform.NewManager(pool, platform.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := dev.NewIssuer([]byte(strings.Repeat("v", 32)), true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewService(issuer, identityDB.NewMembershipReader())
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	api, err := os.ReadFile(filepath.Join(root, "contracts/openapi/public.openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &deniedRoleApplication{}
	handler, err := transport.New(transport.Config{SchemaJSON: schema, OpenAPIJSON: api, Authorizer: composition.NewSessionAuthorizer(manager, service, time.Now), Application: app})
	if err != nil {
		t.Fatal(err)
	}
	return handler, issuer, app
}
func checkDeniedRole(t *testing.T, h http.Handler, issuer *dev.Issuer, s domain.Session, issued time.Time, path string, status int, code string) {
	t.Helper()
	token, err := issuer.Issue(s, issued)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", path, strings.NewReader(`{}`))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	if strings.Contains(path, "wallets") || strings.HasSuffix(path, "/events") {
		request.Method = "GET"
		request.Body = nil
	}
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != status || !strings.Contains(response.Body.String(), `"errorCode":"`+code+`"`) {
		t.Fatalf("HTTP %d %s; want %d %s", response.Code, response.Body.String(), status, code)
	}
}
func TestHTTPRoleBoundaryAuthenticatesCurrentIdentityBeforeForbidden(t *testing.T) {
	admin, _, s := identityFixture(t, "k")
	pool := roleBoundaryPool(t, admin)
	handler, issuer, app := roleBoundaryHandler(t, pool)
	now := time.Now().UTC()
	path := "/api/dreamecho/v1/content-packages"
	checkDeniedRole(t, handler, issuer, s, now, path, 403, "DREAMECHO_IDENTITY_FORBIDDEN")
	stale := s.Clone()
	stale.SessionEpoch++
	checkDeniedRole(t, handler, issuer, stale, now, path, 401, "DREAMECHO_IDENTITY_UNAUTHENTICATED")
	stale = s.Clone()
	stale.AuthorizationVersion++
	checkDeniedRole(t, handler, issuer, stale, now, path, 401, "DREAMECHO_IDENTITY_UNAUTHENTICATED")
	checkDeniedRole(t, handler, issuer, s, now.Add(-2*time.Hour), path, 401, "DREAMECHO_IDENTITY_UNAUTHENTICATED")
	if _, err := admin.Exec(context.Background(), `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()-interval '1 second' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, s.TenantID, s.PrincipalID, s.Region); err != nil {
		t.Fatal(err)
	}
	checkDeniedRole(t, handler, issuer, s, now, path, 401, "DREAMECHO_IDENTITY_UNAUTHENTICATED")
	pool.Close()
	checkDeniedRole(t, handler, issuer, s, now, path, 503, "DREAMECHO_SERVICE_UNAVAILABLE")
	if app.calls != 0 {
		t.Fatal("denied identity reached business lookup")
	}
}
func TestHTTPAuthorOnlySessionCannotAssumePlayerRole(t *testing.T) {
	admin, _, s := identityFixture(t, "m")
	if _, err := admin.Exec(context.Background(), `UPDATE dreamecho_identity.memberships SET role_name='AUTHOR' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, s.TenantID, s.PrincipalID, s.Region); err != nil {
		t.Fatal(err)
	}
	s.Roles = []domain.Role{domain.Author}
	handler, issuer, app := roleBoundaryHandler(t, roleBoundaryPool(t, admin))
	checkDeniedRole(t, handler, issuer, s, time.Now().UTC(), "/api/dreamecho/v1/wallets/current", 403, "DREAMECHO_IDENTITY_FORBIDDEN")
	checkDeniedRole(t, handler, issuer, s, time.Now().UTC(), "/api/dreamecho/v1/runs/de_run_"+strings.Repeat("0", 26)+"/events", 403, "DREAMECHO_IDENTITY_FORBIDDEN")
	if app.calls != 0 {
		t.Fatal("AUTHOR-only identity reached PLAYER business lookup")
	}
}
