//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	adapter "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	operationsDB "dreamecho.local/core/internal/operations/adapters/postgres"
	operationsDomain "dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

func authorProjectionFixture(t *testing.T) (*draftFixture, *content.AuthorEditorProjectionService, content.GenerationSourceActor) {
	t.Helper()
	f := newDraftFixture(t)
	f.tx(func(ctx context.Context) error {
		attachment, e := operationsDB.PrimaryAttachment(ctx)
		if e != nil {
			return e
		}
		w, e := operationsDB.NewAttachedPrimaryWitness(attachment, 1, true)
		if e != nil {
			return e
		}
		return w.InitializeDevelopmentAuthority(ctx, operationsDomain.Scope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}, time.Now().UTC().Add(time.Hour))
	})
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,0,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'AUTHOR',1,clock_timestamp()+interval '1 hour')`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "projection"))
		return e
	})
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	// Compilation first goes RED until the actual independent projection port is implemented.
	s := content.NewAuthorEditorProjectionService(adapter.NewGenerationStore(), v)
	actor := content.GenerationSourceActor{Scope: f.scope, Purpose: "input_intake", AuthorizationVersion: 1, SubjectExpiresAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)}
	return f, s, actor
}
func TestAuthorEditorProjectionActualSavedCharacterExcludesEveryPrivateV3Field(t *testing.T) {
	f, s, a := authorProjectionFixture(t)
	svc := characterService(f)
	c := characterCommand(f, "projection_v3")
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CharacterAssetDefinitionV3.json"))
	if e != nil {
		t.Fatal(e)
	}
	c.RequestJSON = []byte(`{"definition":` + string(raw) + `}`)
	var saved content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; saved, e = svc.Create(ctx, f.scope, c); return e })
	m := saved.Receipt.Metadata
	q := content.AuthorEditorProjectionRequest{EditorKind: "character_asset", CharacterAssetID: m.CharacterAssetID, Revision: m.Revision, ContentHash: m.ContentHash, ProjectionKind: "character_public_v1"}
	f.tx(func(ctx context.Context) error {
		value, e := s.Read(ctx, a, q)
		if e != nil {
			return e
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(value.CanonicalFieldsJSON, &fields) != nil || len(fields) != 3 || fields["displayName"] == nil || fields["publicDescription"] == nil || fields["tags"] == nil {
			t.Fatal("projection leaked or lost fields", string(value.CanonicalFieldsJSON))
		}
		if value.Source.Kind != "character_revision" || value.Source.CharacterAssetID != m.CharacterAssetID || value.CurrentGovernanceEpoch != 0 {
			t.Fatal("invented baseline or seeded governance", value)
		}
		certificate, e := content.AuthorEditorProjectionCertificate(a.Scope, q, value)
		if e != nil || certificate != value.CertificateHash {
			t.Fatal("projection certificate", e)
		}
		return nil
	})
	var rows int
	if e = f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_content.generation_governance WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&rows); e != nil || rows != 0 {
		t.Fatal("read seeded governance", rows, e)
	}
	update := characterEdit(f, c, "projection_new_head", m.ETag, "New saved text")
	f.tx(func(ctx context.Context) error { _, e := svc.Update(ctx, f.scope, update); return e })
	k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := s.Read(ctx, a, q); return e })
	if k != platform.KnownNotCommitted || !errors.Is(e, domain.ErrGenerationSourceConflict) {
		t.Fatal("fresh preflight accepted stale saved head", k, e)
	}
}
func TestAuthorEditorProjectionActualWorldOnlyProjectsTitleSynopsis(t *testing.T) {
	f, s, a := authorProjectionFixture(t)
	c := f.command("projection_world", "en-US")
	saved := f.create(c)
	m := saved.Receipt.Metadata
	q := content.AuthorEditorProjectionRequest{EditorKind: "world_draft", PackageID: m.PackageID, Revision: m.Revision, ContentHash: m.ContentHash, ProjectionKind: "world_synopsis_v1"}
	f.tx(func(ctx context.Context) error {
		v, e := s.Read(ctx, a, q)
		if e != nil {
			return e
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(v.CanonicalFieldsJSON, &fields) != nil || len(fields) != 2 || fields["title"] == nil || fields["synopsis"] == nil {
			t.Fatal("world projection expanded body", string(v.CanonicalFieldsJSON))
		}
		if v.Source.DraftID == "" || v.Source.PackageID != m.PackageID || v.Source.ContentHash != m.ContentHash {
			t.Fatal("actual draft identity missing", v.Source)
		}
		return nil
	})
}
func TestAuthorEditorProjectionActualMissingBaselineNeverReturnsBody(t *testing.T) {
	f, s, a := authorProjectionFixture(t)
	svc := characterService(f)
	c := characterCommand(f, "projection_worker")
	var saved content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; saved, e = svc.Create(ctx, f.scope, c); return e })
	m := saved.Receipt.Metadata
	q := content.AuthorEditorProjectionRequest{EditorKind: "character_asset", CharacterAssetID: m.CharacterAssetID, Revision: m.Revision, ContentHash: m.ContentHash, ProjectionKind: "character_public_v1"}
	q.CharacterAssetID = f.id("characterasset", "not_owned")
	k, e := f.within(context.Background(), func(ctx context.Context) error {
		v, e := s.Read(ctx, a, q)
		if e == nil || len(v.CanonicalFieldsJSON) != 0 {
			t.Fatal("missing baseline became body authority")
		}
		return e
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, domain.ErrGenerationSourceNotFound) {
		t.Fatal(k, e)
	}
}
