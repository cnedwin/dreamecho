package facade

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"dreamecho.local/core/internal/content/domain"
)

// This is a facade-boundary fixture, not database or RLS verification.
type editorProjectionFixture struct {
	result AuthorEditorProjection
	err    error
	calls  int
}

func (s *editorProjectionFixture) ReadAuthorEditorProjection(_ context.Context, _ GenerationSourceActor, _ AuthorEditorProjectionRequest) (AuthorEditorProjection, error) {
	s.calls++
	return s.result, s.err
}
func projectionFixture(t *testing.T) (*AuthorEditorProjectionService, *editorProjectionFixture, GenerationSourceActor, AuthorEditorProjectionRequest) {
	t.Helper()
	a := generationSourceAuthor()
	q := AuthorEditorProjectionRequest{EditorKind: "character_asset", CharacterAssetID: generationSourceBaseline().CharacterAssetID, Revision: 1, ContentHash: generationSourceBaseline().ContentHash, ProjectionKind: "character_public_v1"}
	f := &editorProjectionFixture{result: AuthorEditorProjection{Source: generationSourceBaseline(), ProjectionKind: q.ProjectionKind, CanonicalFieldsJSON: []byte(`{"displayName":"Mira","publicDescription":"A guide. é / é","tags":["night"]}`)}}
	f.result.CertificateHash, _ = AuthorEditorProjectionCertificate(a.Scope, q, f.result)
	s := NewAuthorEditorProjectionService(f, generationSourceCodec(t).validator)
	return s, f, a, q
}
func TestAuthorEditorProjectionPreservesExactAllowedFieldsAndCopies(t *testing.T) {
	s, f, a, q := projectionFixture(t)
	r, e := s.Read(context.Background(), a, q)
	if e != nil || !bytes.Equal(r.CanonicalFieldsJSON, f.result.CanonicalFieldsJSON) || r.CurrentGovernanceEpoch != 0 {
		t.Fatal("valid virtual-zero author projection rejected", e)
	}
	f.result.CanonicalFieldsJSON[0] = '['
	if r.CanonicalFieldsJSON[0] != '{' {
		t.Fatal("projection aliases storage buffer")
	}
}
func TestAuthorEditorProjectionRejectsUnrelatedBaselineAndExtraFields(t *testing.T) {
	for _, kind := range []string{"other_character", "different_hash", "extra_private_fields", "noncanonical", "forged_certificate", "wrong_kind", "nil_tags"} {
		t.Run(kind, func(t *testing.T) {
			s, f, a, q := projectionFixture(t)
			switch kind {
			case "other_character":
				f.result.Source.CharacterAssetID = "de_characterasset_" + strings.Repeat("1", 26)
			case "different_hash":
				f.result.Source.ContentHash = "sha256:" + strings.Repeat("b", 64)
			case "extra_private_fields":
				f.result.CanonicalFieldsJSON = []byte(`{"displayName":"Mira","hiddenPrompt":"secret","publicDescription":"Guide","tags":[]}`)
			case "noncanonical":
				f.result.CanonicalFieldsJSON = []byte(`{ "displayName":"Mira","publicDescription":"Guide","tags":[]}`)
			case "wrong_kind":
				f.result.ProjectionKind = "world_synopsis_v1"
			case "nil_tags":
				f.result.CanonicalFieldsJSON = []byte(`{"displayName":"Mira","publicDescription":"Guide","tags":null}`)
			}
			f.result.CertificateHash, _ = AuthorEditorProjectionCertificate(a.Scope, q, f.result)
			if kind == "forged_certificate" {
				f.result.CertificateHash = "sha256:" + strings.Repeat("a", 64)
			}
			if _, e := s.Read(context.Background(), a, q); !errors.Is(e, ErrGenerationSourceUnavailable) {
				t.Fatal("unbound or overbroad projection accepted", e)
			}
		})
	}
}
func TestAuthorEditorProjectionWorkerRequiresExactOwnInputAndPositiveGovernance(t *testing.T) {
	s, f, a, q := projectionFixture(t)
	a.Purpose = "worker_input"
	a.AuthorizationVersion = 0
	a.SubjectExpiresAt = ""
	a.Worker = &GenerationWorkerWitness{OperationID: "de_perfop_" + strings.Repeat("0", 26), ServiceLogin: "dreamecho_exec_test", WorkerID: "de_worker_" + strings.Repeat("0", 26), AssignmentID: "de_assignment_" + strings.Repeat("0", 26), WriterID: "de_writer_" + strings.Repeat("0", 26), Fence: 1, ControlVersion: 1, AuthorityGeneration: 1, AuthorityEvidenceHash: "sha256:" + strings.Repeat("d", 64)}
	if _, e := s.Read(context.Background(), a, q); !errors.Is(e, ErrGenerationSourceInvalid) || f.calls != 0 {
		t.Fatal("worker missing exact input reached storage", e)
	}
	owner, _ := GenerationSourceScopeHash(a.Scope)
	q.OwnInput = &GenerationSourceReference{OwnerScopeHash: owner, SourceID: "de_gensource_" + strings.Repeat("0", 26), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("e", 64)}
	f.result.CertificateHash, _ = AuthorEditorProjectionCertificate(a.Scope, q, f.result)
	if _, e := s.Read(context.Background(), a, q); !errors.Is(e, ErrGenerationSourceUnavailable) {
		t.Fatal("persisted input accepted virtual-zero governance", e)
	}
	f.result.CurrentGovernanceEpoch = 1
	f.result.CertificateHash, _ = AuthorEditorProjectionCertificate(a.Scope, q, f.result)
	if _, e := s.Read(context.Background(), a, q); e != nil {
		t.Fatal("exact worker projection rejected", e)
	}
	q.OwnInput.OwnerScopeHash = "sha256:" + strings.Repeat("f", 64)
	before := f.calls
	if _, e := s.Read(context.Background(), a, q); !errors.Is(e, ErrGenerationSourceInvalid) || f.calls != before {
		t.Fatal("cross-owner input reached storage", e)
	}
}
func TestAuthorEditorProjectionWorldIncludesActualResolvedDraft(t *testing.T) {
	s, f, a, q := projectionFixture(t)
	q.EditorKind = "world_draft"
	q.CharacterAssetID = ""
	q.PackageID = "de_package_" + strings.Repeat("0", 26)
	q.ProjectionKind = "world_synopsis_v1"
	f.result.Source = GenerationDependencyReference{Kind: "world_draft_revision", PackageID: q.PackageID, DraftID: "de_draft_" + strings.Repeat("1", 26), Revision: q.Revision, ContentHash: q.ContentHash}
	f.result.ProjectionKind = q.ProjectionKind
	f.result.CanonicalFieldsJSON = []byte(`{"synopsis":"A night at the observatory.","title":"Harbor"}`)
	f.result.CertificateHash, _ = AuthorEditorProjectionCertificate(a.Scope, q, f.result)
	if _, e := s.Read(context.Background(), a, q); e != nil {
		t.Fatal("resolved saved world rejected", e)
	}
	f.result.Source.DraftID = ""
	f.result.CertificateHash, _ = AuthorEditorProjectionCertificate(a.Scope, q, f.result)
	if _, e := s.Read(context.Background(), a, q); !errors.Is(e, ErrGenerationSourceUnavailable) {
		t.Fatal("invented missing draft accepted", e)
	}
}
func TestAuthorEditorProjectionRejectsUnsupportedPurposeBeforeStorage(t *testing.T) {
	for _, purpose := range []string{"worker_reference", "worker_result", "author_result_read", "erase", "result_prepare"} {
		s, f, a, q := projectionFixture(t)
		a.Purpose = purpose
		if _, e := s.Read(context.Background(), a, q); !errors.Is(e, ErrGenerationSourceInvalid) || f.calls != 0 {
			t.Fatal("unrelated body permission became baseline right", purpose, e)
		}
	}
}
func TestAuthorEditorProjectionPropagatesErasureWithoutBody(t *testing.T) {
	s, f, a, q := projectionFixture(t)
	f.err = domain.ErrGenerationSourceErased
	r, e := s.Read(context.Background(), a, q)
	if !errors.Is(e, ErrGenerationSourceErased) || len(r.CanonicalFieldsJSON) != 0 {
		t.Fatal("erasure returned retained projection", e)
	}
}
