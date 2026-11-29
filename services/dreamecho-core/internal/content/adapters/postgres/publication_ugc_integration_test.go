//go:build integration

package postgres_test

import (
	"context"
	"dreamecho.local/core/internal/content/adapters/definition"
	adapter "dreamecho.local/core/internal/content/adapters/postgres"
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func publicationUGCFixture(t *testing.T) (*draftFixture, *content.PublicationUGCService, domain.PublicationUGCTarget) {
	f := newDraftFixture(t)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls(tenant_id,principal_id,region,session_epoch,authorization_version,active)VALUES($1,$2,$3,0,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'AUTHOR',1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "publication-author"), time.Now().Add(time.Hour))
		return e
	})
	characters := characterService(f)
	var saved content.CharacterWrite
	f.tx(func(ctx context.Context) error {
		var e error
		saved, e = characters.Create(ctx, f.scope, characterCommand(f, "publication_ugc"))
		return e
	})
	m := saved.Receipt.Metadata
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	validator, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	return f, content.NewPublicationUGCService(adapter.NewStore(), f.service, characters, definition.NewDecoder(validator), publicationhash.Hasher{}), domain.PublicationUGCTarget{Kind: "character", TargetID: m.CharacterAssetID, Revision: m.Revision, ContentHash: m.ContentHash, ETag: m.ETag}
}
func TestPublicationUGCUnconfiguredPolicyCannotConvertSavedDraftIntoRelease(t *testing.T) {
	f, svc, target := publicationUGCFixture(t)
	var binding domain.PublicationUGCBinding
	f.tx(func(ctx context.Context) error {
		r, e := svc.Readiness(ctx, f.scope, target)
		if e != nil {
			return e
		}
		if r["canSubmit"] != false || r["grantsWorldEntry"] != false {
			t.Fatal("unconfigured policy admitted publication", r)
		}
		binding = r["binding"].(domain.PublicationUGCBinding)
		if r["validation"].(domain.PublicationUGCValidation).Status != "NOT_RUN" {
			t.Fatal("draft fabricated a passing playtest")
		}
		return nil
	})
	request := domain.SubmitPublicationUGCReviewRequest{SchemaVersion: "1", Target: target, ExpectedBindingHash: binding.BindingHash, Visibility: "public", RightsDeclaration: "i_have_reviewed_and_hold_publication_rights"}
	raw, _ := json.Marshal(request)
	namespace := "character:" + target.TargetID + ":1"
	fp, _ := domain.PublicationUGCFingerprint("publication_ugc.submit", namespace, raw, publicationhash.Hasher{})
	k, e := f.within(context.Background(), func(ctx context.Context) error {
		_, e := svc.Write(ctx, f.scope, domain.PublicationUGCCommand{OperationID: f.id("operation", "submit"), OperationType: "publication_ugc.submit", TargetID: namespace, IdempotencyKey: "publication_not_configured_01", RequestFingerprint: fp, Actor: domain.PublicationUGCActor{AuthorizationVersion: 1, SubjectExpiresAt: time.Now().Add(time.Minute)}, RequestJSON: raw, SubmissionID: f.id("submission", "one")})
		return e
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, content.ErrPublicationUGCUnavailable) {
		t.Fatal("unconfigured release was not blocked", k, e)
	}
}
func TestPublicationUGCOrdinaryCoreCannotUploadPassingValidationEvidence(t *testing.T) {
	f, svc, target := publicationUGCFixture(t)
	var prepared domain.PreparedPublicationUGC
	f.tx(func(ctx context.Context) error {
		var e error
		prepared, e = svc.Prepare(ctx, f.scope, target)
		return e
	})
	// No configured independent validation execution login. Supplying hashes or
	// claiming PASS is not a report producer, even under a current AUTHOR session.
	payload, _ := json.Marshal(map[string]any{"reportId": f.id("playtest", "forged"), "binding": prepared.Binding, "checks": []any{}, "startedAt": time.Now().Add(-time.Second), "finishedAt": time.Now(), "validUntil": time.Now().Add(time.Minute), "executionIdentity": "forged_browser_pass", "executionReceiptHash": prepared.Binding.BindingHash})
	k, e := f.within(context.Background(), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `SELECT dreamecho_content.register_publication_ugc_validation($1,$2,$3,$4::jsonb)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, string(payload))
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("ordinary Core supplied publication PASS", k, e)
	}
}
