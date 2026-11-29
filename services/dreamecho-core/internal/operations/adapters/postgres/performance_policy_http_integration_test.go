//go:build integration

package postgres_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	identityDomain "dreamecho.local/core/internal/identity/domain"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func realPolicyHTTP(t *testing.T, namespace string, configure func(*core.PublicCoreConfig)) (*httpFixture, *core.PerformancePolicyCatalogService, []byte) {
	t.Helper()
	f := newScopedFixture(t, false, namespace)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,19,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'OPERATOR',1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "policy"), time.Now().Add(time.Hour))
		return err
	})
	service := core.NewPerformancePolicyCatalogService(adapter.NewPerformancePolicyCatalogStore(), loadHTTPValidator(t))
	h := realHTTPUsingRole(t, f, 19, identityDomain.Operator, func(c *core.PublicCoreConfig) {
		c.PerformancePolicies = service
		if configure != nil {
			configure(c)
		}
	})
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/PerformancePolicyCreateRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	return h, service, body
}
func policyProof(t *testing.T, w *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	v := decodeContentHTTP(t, w, status)
	if loadHTTPValidator(t).Validate("#/$defs/PerformancePolicyWriteResultV1", w.Body.Bytes()) != nil {
		t.Fatal("invalid policy write proof")
	}
	return v
}
func policyMetadata(v map[string]any) map[string]any {
	return v["receipt"].(map[string]any)["metadata"].(map[string]any)
}
func policyChanged(t *testing.T, body []byte, label string) []byte {
	t.Helper()
	var v map[string]any
	if json.Unmarshal(body, &v) != nil {
		t.Fatal("fixture")
	}
	v["definition"].(map[string]any)["models"].([]any)[0].(map[string]any)["label"].(map[string]any)["en"] = label
	raw, _ := json.Marshal(v)
	return raw
}
func TestPerformancePolicyHTTPPublishesAndRecoversExactHistoricalOriginal(t *testing.T) {
	h, _, body := realPolicyHTTP(t, "lifecycle", nil)
	created := h.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_http_create_01")
	first := policyProof(t, created, 201)
	meta := policyMetadata(first)
	if meta["contentHash"] != "sha256:1ba286080ffe0c6cef40d69dd5846f369fb8636438c69fbc1f7d66f670806622" || first["receipt"].(map[string]any)["requestFingerprint"] != "sha256:8d07b5419eec39407725cb14ca9a39a08aed09d074e3b8e2a7f22dec28e74ba1" {
		t.Fatal("independent JCS golden changed")
	}
	path := "/api/dreamecho/v1/performance-policies/" + meta["policyId"].(string)
	secondResponse := contentRevisionCall(h, "PUT", path, policyChanged(t, body, "literal é é 🌌"), "performance_http_update_02", meta["etag"].(string))
	second := policyProof(t, secondResponse, 200)
	if policyMetadata(second)["revision"] != float64(2) || second["receipt"].(map[string]any)["previousMetadata"].(map[string]any)["etag"] != meta["etag"] {
		t.Fatal("predecessor lost")
	}
	replay := h.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_http_create_01")
	if replay.Code != 201 || replay.Body.String() != created.Body.String() {
		t.Fatalf("original-before-exists %d %s", replay.Code, replay.Body.String())
	}
	q, _ := json.Marshal(domain.PerformancePolicyOriginalQuery{OperationType: domain.PerformancePolicyCreate, TargetID: "performance-policies", IdempotencyKey: "performance_http_create_01", RequestFingerprint: first["receipt"].(map[string]any)["requestFingerprint"].(string)})
	recovered := h.call("POST", "/api/dreamecho/v1/performance-policy-original-read-queries", string(q), "")
	if recovered.Code != 200 || recovered.Body.String() != created.Body.String() {
		t.Fatal("history replaced by current")
	}
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/performance-policies/current", "", ""), 200)
	if current["metadata"].(map[string]any)["revision"] != float64(2) {
		t.Fatal("head regressed")
	}
	if created.Header().Get("Cache-Control") != "no-store" || created.Header().Get("ETag") != meta["etag"] {
		t.Fatal("private response headers")
	}
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_http_exists_03"), 409)
	decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, body, "performance_http_stale_04", meta["etag"].(string)), 412)
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/performance-policies", string(policyChanged(t, body, "changed")), "performance_http_create_01"), 409)
}

type policySwitchUOW struct {
	inner, override ports.UnitOfWork
	calls           int
}

func (u *policySwitchUOW) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	if u.override != nil {
		return u.override.Within(ctx, s, fn)
	}
	return u.inner.Within(ctx, s, fn)
}

// Forward real PostgreSQL traffic until its durable COMMIT reply, then lose
// precisely that acknowledgment. This proxy never invents a database response.
func policyDropCommitReply(t *testing.T, host string, port uint16) (string, <-chan struct{}) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	dropped := make(chan struct{})
	go func() {
		client, err := listener.Accept()
		if err != nil {
			return
		}
		// This fault endpoint owns exactly one data connection. Reject later
		// pgx cancellation connections instead of leaving them unaccepted until
		// pool cleanup waits its full default bound. Accepted sockets stay open.
		_ = listener.Close()
		defer client.Close()
		backend, err := net.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
		if err != nil {
			return
		}
		defer backend.Close()
		go func() { _, _ = io.Copy(backend, client); _ = backend.Close() }()
		for {
			var header [5]byte
			if _, err = io.ReadFull(backend, header[:]); err != nil {
				return
			}
			n := binary.BigEndian.Uint32(header[1:])
			if n < 4 || n > 1048576 {
				return
			}
			body := make([]byte, int(n)-4)
			if _, err = io.ReadFull(backend, body); err != nil {
				return
			}
			if header[0] == 'C' && string(body) == "COMMIT\x00" {
				close(dropped)
				return
			}
			if _, err = client.Write(header[:]); err != nil {
				return
			}
			if _, err = client.Write(body); err != nil {
				return
			}
		}
	}()
	return listener.Addr().String(), dropped
}

func TestPerformancePolicyHTTPActualLostCommitReplyRecoversWithoutRepublishing(t *testing.T) {
	var switcher *policySwitchUOW
	var identityConfig *core.PublicCoreConfig
	h, service, body := realPolicyHTTP(t, "network-unknown", func(c *core.PublicCoreConfig) {
		switcher = &policySwitchUOW{inner: c.UnitOfWork}
		c.UnitOfWork = switcher
		identityConfig = c
	})
	cfg, err := pgxpool.ParseConfig(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
	proxyHost, proxyPort, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.ParseUint(proxyPort, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Host = proxyHost
	cfg.ConnConfig.Port = uint16(port)
	cfg.ConnConfig.User = h.login
	cfg.ConnConfig.Password = h.loginPool.Config().ConnConfig.Password
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	manager, err := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	switcher.override = composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(manager), identityConfig.Identity, time.Now)
	key := "performance_real_unknown_create_01"
	unknown := h.call("POST", "/api/dreamecho/v1/performance-policies", string(body), key)
	if unknown.Code != 503 || !strings.Contains(unknown.Body.String(), "DREAMECHO_OPERATION_UNKNOWN_OUTCOME") || strings.Contains(unknown.Body.String(), "Independent model") {
		t.Fatalf("unknown leaked success/failure %d %s", unknown.Code, unknown.Body.String())
	}
	if switcher.calls != 1 {
		t.Fatalf("unknown outcome started another transaction/probe: %d", switcher.calls)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("COMMIT reply was not dropped")
	}
	switcher.override = nil
	decoded, err := service.DecodeCreate(body)
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(domain.PerformancePolicyOriginalQuery{OperationType: domain.PerformancePolicyCreate, TargetID: "performance-policies", IdempotencyKey: key, RequestFingerprint: decoded.RequestFingerprint})
	first := h.call("POST", "/api/dreamecho/v1/performance-policy-original-read-queries", string(query), "")
	second := h.call("POST", "/api/dreamecho/v1/performance-policy-original-read-queries", string(query), "")
	policyProof(t, first, 200)
	policyProof(t, second, 200)
	if first.Body.String() != second.Body.String() {
		t.Fatal("readonly recovery recomputed")
	}
	replay := h.call("POST", "/api/dreamecho/v1/performance-policies", string(body), key)
	if replay.Code != 201 || replay.Body.String() != first.Body.String() {
		t.Fatal("original exact replay published again")
	}
	var commands, revisions int
	if err = h.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.performance_policy_commands WHERE tenant_id=$1 AND region=$2),(SELECT count(*) FROM dreamecho_operations.performance_policy_revisions WHERE tenant_id=$1 AND region=$2)`, h.scope.TenantID, h.scope.Region).Scan(&commands, &revisions); err != nil {
		t.Fatal(err)
	}
	if commands != 1 || revisions != 1 {
		t.Fatalf("unknown republished %d/%d", commands, revisions)
	}
}
func TestPerformancePolicyHTTPConcurrentCASHasOneWinnerAndRevocationDenies(t *testing.T) {
	h, _, body := realPolicyHTTP(t, "concurrent", nil)
	first := policyProof(t, h.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_cas_create_01"), 201)
	meta := policyMetadata(first)
	path := "/api/dreamecho/v1/performance-policies/" + meta["policyId"].(string)
	results := make(chan int, 2)
	var group sync.WaitGroup
	for _, key := range []string{"performance_cas_update_02", "performance_cas_update_03"} {
		group.Add(1)
		go func(key string) {
			defer group.Done()
			results <- contentRevisionCall(h, "PUT", path, body, key, meta["etag"].(string)).Code
		}(key)
	}
	group.Wait()
	close(results)
	counts := map[int]int{}
	for status := range results {
		counts[status]++
	}
	if counts[200] != 1 || counts[412] != 1 {
		t.Fatalf("CAS results %v", counts)
	}
	if _, err := h.pool.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region); err != nil {
		t.Fatal(err)
	}
	decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/performance-policies/current", "", ""), 401)
}
func TestPerformancePolicyHTTPRequiresOperatorAndCurrentWriterContinuity(t *testing.T) {
	h, _, body := realPolicyHTTP(t, "authority", nil)
	player := realHTTP(t, newScopedFixture(t, false, "policy-player"))
	decodeContentHTTP(t, player.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_player_denied_01"), 403)
	author, _, _ := realContentHTTPConfigured(t, "policy-author", nil)
	decodeContentHTTP(t, author.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_author_denied_01"), 403)
	if _, err := h.pool.Exec(context.Background(), `UPDATE dreamecho_operations.authority_continuity SET ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region); err != nil {
		t.Fatal(err)
	}
	w := h.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_writer_denied_01")
	if w.Code != 503 || !strings.Contains(w.Body.String(), "DREAMECHO_AUTHORITY_CONTINUITY_UNPROVEN") {
		t.Fatalf("writer continuity %d %s", w.Code, w.Body.String())
	}
}

type policyObservedRollback struct {
	inner        ports.UnitOfWork
	sqlCode      string
	transactions int
}

func (u *policyObservedRollback) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	u.transactions++
	k, err := u.inner.Within(ctx, s, fn)
	var server *pgconn.PgError
	if errors.As(err, &server) {
		u.sqlCode = server.Code
	}
	return k, err
}

func TestPerformancePolicyHTTPDeferredExpiryMapsKnownRollbackToUnauthorized(t *testing.T) {
	var observed *policyObservedRollback
	h, _, body := realPolicyHTTP(t, "deferred-expiry", func(c *core.PublicCoreConfig) {
		observed = &policyObservedRollback{inner: c.UnitOfWork}
		c.UnitOfWork = observed
	})
	suffix := strings.TrimPrefix(h.id("trigger", "expiry"), "de_trigger_")
	name := "policy_expiry_" + suffix
	function := "dreamecho_operations." + name
	// Delay only this test tenant's deferred COMMIT work, after application and
	// guarded-UoW tail checks, until its real membership passively expires.
	ddl := `CREATE FUNCTION ` + function + `() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.tenant_id='` + h.scope.TenantID + `' THEN PERFORM pg_sleep(2.2); END IF; RETURN NEW; END $$; CREATE CONSTRAINT TRIGGER ` + name + ` AFTER INSERT ON dreamecho_operations.performance_policy_bodies DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION ` + function + `() `
	if _, err := h.pool.Exec(context.Background(), ddl); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = h.pool.Exec(context.Background(), `DROP TRIGGER `+name+` ON dreamecho_operations.performance_policy_bodies; DROP FUNCTION `+function+`()`)
	})
	if _, err := h.pool.Exec(context.Background(), `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '2 seconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region); err != nil {
		t.Fatal(err)
	}
	response := h.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_expiry_create_01")
	if observed.sqlCode != "23514" || response.Code != 401 || observed.transactions != 2 {
		t.Fatalf("late authority classified incorrectly code=%s status=%d transactions=%d %s", observed.sqlCode, response.Code, observed.transactions, response.Body.String())
	}
	var count int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_operations.performance_policy_heads WHERE tenant_id=$1 AND region=$2`, h.scope.TenantID, h.scope.Region).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired write committed count=%d err=%v", count, err)
	}
}

func TestPerformancePolicyHTTPIndependentRawAndCanonicalBudgets(t *testing.T) {
	h, _, body := realPolicyHTTP(t, "budgets", nil)
	padded := string(body) + strings.Repeat(" ", domain.MaxPerformancePolicyRequestBytes-len(body))
	policyProof(t, h.call("POST", "/api/dreamecho/v1/performance-policies", padded, "performance_budget_exact_01"), 201)
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/performance-policies", padded+" ", "performance_budget_over_02"), 422)
	var request map[string]any
	if json.Unmarshal(body, &request) != nil {
		t.Fatal("fixture")
	}
	definition := request["definition"].(map[string]any)
	models := definition["models"].([]any)
	for len(models) < 128 {
		raw, _ := json.Marshal(models[0])
		var clone map[string]any
		_ = json.Unmarshal(raw, &clone)
		clone["key"] = "extra_model_" + strconv.Itoa(len(models))
		models = append(models, clone)
	}
	definition["models"] = models
	for _, item := range models {
		item.(map[string]any)["label"] = map[string]any{"en": strings.Repeat("🌌", 120), "zh": strings.Repeat("🌌", 120)}
	}
	var oversized []byte
	for n := 1; n <= 256; n++ {
		for _, item := range models {
			item.(map[string]any)["providerModelKey"] = strings.Repeat("🌌", n)
		}
		raw := performanceCanonical(t, definition)
		if len(raw) > domain.MaxPerformancePolicyBytes {
			oversized = []byte(`{"definition":` + raw + `}`)
			break
		}
	}
	if len(oversized) <= domain.MaxPerformancePolicyBytes || len(oversized) > domain.MaxPerformancePolicyRequestBytes {
		t.Fatalf("wrong inner-boundary fixture size %d", len(oversized))
	}
	if err := loadHTTPValidator(t).Validate("#/$defs/CreatePerformancePolicyRequest", oversized); err != nil {
		t.Fatalf("inner budget source must be structurally valid: %v", err)
	}
	w := h.call("POST", "/api/dreamecho/v1/performance-policies", string(oversized), "performance_definition_over_03")
	if w.Code != 422 || !strings.Contains(w.Body.String(), "DREAMECHO_PERFORMANCE_POLICY_INVALID") {
		t.Fatalf("canonical body budget bypassed %d %s", w.Code, w.Body.String())
	}
	var revisions int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_operations.performance_policy_revisions WHERE tenant_id=$1 AND region=$2`, h.scope.TenantID, h.scope.Region).Scan(&revisions); err != nil || revisions != 1 {
		t.Fatalf("budget rejection changed publication %d %v", revisions, err)
	}
}

func TestPerformancePolicyHTTPSameTenantOperatorsShareCurrentButNotOriginals(t *testing.T) {
	h, _, body := realPolicyHTTP(t, "owner-one", nil)
	first := policyProof(t, h.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_owner_original_01"), 201)
	f := newScopedFixture(t, false, "owner-two")
	f.scope.TenantID = h.scope.TenantID
	f.scope.InstanceID = ""
	f.scope.BranchID = ""
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,19,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'OPERATOR',1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "operator"), time.Now().Add(time.Hour)); err != nil {
			return err
		}
		attachment, err := adapter.PrimaryAttachment(ctx)
		if err != nil {
			return err
		}
		w, err := adapter.NewAttachedPrimaryWitness(attachment, 1, true)
		if err != nil {
			return err
		}
		f.config.Authority = w
		return w.InitializeDevelopmentAuthority(ctx, f.scope, time.Now().Add(time.Hour))
	})
	service := core.NewPerformancePolicyCatalogService(adapter.NewPerformancePolicyCatalogStore(), loadHTTPValidator(t))
	other := realHTTPUsingRole(t, f, 19, identityDomain.Operator, func(c *core.PublicCoreConfig) { c.PerformancePolicies = service })
	current := decodeContentHTTP(t, other.call("GET", "/api/dreamecho/v1/performance-policies/current", "", ""), 200)
	if current["metadata"].(map[string]any)["policyId"] != policyMetadata(first)["policyId"] {
		t.Fatal("tenant current not shared")
	}
	query, _ := json.Marshal(first["receipt"])
	var q map[string]any
	_ = json.Unmarshal(query, &q)
	for _, key := range []string{"metadata", "previousMetadata", "operationId"} {
		delete(q, key)
	}
	query, _ = json.Marshal(q)
	absent := decodeContentHTTP(t, other.call("POST", "/api/dreamecho/v1/performance-policy-original-read-queries", string(query), ""), 200)
	if len(absent) != 1 || absent["kind"] != "not_located" {
		t.Fatal("other operator original disclosed")
	}
	foreign, _, _ := realPolicyHTTP(t, "foreign-tenant", nil)
	decodeContentHTTP(t, foreign.call("GET", "/api/dreamecho/v1/performance-policies/current", "", ""), 404)
}
