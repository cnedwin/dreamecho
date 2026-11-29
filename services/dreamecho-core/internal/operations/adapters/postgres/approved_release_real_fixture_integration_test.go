//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5/pgxpool"
)

// References only: never put tokens, database passwords, a claimed PASS, an
// approval or synthesized dispatch evidence in this manifest. The configured
// real service must have a fresh pending submission and completed V5 rehearsal.
type approvedReleaseRealManifest struct {
	SchemaVersion                 string          `json:"schemaVersion"`
	BaseURL                       string          `json:"baseUrl"`
	DatabaseName                  string          `json:"databaseName"`
	TenantID                      string          `json:"tenantId"`
	Region                        string          `json:"region"`
	AuthorPrincipalID             string          `json:"authorPrincipalId"`
	ReviewerPrincipalID           string          `json:"reviewerPrincipalId"`
	PlayerPrincipalID             string          `json:"playerPrincipalId"`
	SubmissionID                  string          `json:"submissionId"`
	ExpectedBindingHash           string          `json:"expectedBindingHash"`
	ExpectedPrivateProjectionHash string          `json:"expectedPrivateProjectionHash"`
	PrivateRehearsalGrantIDs      []string        `json:"privateRehearsalGrantIds"`
	CommandPrefix                 string          `json:"commandPrefix"`
	ClientCapabilities            json.RawMessage `json:"clientCapabilities"`
}

type approvedReleaseRealFixture struct {
	manifest  approvedReleaseRealManifest
	validator *wire.Validator
	client    *http.Client
	pool      *pgxpool.Pool
	tokens    map[string]string
	journal   string
}

func approvedReleaseRealJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func approvedReleaseRealDecode(t *testing.T, raw []byte, v any) {
	t.Helper()
	if e := json.Unmarshal(raw, v); e != nil {
		t.Fatal("invalid bounded real response", e)
	}
}
func approvedReleaseRealFixtureFromEnvironment(t *testing.T) *approvedReleaseRealFixture {
	t.Helper()
	path := os.Getenv("DREAMECHO_APPROVED_RELEASE_TEST_MANIFEST")
	if path == "" {
		if os.Getenv("DREAMECHO_APPROVED_RELEASE_TEST_REQUIRED") == "1" {
			t.Fatal("real approved-release fixture is required; no prepared rehearsal manifest configured")
		}
		t.Skip("NOT_RUN: requires configured scratch API, independent sessions and actual completed V5 rehearsal; no PASS/auth fixture is synthesized")
	}
	if !filepath.IsAbs(path) {
		t.Fatal("explicit absolute fixture manifest required")
	}
	file, e := os.Open(path)
	if e != nil {
		t.Fatal("read real fixture manifest", e)
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 65537))
	decoder.DisallowUnknownFields()
	var m approvedReleaseRealManifest
	if e = decoder.Decode(&m); e != nil {
		t.Fatal("invalid reference-only fixture manifest", e)
	}
	if decoder.Decode(new(any)) != io.EOF {
		t.Fatal("one bounded manifest required")
	}
	u, e := url.Parse(m.BaseURL)
	if e != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || !approvedReleaseRealLoopback(u.Hostname()) {
		t.Fatal("explicit loopback scratch API required")
	}
	if m.SchemaVersion != "1" || m.Region == "" || !regexp.MustCompile(`^dreamecho_d1_[A-Za-z0-9_]+$`).MatchString(m.DatabaseName) || !regexp.MustCompile(`^[A-Za-z0-9_-]{16,96}$`).MatchString(m.CommandPrefix) {
		t.Fatal("explicit owned scratch fixture identity/prefix required")
	}
	v := loadHTTPValidator(t) // Reuses the repository's real integration contract fixture.
	for _, value := range []struct{ ref, value string }{{"TenantId", m.TenantID}, {"PrincipalId", m.AuthorPrincipalID}, {"PrincipalId", m.ReviewerPrincipalID}, {"PrincipalId", m.PlayerPrincipalID}, {"Hash", m.ExpectedBindingHash}, {"Hash", m.ExpectedPrivateProjectionHash}} {
		if v.Validate("#/$defs/"+value.ref, approvedReleaseRealJSON(t, value.value)) != nil {
			t.Fatal("invalid fixture reference", value.ref)
		}
	}
	if m.AuthorPrincipalID == m.ReviewerPrincipalID || m.AuthorPrincipalID == m.PlayerPrincipalID || m.ReviewerPrincipalID == m.PlayerPrincipalID {
		t.Fatal("three independent actual author/reviewer/player identities required")
	}
	if v.Validate("#/$defs/PublicationRehearsalProbeRequestV2", approvedReleaseRealJSON(t, map[string]any{"schemaVersion": "2", "submissionId": m.SubmissionID, "expectedBindingHash": m.ExpectedBindingHash, "privateRehearsalGrantIds": m.PrivateRehearsalGrantIDs, "expectedPrivateProjectionHash": m.ExpectedPrivateProjectionHash})) != nil || v.Validate("#/$defs/ClientCapabilities", m.ClientCapabilities) != nil {
		t.Fatal("actual V2 rehearsal references and reader capabilities required")
	}
	var caps struct{ SupportedApprovedExperimentPolicies []string }
	approvedReleaseRealDecode(t, m.ClientCapabilities, &caps)
	if len(caps.SupportedApprovedExperimentPolicies) != 1 || caps.SupportedApprovedExperimentPolicies[0] != "dreamecho.approved_experiment.public_projection.v2" {
		t.Fatal("this test requires explicit V2-only reader capability")
	}
	tokens := map[string]string{}
	for _, role := range []string{"AUTHOR", "REVIEWER", "PLAYER"} {
		token := os.Getenv("DREAMECHO_APPROVED_RELEASE_" + role + "_TOKEN")
		if token == "" {
			t.Fatal("actual session token is missing for", role)
		}
		tokens[role] = token
	}
	// The existing integration DSN convention is reused only for read-only
	// observation. This helper grants no roles and writes no source/evidence rows.
	cfg, e := pgxpool.ParseConfig(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil || !approvedReleaseRealLoopback(approvedReleaseRealConfigHost(cfg)) || cfg.ConnConfig.Database != m.DatabaseName {
		t.Fatal("real service and explicitly owned observer database must match")
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal("open real read-only observer", e)
	}
	t.Cleanup(pool.Close)
	f := &approvedReleaseRealFixture{manifest: m, validator: v, pool: pool, tokens: tokens, journal: path + ".requests.jsonl", client: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	t.Cleanup(f.client.CloseIdleConnections)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var db string
	var relations bool
	if e = pool.QueryRow(ctx, `SELECT current_database(),to_regclass('dreamecho_content.approved_world_releases_v2') IS NOT NULL AND to_regclass('dreamecho_content.publication_rehearsal_coverage_v2') IS NOT NULL AND to_regclass('dreamecho_world.approved_experiment_entries') IS NOT NULL`).Scan(&db, &relations); e != nil || db != m.DatabaseName || !relations {
		t.Fatal("real 0066/0068 database dependency unavailable", e)
	}
	return f
}
func approvedReleaseRealConfigHost(cfg *pgxpool.Config) string {
	if cfg == nil || cfg.ConnConfig == nil {
		return ""
	}
	return cfg.ConnConfig.Host
}
func approvedReleaseRealLoopback(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func (f *approvedReleaseRealFixture) request(t *testing.T, role, method, path, requestRef string, body any, key string) (int, []byte) {
	t.Helper()
	var raw []byte
	if body != nil {
		raw = approvedReleaseRealJSON(t, body)
		if len(raw) > 16384 || f.validator.Validate("#/$defs/"+requestRef, raw) != nil {
			t.Fatal("test request is not the closed current contract", requestRef)
		}
	}
	if key != "" {
		// Durable token-free recovery reference precedes dispatch. A failed/unknown
		// response stops this scenario; a later run must inspect this same command.
		record := approvedReleaseRealJSON(t, map[string]any{"method": method, "path": path, "idempotencyKey": key, "request": json.RawMessage(raw)})
		journal, e := os.OpenFile(f.journal, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal("durable original-command journal required")
		}
		_, writeError := journal.Write(append(record, '\n'))
		syncError := journal.Sync()
		closeError := journal.Close()
		if writeError != nil || syncError != nil || closeError != nil {
			t.Fatal("original command was not dispatched because recovery journal was not durable")
		}
	}
	req, e := http.NewRequest(method, strings.TrimRight(f.manifest.BaseURL, "/")+"/api/dreamecho/v1/"+path, bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	req.Header.Set("Authorization", "Bearer "+f.tokens[role])
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	response, e := f.client.Do(req)
	if e != nil {
		t.Fatal("real HTTP outcome unknown; retain command prefix and inspect originals; no automatic retry", method, path)
	}
	defer response.Body.Close()
	data, e := io.ReadAll(io.LimitReader(response.Body, 1048577))
	if e != nil || len(data) > 1048576 {
		t.Fatal("bounded real response required")
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 && !strings.Contains(response.Header.Get("Cache-Control"), "no-store") {
		t.Fatal("real private/authority response lacks no-store", path)
	}
	return response.StatusCode, data
}
func (f *approvedReleaseRealFixture) success(t *testing.T, role, method, path, requestRef, responseRef string, body any, key string, want int) []byte {
	t.Helper()
	status, raw := f.request(t, role, method, path, requestRef, body, key)
	if status != want {
		var problem struct{ ErrorCode string }
		json.Unmarshal(raw, &problem)
		t.Fatalf("real %s: status=%d expected=%d code=%s (response body withheld)", path, status, want, problem.ErrorCode)
	}
	if f.validator.Validate("#/$defs/"+responseRef, raw) != nil {
		t.Fatal("real response violates current schema", responseRef)
	}
	return raw
}
func (f *approvedReleaseRealFixture) deniedEntry(t *testing.T, request any, key string) {
	t.Helper()
	status, raw := f.request(t, "PLAYER", "POST", "approved-experiment/world-instances", "CreateApprovedExperimentWorldRequestV1", request, key)
	var problem struct{ ErrorCode string }
	approvedReleaseRealDecode(t, raw, &problem)
	if status != 409 || problem.ErrorCode != "DREAMECHO_PUBLICATION_EVIDENCE_REQUIRED" {
		t.Fatalf("entry must fail for current source/release evidence, not another error: status=%d code=%s", status, problem.ErrorCode)
	}
}
func (f *approvedReleaseRealFixture) counts(t *testing.T, publication string) [2]int64 {
	t.Helper()
	m := f.manifest
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var n [2]int64
	e := f.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_content.approved_experiment_access_grants WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND author_principal_id=$4 AND publication_id=$5),(SELECT count(*) FROM dreamecho_world.approved_experiment_entries WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND grant_author_principal_id=$4 AND publication_id=$5)`, m.TenantID, m.PlayerPrincipalID, m.Region, m.AuthorPrincipalID, publication).Scan(&n[0], &n[1])
	if e != nil {
		t.Fatal("read-only actual grant/World observation", e)
	}
	return n
}
