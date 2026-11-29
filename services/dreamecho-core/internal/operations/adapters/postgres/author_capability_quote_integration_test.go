//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

type noQuoteVendor struct{}

func (noQuoteVendor) SendAuthorCapability(context.Context, *core.AuthorCapabilityPermit) ([]byte, error) {
	return nil, errors.New("quote must never invoke provider")
}

func TestAuthorCapabilityQuoteRealOriginalAfterExpiryAndPolicyChange(t *testing.T) {
	registry := newProductionAuthorRegistryFixture(t)
	op, f := registry.operator, registry.execution
	op.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'AUTHOR',1,$5)`, op.scope.TenantID, op.scope.PrincipalID, op.scope.Region, op.id("membership", "v2-quote-author"), time.Now().Add(time.Hour))
		return err
	})
	var service *core.AuthorCapabilityQuoteService
	var identityService *identity.Service
	author := realHTTPUsingRole(t, op.fixture, 19, identityDomain.Author, func(c *core.PublicCoreConfig) {
		identityService = c.Identity
		configureRetailQuoteHTTP(t, c)
		configureAuthorGenerationHTTP(t, c)
		validator := loadHTTPValidator(t)
		base := adapter.NewUnitOfWork(f.manager)
		projection := content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), validator)
		execution, err := core.NewAuthorCapabilityExecutionService(core.AuthorExecutionServiceConfig{Coordinator: c.Coordinator, BaseUnitOfWork: base, Store: f.store, Discovery: adapter.NewAuthorExecutionDiscovery(f.discovery), Commerce: c.PerformanceOperations, Content: c.GenerationSources, EditorProjection: projection, Validator: validator, ServiceKey: f.registration.ServiceKey, Region: f.scope.Region, RunnerID: typed("worker", t.Name()+"v2quote"), LeaseDuration: 5 * time.Second}, registry.store)
		if err != nil {
			t.Fatal("production execution service unavailable")
		}
		follow, err := core.NewAuthorCapabilityService(core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: registry.store, Validator: validator, Sender: noQuoteVendor{}, SigningKey: []byte(strings.Repeat("k", 32))})
		if err != nil {
			t.Fatal("production capability service unavailable")
		}
		service = &core.AuthorCapabilityQuoteService{Enabled: true, UnitOfWork: composition.NewGuardedUnitOfWork(base, c.Identity, time.Now), Identity: c.Identity, Customer: c.CustomerPerformance, Quotes: c.PerformanceQuotes, Coordinator: c.Coordinator, Registry: registry.store, Execution: follow}
	})
	schema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if err != nil {
		t.Fatal("schema unavailable")
	}
	budget, err := transport.NewAdmissionBudget(transport.AdmissionBudgetConfig{})
	if err != nil {
		t.Fatal("admission setup failed")
	}
	handler, err := transport.NewAuthorCapabilityQuoteHandler(service, composition.NewSessionAuthorizer(f.manager, identityService, time.Now), schema, budget)
	if err != nil {
		t.Fatal("quote handler setup failed")
	}
	request := map[string]any{}
	if json.Unmarshal(retailScratchRequest(t, author), &request) != nil {
		t.Fatal("quote request setup failed")
	}
	body := map[string]any{"schemaVersion": "2", "request": request, "procurement": map[string]any{"allowBackup": false, "allowUncertainPrimaryBackup": false, "maxGenerationCalls": 1, "maxReadOnlyPollCalls": 0}}
	send := func(v map[string]any) *httptest.ResponseRecorder {
		data, e := json.Marshal(v)
		if e != nil {
			t.Fatal("request encoding failed")
		}
		r := httptest.NewRequest(http.MethodPost, transport.AuthorCapabilityQuotePath, strings.NewReader(string(data)))
		r.Header.Set("Authorization", "Bearer "+author.token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "author_v2_quote_original_01")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	counts := func() [4]int {
		var c [4]int
		err := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.account_holds WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.reservations WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1)`, f.scope.TenantID).Scan(&c[0], &c[1], &c[2], &c[3])
		if err != nil {
			t.Fatal("financial/dispatch count unavailable")
		}
		return c
	}
	before := counts()
	first := send(body)
	if first.Code != 200 {
		t.Fatalf("first V2 quote failed: HTTP %d", first.Code)
	}
	var firstResult core.AuthorCapabilityQuoteResult
	if json.Unmarshal(first.Body.Bytes(), &firstResult) != nil {
		t.Fatal("quote response invalid")
	}
	if counts() != before {
		t.Fatal("quote created hold, reservation, or dispatch")
	}
	// Two first requests share a new key and start together against the real handler.
	concurrentBody, err := json.Marshal(body)
	if err != nil {
		t.Fatal("concurrent request encoding failed")
	}
	quoteCounts := func(id string) (int, int) {
		var parent, frozen int
		e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND ($4='' OR quote_id=$4)), (SELECT count(*) FROM dreamecho_operations.capability_execution_quotes WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND ($4='' OR quote_id=$4))`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, id).Scan(&parent, &frozen)
		if e != nil {
			t.Fatal("concurrent quote count unavailable")
		}
		return parent, frozen
	}
	parentBefore, frozenCountBefore := quoteCounts("")
	start := make(chan struct{})
	ready := make(chan struct{}, 2)
	results := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		go func() {
			ready <- struct{}{}
			<-start
			r := httptest.NewRequest(http.MethodPost, transport.AuthorCapabilityQuotePath, strings.NewReader(string(concurrentBody)))
			r.Header.Set("Authorization", "Bearer "+author.token)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Idempotency-Key", "author_v2_quote_concurrent_01")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			results <- w
		}()
	}
	<-ready
	<-ready
	close(start)
	left, right := <-results, <-results
	if left.Code != 200 || right.Code != 200 || left.Body.String() != right.Body.String() {
		t.Fatalf("concurrent originals differ: HTTP %d and %d", left.Code, right.Code)
	}
	var concurrentResult core.AuthorCapabilityQuoteResult
	if json.Unmarshal(left.Body.Bytes(), &concurrentResult) != nil {
		t.Fatal("concurrent quote response invalid")
	}
	concurrentID := concurrentResult.Quote.Quote.Metadata.QuoteID
	if concurrentID == "" || concurrentID == firstResult.Quote.Quote.Metadata.QuoteID {
		t.Fatal("new key did not create a distinct quote")
	}
	parents, frozen := quoteCounts(concurrentID)
	parentAfter, frozenCountAfter := quoteCounts("")
	if parents != 1 || frozen != 1 || parentAfter != parentBefore+1 || frozenCountAfter != frozenCountBefore+1 {
		t.Fatal("concurrent first requests did not preserve exactly one parent and frozen quote")
	}
	if counts() != before {
		t.Fatal("concurrent quote created hold, reservation, or dispatch")
	}
	quoteID := firstResult.Quote.Quote.Metadata.QuoteID
	var frozenBefore, frozenAfter string
	k, err := f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT frozen_json FROM dreamecho_operations.capability_execution_quotes WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND quote_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, quoteID).Scan(&frozenBefore)
	})
	if k != platform.Committed || err != nil {
		t.Fatal("original frozen quote unavailable")
	}
	k, err = f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.capability_execution_quotes SET quote_id=quote_id WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND quote_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, quoteID)
		return e
	})
	var pgErr *pgconn.PgError
	if k == platform.Committed || !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatal("frozen quote update must be rejected")
	}
	k, err = f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT frozen_json FROM dreamecho_operations.capability_execution_quotes WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND quote_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, quoteID).Scan(&frozenAfter)
	})
	if k != platform.Committed || err != nil || frozenAfter != frozenBefore {
		t.Fatal("frozen quote changed after denied update")
	}
	changed := policyChanged(t, registry.policyBody, "V2 historical policy drift")
	path := "/api/dreamecho/v1/performance-policies/" + registry.policyMeta["policyId"].(string)
	policyProof(t, contentRevisionCall(op, "PUT", path, changed, "author_v2_policy_drift_02", registry.policyMeta["etag"].(string)), 200)
	wait := time.Until(firstResult.ExpiresAt) + 250*time.Millisecond
	if wait > 65*time.Second {
		t.Fatal("quote expiry exceeds bounded test")
	}
	if wait > 0 {
		time.Sleep(wait)
	}
	replay := send(body)
	if replay.Code != 200 || replay.Body.String() != first.Body.String() {
		t.Fatalf("expired historical quote replay differs: HTTP %d", replay.Code)
	}
	consent := body["procurement"].(map[string]any)
	consent["allowBackup"] = true
	conflict := send(body)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("changed consent must conflict: HTTP %d", conflict.Code)
	}
	if counts() != before {
		t.Fatal("replay or conflict created hold, reservation, or dispatch")
	}
}
