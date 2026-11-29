//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

func realContentHTTP(t *testing.T) (*httpFixture, *content.Service, []byte) {
	return realContentHTTPConfigured(t, "", nil)
}
func realContentHTTPConfigured(t *testing.T, namespace string, configure func(*core.PublicCoreConfig)) (*httpFixture, *content.Service, []byte) {
	t.Helper()
	f := newScopedFixture(t, false, namespace)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls(tenant_id,principal_id,region,session_epoch,authorization_version,active) VALUES($1,$2,$3,17,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'AUTHOR',1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "author-http"), time.Now().Add(time.Hour))
		return err
	})
	validator := loadHTTPValidator(t)
	service := content.NewService(contentDB.NewStore(), definition.NewDecoder(validator))
	h := realHTTPUsingRole(t, f, 17, identityDomain.Author, func(config *core.PublicCoreConfig) {
		config.Content = service
		if configure != nil {
			configure(config)
		}
	})
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/D1DevelopmentStory.json"))
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{"definition": json.RawMessage(raw), "locale": "en"})
	if err != nil {
		t.Fatal(err)
	}
	return h, service, body
}

func TestContentHTTPReadErasureRetainsOriginalReceiptAndDeniesNewKeyResurrection(t *testing.T) {
	h, service, body := realContentHTTP(t)
	key := "dreamecho_snapshot_erased_key_01"
	created := h.call("POST", "/api/dreamecho/v1/content-packages", string(body), key)
	var original struct{ PackageID, ContentHash string }
	if created.Code != 201 || json.Unmarshal(created.Body.Bytes(), &original) != nil {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	decoded, err := service.DecodeCreate(body)
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(map[string]any{"idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	before := h.call("POST", "/api/dreamecho/v1/content-package-creation-read-queries", string(query), "")
	var prior struct{ Receipt json.RawMessage }
	if before.Code != 200 || json.Unmarshal(before.Body.Bytes(), &prior) != nil {
		t.Fatal(before.Code)
	}
	h.tx(func(ctx context.Context) error {
		_, err := service.EraseSnapshot(ctx, content.Scope{TenantID: h.scope.TenantID, PrincipalID: h.scope.PrincipalID, Region: h.scope.Region}, content.ErasureCommand{PackageID: original.PackageID, ErasureID: h.id("erasure", "http-body")})
		return err
	})
	for _, method := range []string{"GET", "READ", "REPLAY"} {
		var response *httptest.ResponseRecorder
		switch method {
		case "GET":
			response = h.call("GET", "/api/dreamecho/v1/content-packages/"+original.PackageID, "", "")
		case "READ":
			response = h.call("POST", "/api/dreamecho/v1/content-package-creation-read-queries", string(query), "")
		default:
			response = h.call("POST", "/api/dreamecho/v1/content-packages", string(body), key)
		}
		want := 200
		if method == "REPLAY" {
			want = 410
		}
		if response.Code != want {
			t.Fatalf("%s erased %d %s", method, response.Code, response.Body.String())
		}
		if method == "GET" {
			if loadHTTPValidator(t).Validate("#/$defs/ContentDraftErasedSnapshot", response.Body.Bytes()) != nil {
				t.Fatal("erased GET still carried a definition")
			}
		} else {
			var current struct {
				Receipt  json.RawMessage
				Snapshot json.RawMessage
			}
			if json.Unmarshal(response.Body.Bytes(), &current) != nil || string(current.Receipt) != string(prior.Receipt) || loadHTTPValidator(t).Validate("#/$defs/ContentDraftErasedSnapshot", current.Snapshot) != nil {
				t.Fatal("erasure changed receipt or recovered private body")
			}
		}
	}
	rejected := h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_new_suppressed_key_02")
	var problem struct{ ErrorCode string }
	if rejected.Code != 422 || json.Unmarshal(rejected.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_CONTENT_SUPPRESSED" {
		t.Fatalf("suppressed new key: %d %s", rejected.Code, rejected.Body.String())
	}
	h.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var bodies, receipts int
		err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_content.private_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND definition_json IS NOT NULL),(SELECT count(*) FROM dreamecho_content.package_creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&bodies, &receipts)
		if err == nil && (bodies != 0 || receipts != 1) {
			t.Fatalf("erasure/replay persisted body or new commitment: %d/%d", bodies, receipts)
		}
		return err
	})
}

func TestContentHTTPAuthorScopeAndCurrentPlayerCannotReadOrWriteDrafts(t *testing.T) {
	h, service, body := realContentHTTP(t)
	key := "dreamecho_private_scope_key_01"
	created := h.call("POST", "/api/dreamecho/v1/content-packages", string(body), key)
	var saved struct{ PackageID string }
	if created.Code != 201 || json.Unmarshal(created.Body.Bytes(), &saved) != nil {
		t.Fatal(created.Code)
	}
	decoded, _ := service.DecodeCreate(body)
	query, _ := json.Marshal(map[string]any{"idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	other, _, _ := realContentHTTPConfigured(t, "other-author", nil)
	foreign := other.call("GET", "/api/dreamecho/v1/content-packages/"+saved.PackageID, "", "")
	if foreign.Code != 404 {
		t.Fatalf("foreign author body disclosure: %d", foreign.Code)
	}
	missing := other.call("POST", "/api/dreamecho/v1/content-package-creation-read-queries", string(query), "")
	var result struct {
		Kind                   string
		ResultIsNoncommitProof bool
	}
	if missing.Code != 200 || json.Unmarshal(missing.Body.Bytes(), &result) != nil || result.Kind != "not_located" || result.ResultIsNoncommitProof {
		t.Fatalf("foreign key disclosed original: %d %s", missing.Code, missing.Body.String())
	}
	player := realHTTP(t, newScopedFixture(t, false, "player-only"))
	for _, response := range []*httptest.ResponseRecorder{player.call("POST", "/api/dreamecho/v1/content-packages", string(body), key), player.call("GET", "/api/dreamecho/v1/content-packages/"+saved.PackageID, "", ""), player.call("POST", "/api/dreamecho/v1/content-package-creation-read-queries", string(query), "")} {
		if response.Code != 403 {
			t.Fatalf("valid PLAYER was promoted or invalidated: %d %s", response.Code, response.Body.String())
		}
	}
}

type unknownContentCommit struct {
	inner ports.UnitOfWork
	key   string
	fired atomic.Bool
}

func (u *unknownContentCommit) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	inserted := false
	knowledge, err := u.inner.Within(ctx, scope, func(txctx context.Context) error {
		tx, _ := platform.Session(txctx)
		var before, after int
		if err := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_content.package_creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`, scope.TenantID, scope.PrincipalID, scope.Region, u.key).Scan(&before); err != nil {
			return err
		}
		if err := fn(txctx); err != nil {
			return err
		}
		if err := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_content.package_creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`, scope.TenantID, scope.PrincipalID, scope.Region, u.key).Scan(&after); err != nil {
			return err
		}
		inserted = after > before
		return nil
	})
	// Actual SQL and COMMIT completed. This fault removes only local knowledge;
	// it does not supply fake database rows or replay the business callback.
	if err == nil && knowledge == domain.Committed && inserted && u.fired.CompareAndSwap(false, true) {
		return domain.Reconciling, core.ErrReconciliationRequired
	}
	return knowledge, err
}
func TestContentHTTPUnknownCommitInspectsOriginalReceiptWithoutAnotherSnapshot(t *testing.T) {
	key := "dreamecho_unknown_content_key_01"
	h, service, body := realContentHTTPConfigured(t, "", func(c *core.PublicCoreConfig) { c.UnitOfWork = &unknownContentCommit{inner: c.UnitOfWork, key: key} })
	unknown := h.call("POST", "/api/dreamecho/v1/content-packages", string(body), key)
	var problem struct{ ErrorCode string }
	if unknown.Code != 503 || json.Unmarshal(unknown.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" {
		t.Fatalf("lost COMMIT became success/failure: %d %s", unknown.Code, unknown.Body.String())
	}
	decoded, _ := service.DecodeCreate(body)
	query, _ := json.Marshal(map[string]any{"idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	first := h.call("POST", "/api/dreamecho/v1/content-package-creation-read-queries", string(query), "")
	second := h.call("POST", "/api/dreamecho/v1/content-package-creation-read-queries", string(query), "")
	var located struct{ Kind string }
	if first.Code != 200 || second.Code != 200 || json.Unmarshal(first.Body.Bytes(), &located) != nil || located.Kind != "located" || first.Body.String() != second.Body.String() {
		t.Fatalf("original read recovery changed: %d/%d %s", first.Code, second.Code, first.Body.String())
	}
	h.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var snapshots, receipts int
		err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_content.private_draft_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.package_creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&snapshots, &receipts)
		if err == nil && (snapshots != 1 || receipts != 1) {
			t.Fatalf("unknown original was recomputed: %d/%d", snapshots, receipts)
		}
		return err
	})
}

func TestContentHTTPAuthorCreatesReadsAndRecoversExactPrivateSnapshot(t *testing.T) {
	h, service, body := realContentHTTP(t)
	key := "dreamecho_snapshot_original_key_01"
	created := h.call(http.MethodPost, "/api/dreamecho/v1/content-packages", string(body), key)
	if created.Code != 201 {
		t.Fatalf("AUTHOR snapshot create: %d %s", created.Code, created.Body.String())
	}
	var first map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if first["status"] != "draft" || first["revision"] != float64(1) || created.Header().Get("ETag") != first["etag"] {
		t.Fatalf("create changed metadata: %s", created.Body.String())
	}
	packageID := first["packageId"].(string)
	loaded := h.call(http.MethodGet, "/api/dreamecho/v1/content-packages/"+packageID, "", "")
	var snapshot struct {
		Availability, Locale string
		Package              map[string]any
	}
	if loaded.Code != 200 || json.Unmarshal(loaded.Body.Bytes(), &snapshot) != nil || snapshot.Availability != "available" || snapshot.Locale != "en" || snapshot.Package["contentHash"] != first["contentHash"] {
		t.Fatalf("exact draft read: %d %s", loaded.Code, loaded.Body.String())
	}
	decoded, err := service.DecodeCreate(body)
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(map[string]any{"idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	recovered := h.call(http.MethodPost, "/api/dreamecho/v1/content-package-creation-read-queries", string(query), "")
	var located struct {
		Kind     string
		Receipt  struct{ OperationID, OperationType, IdempotencyKey, RequestFingerprint string }
		Snapshot struct {
			Availability string
			Package      map[string]any
		}
	}
	if recovered.Code != 200 || json.Unmarshal(recovered.Body.Bytes(), &located) != nil || located.Kind != "located" || located.Receipt.OperationType != "package.create" || located.Receipt.IdempotencyKey != key || located.Receipt.RequestFingerprint != decoded.RequestFingerprint || located.Snapshot.Package["packageId"] != packageID {
		t.Fatalf("original draft recovery: %d %s", recovered.Code, recovered.Body.String())
	}
	replayed := h.call(http.MethodPost, "/api/dreamecho/v1/content-packages", string(body), key)
	if replayed.Code != 201 || replayed.Body.String() != created.Body.String() {
		t.Fatalf("same key allocated a different snapshot: %d %s", replayed.Code, replayed.Body.String())
	}
	h.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var snapshots, receipts, dispatches, turns int
		err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_content.private_draft_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.package_creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_interaction.turns WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&snapshots, &receipts, &dispatches, &turns)
		if err == nil && (snapshots != 1 || receipts != 1 || dispatches != 0 || turns != 0) {
			t.Fatalf("content snapshot fabricated game activity: %d/%d/%d/%d", snapshots, receipts, dispatches, turns)
		}
		return err
	})
}
