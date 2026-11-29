//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	operationsDB "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	domain "dreamecho.local/core/internal/operations/domain"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func generationAdoptionHTTP(t *testing.T, x *actualAuthorExecution, configure ...func(*core.PublicCoreConfig)) *httpFixture {
	t.Helper()
	c := x.config
	c.GenerationAdoptions = content.NewGenerationAdoptionService(contentDB.NewStore(), loadHTTPValidator(t), c.GenerationSources, c.Characters, c.Content)
	for _, f := range configure {
		f(&c)
	}
	cfg := x.f.admin.Config().Copy()
	cfg.ConnConfig.User = x.http.login
	cfg.ConnConfig.Password = x.http.loginPool.Config().ConnConfig.Password
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, e := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	api, e := os.ReadFile(filepath.Join(root, "contracts/openapi/public.openapi.json"))
	if e != nil {
		t.Fatal(e)
	}
	handler, e := transport.New(transport.Config{SchemaJSON: schema, OpenAPIJSON: api, Authorizer: composition.NewSessionAuthorizer(manager, c.Identity, time.Now), Application: core.NewPublicCore(c)})
	if e != nil {
		t.Fatal(e)
	}
	return &httpFixture{fixture: x.http.fixture, handler: handler, token: x.http.token, login: x.http.login, loginPool: pool}
}

func TestGenerationAdoptionActualTCPUnknownRecoversMetadataWithoutAnotherWrite(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	claim, e := x.service.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil {
		t.Fatal(e)
	}
	result, e := x.service.ExecuteLocal(context.Background(), claim.Capability)
	if e != nil || result.Terminal == nil {
		t.Fatal(e)
	}
	var terminal map[string]any
	_ = json.Unmarshal(result.Terminal.Body, &terminal)
	generated := terminal["result"].(map[string]any)
	admission := x.write["admission"].(map[string]any)
	ab := admission["body"].(map[string]any)
	editor := ab["binding"].(map[string]any)["task"].(map[string]any)["purpose"].(map[string]any)["editor"].(map[string]any)
	id := editor["characterAssetId"].(string)
	ordinary := generationAdoptionHTTP(t, x)
	head := decodeContentHTTP(t, ordinary.call("GET", "/api/dreamecho/v1/character-assets/"+id, "", ""), 200)
	m := head["metadata"].(map[string]any)
	definition := head["snapshot"].(map[string]any)["definition"]
	source := map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "operationId": x.locator.OperationID, "admissionContentHash": admission["metadata"].(map[string]any)["contentHash"], "terminalContentHash": result.Terminal.Metadata.ContentHash, "resultId": generated["resultId"], "resultContentHash": generated["contentHash"]}
	request := map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "source": source, "target": map[string]any{"kind": "character_asset", "characterAssetId": id, "revision": m["revision"], "contentHash": m["contentHash"], "etag": m["etag"]}, "field": "publicDescription", "definition": definition}
	raw, _ := json.Marshal(request)
	cfg := x.f.admin.Config().Copy()
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
	host, portText, e := net.SplitHostPort(address)
	if e != nil {
		t.Fatal(e)
	}
	port, e := strconv.ParseUint(portText, 10, 16)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.Host = host
	cfg.ConnConfig.Port = uint16(port)
	cfg.ConnConfig.User = x.http.login
	cfg.ConnConfig.Password = x.http.loginPool.Config().ConnConfig.Password
	cfg.MaxConns = 1
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	switcher := &policySwitchUOW{inner: x.config.UnitOfWork, override: composition.NewGuardedUnitOfWork(operationsDB.NewUnitOfWork(manager), x.config.Identity, time.Now)}
	faulty := generationAdoptionHTTP(t, x, func(c *core.PublicCoreConfig) { c.UnitOfWork = switcher })
	before := retailFinancialCounts(t, ordinary)
	unknown := faulty.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(raw), "r30_tcp_unknown_adoption_01")
	if unknown.Code != 503 || !strings.Contains(unknown.Body.String(), "DREAMECHO_OPERATION_UNKNOWN_OUTCOME") || strings.Contains(unknown.Body.String(), "\"receipt\"") {
		t.Fatal("positive TCP unknown disclosed outcome", unknown.Code, unknown.Body.String())
	}
	if switcher.calls != 1 {
		t.Fatal("unknown started a successor UOW", switcher.calls)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("actual server COMMIT frame not dropped")
	}
	codec := content.NewGenerationAdoptionService(nil, loadHTTPValidator(t), nil, nil, nil)
	_, fp, e := codec.Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	query, _ := json.Marshal(map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "idempotencyKey": "r30_tcp_unknown_adoption_01", "requestFingerprint": fp})
	first := decodeContentHTTP(t, ordinary.call("POST", "/api/dreamecho/v1/generated-content-adoption-original-queries", string(query), ""), 200)
	second := decodeContentHTTP(t, ordinary.call("POST", "/api/dreamecho/v1/generated-content-adoption-original-queries", string(query), ""), 200)
	if performanceCanonical(t, first) != performanceCanonical(t, second) || first["kind"] != "located" {
		t.Fatal("readonly original differs")
	}
	var receipts, revisions int
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_content.generation_adoptions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_content.character_revisions WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&receipts, &revisions); e != nil || receipts != 1 || revisions != 2 {
		t.Fatal("unknown repeated content write", receipts, revisions, e)
	}
	if before != retailFinancialCounts(t, ordinary) {
		t.Fatal("adoption changed funding")
	}
}
func TestGenerationAdoptionActualResultSavesOneFieldAndDurableLineage(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	claim, e := x.service.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil {
		t.Fatal(e)
	}
	result, e := x.service.ExecuteLocal(context.Background(), claim.Capability)
	if e != nil || result.Knowledge != domain.Committed || result.Terminal == nil {
		t.Fatal(e)
	}
	var terminal map[string]any
	if json.Unmarshal(result.Terminal.Body, &terminal) != nil {
		t.Fatal("terminal")
	}
	generated := terminal["result"].(map[string]any)
	admission := x.write["admission"].(map[string]any)
	ab := admission["body"].(map[string]any)
	task := ab["binding"].(map[string]any)["task"].(map[string]any)
	editor := task["purpose"].(map[string]any)["editor"].(map[string]any)
	id := editor["characterAssetId"].(string)
	h := generationAdoptionHTTP(t, x)
	head := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/character-assets/"+id, "", ""), 200)
	metadata := head["metadata"].(map[string]any)
	definition := head["snapshot"].(map[string]any)["definition"].(map[string]any)
	definition["displayName"] = "Explicit unsaved name 保留"
	definition["publicDescription"] = ""
	query := map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "operationId": x.locator.OperationID, "admissionContentHash": admission["metadata"].(map[string]any)["contentHash"], "terminalContentHash": result.Terminal.Metadata.ContentHash, "resultId": generated["resultId"], "resultContentHash": generated["contentHash"]}
	request := map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "source": query, "target": map[string]any{"kind": "character_asset", "characterAssetId": id, "revision": metadata["revision"], "contentHash": metadata["contentHash"], "etag": metadata["etag"]}, "field": "publicDescription", "definition": definition}
	raw, _ := json.Marshal(request)
	before := retailFinancialCounts(t, h)
	adopted := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(raw), "generation_adoption_actual_01"), 201)
	receipt := adopted["receipt"].(map[string]any)
	saved := receipt["metadata"].(map[string]any)
	if saved["revision"] != float64(2) {
		t.Fatal("new version not saved", saved)
	}
	original := map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "idempotencyKey": receipt["idempotencyKey"], "requestFingerprint": receipt["requestFingerprint"]}
	originalJSON, _ := json.Marshal(original)
	again := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(raw), "generation_adoption_actual_01"), 200)
	if performanceCanonical(t, again) != performanceCanonical(t, adopted) {
		t.Fatal("adoption replay changed original")
	}
	current := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/character-assets/"+id, "", ""), 200)
	body := current["snapshot"].(map[string]any)["definition"].(map[string]any)
	deliveredJSON, _ := json.Marshal(query)
	delivered := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/authoring-performance-result-body-read-queries", string(deliveredJSON), ""), 200)
	if body["displayName"] != definition["displayName"] || body["publicDescription"] != delivered["payload"].(map[string]any)["text"] || performanceCanonical(t, body["tags"]) != performanceCanonical(t, definition["tags"]) {
		t.Fatal("field adoption lost editor values")
	}
	stale := h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(raw), "generation_adoption_stale_02")
	if stale.Code != 412 {
		t.Fatal("stale CAS accepted", stale.Code, stale.Body.String())
	}
	if after := retailFinancialCounts(t, h); before != after {
		t.Fatal("adoption changed money", before, after)
	}
	// A normal later edit has no client provenance marker. The database still
	// carries the root; there is no local-marker removal escape hatch.
	body["publicDescription"] = "Explicit human revision after adoption"
	edit, _ := json.Marshal(map[string]any{"definition": body})
	update := contentRevisionCall(h, "PUT", "/api/dreamecho/v1/character-assets/"+id, edit, "generation_adoption_human_03", saved["etag"].(string))
	characterHTTPReceipt(t, update, 200)
	var roots, receipts int
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_content.generation_adoption_roots WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_content.generation_adoptions WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&roots, &receipts); e != nil || roots != 2 || receipts != 1 {
		t.Fatal("durable provenance missing", roots, receipts, e)
	}
	inspected := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/generated-content-adoption-original-queries", string(originalJSON), ""), 200)
	if performanceCanonical(t, inspected) != performanceCanonical(t, adopted) {
		t.Fatal("metadata original differs")
	}
	// Two real HTTP callers submit the same immutable command. Only the first
	// creates a revision; the waiting peer receives that exact metadata original.
	latest := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/character-assets/"+id, "", ""), 200)
	lm := latest["metadata"].(map[string]any)
	raceRequest := map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "source": query, "target": map[string]any{"kind": "character_asset", "characterAssetId": id, "revision": lm["revision"], "contentHash": lm["contentHash"], "etag": lm["etag"]}, "field": "publicDescription", "definition": latest["snapshot"].(map[string]any)["definition"]}
	raceJSON, _ := json.Marshal(raceRequest)
	var wg sync.WaitGroup
	start := make(chan struct{})
	replies := make(chan struct {
		status int
		body   []byte
	}, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			w := h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(raceJSON), "generation_adoption_race_05")
			replies <- struct {
				status int
				body   []byte
			}{w.Code, append([]byte{}, w.Body.Bytes()...)}
		}()
	}
	close(start)
	wg.Wait()
	close(replies)
	var firstRace []byte
	created, replayed := 0, 0
	for reply := range replies {
		if reply.status == 201 {
			created++
		} else if reply.status == 200 {
			replayed++
		} else {
			t.Fatal("concurrent adoption failed", reply.status, string(reply.body))
		}
		if firstRace == nil {
			firstRace = reply.body
		} else if string(firstRace) != string(reply.body) {
			t.Fatal("peer original changed")
		}
	}
	if created != 1 || replayed != 1 {
		t.Fatal("two callers created extra versions", created, replayed)
	}
	var ref content.GenerationSourceReference
	refJSON, _ := json.Marshal(generated["source"])
	if json.Unmarshal(refJSON, &ref) != nil {
		t.Fatal("source reference")
	}
	actor := content.GenerationSourceActor{Scope: content.Scope{TenantID: x.f.scope.TenantID, PrincipalID: x.f.scope.PrincipalID, Region: x.f.scope.Region}, Purpose: "erase", SessionEpoch: 19, AuthorizationVersion: 1, SubjectExpiresAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)}
	k, e := x.f.within(func(ctx context.Context) error {
		gov, e := x.config.GenerationSources.LockGovernance(ctx, actor, content.GenerationWriteLock)
		if e != nil {
			return e
		}
		_, e = x.config.GenerationSources.Erase(ctx, actor, content.GenerationSourceErase{Reference: ref, ErasureID: x.http.id("erasure", "adopted-result"), ExpectedGovernanceEpoch: gov.Revision})
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("actual result erasure", k, e)
	}
	erased := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/character-assets/"+id, "", ""), 200)
	if erased["snapshot"].(map[string]any)["availability"] != "erased" {
		t.Fatal("ordinary human edit escaped result erasure")
	}
	metadataOriginal := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/generated-content-adoption-original-queries", string(originalJSON), ""), 200)
	if performanceCanonical(t, metadataOriginal) != performanceCanonical(t, adopted) {
		t.Fatal("erasure changed bodyless original")
	}
	if rejected := h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(raw), "generation_adoption_erased_04"); rejected.Code != 410 {
		t.Fatal("erased body adopted", rejected.Code)
	}
	if after := retailFinancialCounts(t, h); before != after {
		t.Fatal("adoption/erasure changed funding", before, after)
	}
}

func TestGenerationAdoptionActualTagsAndWorldSynopsisPreserveOtherFields(t *testing.T) {
	for _, field := range []string{"tags", "synopsis"} {
		t.Run(field, func(t *testing.T) {
			x := newActualAuthorExecution(t)
			terms := x.quote["quote"].(map[string]any)["terms"].(map[string]any)
			raw, _ := json.Marshal(terms["task"])
			var task map[string]any
			_ = json.Unmarshal(raw, &task)
			if field == "synopsis" {
				story, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/D1DevelopmentStory.json"))
				if e != nil {
					t.Fatal(e)
				}
				create, _ := json.Marshal(map[string]any{"definition": json.RawMessage(story), "locale": "en"})
				saved := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/content-packages", string(create), "r30_world_baseline_01"), 201)
				task["purpose"] = map[string]any{"kind": "account_generation", "editor": map[string]any{"kind": "world_draft", "packageId": saved["packageId"], "revision": 1, "contentHash": saved["contentHash"], "editorDraftKey": "r30_world_saved_editor_01", "editGeneration": 0}, "locale": "en"}
			} else {
				task["selection"] = map[string]any{"capability": "ugc_tags", "modeKey": nil, "offerKey": "ugc_tags_standard_offer"}
				task["parameters"] = map[string]any{"kind": "tags", "maxOutputTokens": 1024, "maxTags": 3, "maxTagCharacters": 40}
			}
			quoteRequest := map[string]any{"ownerScopeHash": terms["ownerScopeHash"], "catalogTag": terms["catalogTag"], "preferenceTag": terms["preferenceTag"], "entitlementRevision": terms["entitlement"].(map[string]any)["entitlementRevision"], "task": task}
			raw, _ = json.Marshal(quoteRequest)
			quoteWrite := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "r30_selected_quote_02"), 201)
			quote := quoteWrite["quote"].(map[string]any)
			qt := quote["terms"].(map[string]any)
			qm := quote["metadata"].(map[string]any)
			var accept map[string]any
			_ = json.Unmarshal(x.accept, &accept)
			accept["acceptance"] = map[string]any{"kind": "performance_quote", "quoteId": qm["quoteId"], "quoteTag": qm["etag"], "priceVersion": qt["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, qt["task"]))}
			x.accept, _ = json.Marshal(accept)
			x.admit(t)
			claim, e := x.service.Claim(context.Background(), x.locator)
			if e != nil || claim.Capability == nil {
				t.Fatal(e)
			}
			result, e := x.service.ExecuteLocal(context.Background(), claim.Capability)
			if e != nil || result.Knowledge != domain.Committed || result.Terminal == nil {
				t.Fatal(e)
			}
			var terminal map[string]any
			_ = json.Unmarshal(result.Terminal.Body, &terminal)
			generated := terminal["result"].(map[string]any)
			admission := x.write["admission"].(map[string]any)
			ab := admission["body"].(map[string]any)
			editor := task["purpose"].(map[string]any)["editor"].(map[string]any)
			h := generationAdoptionHTTP(t, x)
			path := "/api/dreamecho/v1/character-assets/"
			if field == "synopsis" {
				path = "/api/dreamecho/v1/content-packages/" + editor["packageId"].(string) + "/draft"
			} else {
				path += editor["characterAssetId"].(string)
			}
			head := decodeContentHTTP(t, h.call("GET", path, "", ""), 200)
			metadata := head["metadata"].(map[string]any)
			body := head["snapshot"].(map[string]any)["definition"].(map[string]any)
			target := map[string]any{"kind": "character_asset"}
			if field == "synopsis" {
				target["kind"] = "world_draft"
				for _, k := range []string{"packageId", "draftId", "revision", "contentHash", "etag", "locale"} {
					target[k] = metadata[k]
				}
				body["title"] = "Explicit unsaved world title"
				body[field] = ""
			} else {
				for _, k := range []string{"characterAssetId", "revision", "contentHash", "etag"} {
					target[k] = metadata[k]
				}
				body["displayName"] = "Explicit unsaved character name"
			}
			preserved := map[string]any{}
			for k, v := range body {
				if k != field {
					preserved[k] = v
				}
			}
			query := map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "operationId": x.locator.OperationID, "admissionContentHash": admission["metadata"].(map[string]any)["contentHash"], "terminalContentHash": result.Terminal.Metadata.ContentHash, "resultId": generated["resultId"], "resultContentHash": generated["contentHash"]}
			request := map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "source": query, "target": target, "field": field, "definition": body}
			raw, _ = json.Marshal(request)
			before := retailFinancialCounts(t, h)
			proof := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(raw), "r30_selected_adoption_03"), 201)
			if proof["receipt"].(map[string]any)["metadata"].(map[string]any)["revision"] != float64(2) {
				t.Fatal("new version missing")
			}
			next := decodeContentHTTP(t, h.call("GET", path, "", ""), 200)["snapshot"].(map[string]any)["definition"].(map[string]any)
			for k, v := range preserved {
				if performanceCanonical(t, map[string]any{"value": next[k]}) != performanceCanonical(t, map[string]any{"value": v}) {
					t.Fatal("unselected field changed", k)
				}
			}
			qraw, _ := json.Marshal(query)
			delivered := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/authoring-performance-result-body-read-queries", string(qraw), ""), 200)
			key := "text"
			if field == "tags" {
				key = "tags"
			}
			if performanceCanonical(t, map[string]any{"value": next[field]}) != performanceCanonical(t, map[string]any{"value": delivered["payload"].(map[string]any)[key]}) {
				t.Fatal("saved value was not actual governed result")
			}
			if before != retailFinancialCounts(t, h) {
				t.Fatal("adoption recharged")
			}
		})
	}
}
