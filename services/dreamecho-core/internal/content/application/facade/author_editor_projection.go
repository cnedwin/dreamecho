package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"unicode/utf8"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type AuthorEditorProjectionRequest = domain.AuthorEditorProjectionRequest
type AuthorEditorProjection = domain.AuthorEditorProjection
type AuthorEditorProjectionService struct {
	store     ports.AuthorEditorProjectionStore
	validator ports.GenerationSourceValidator
}

func NewAuthorEditorProjectionService(store ports.AuthorEditorProjectionStore, validator ports.GenerationSourceValidator) *AuthorEditorProjectionService {
	return &AuthorEditorProjectionService{store: store, validator: validator}
}

// The certificate binds the full allowed projection and current governance;
// its hash is evidence, not a bearer credential or an execution authorization.
func AuthorEditorProjectionCertificate(scope Scope, q AuthorEditorProjectionRequest, v AuthorEditorProjection) (string, error) {
	owner, e := GenerationSourceScopeHash(scope)
	if e != nil {
		return "", e
	}
	raw, e := generationCanonicalValue(map[string]any{"kind": "dreamecho.content.author_editor_projection.v1", "ownerScopeHash": owner, "request": q, "source": v.Source, "projectionKind": v.ProjectionKind, "projectionHash": generationHash(v.CanonicalFieldsJSON), "currentGovernanceEpoch": v.CurrentGovernanceEpoch})
	if e != nil {
		return "", e
	}
	return generationHash(raw), nil
}
func (s *AuthorEditorProjectionService) fields(kind string, raw []byte) bool {
	if len(raw) == 0 || len(raw) > 131072 || !utf8.Valid(raw) {
		return false
	}
	canonical, e := generationCanonical(raw)
	if e != nil || !bytes.Equal(canonical, raw) {
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return false
	}
	if kind == "character_public_v1" {
		if len(fields) != 3 || s.validator.Validate("#/$defs/CharacterAssetDisplayName", fields["displayName"]) != nil || s.validator.Validate("#/$defs/CharacterAssetPublicDescription", fields["publicDescription"]) != nil {
			return false
		}
		var tags []json.RawMessage
		if json.Unmarshal(fields["tags"], &tags) != nil || tags == nil || len(tags) > 16 {
			return false
		}
		seen := map[string]bool{}
		for _, tag := range tags {
			if s.validator.Validate("#/$defs/CharacterAssetTag", tag) != nil {
				return false
			}
			var text string
			if json.Unmarshal(tag, &text) != nil || seen[text] {
				return false
			}
			seen[text] = true
		}
		return true
	}
	if kind != "world_synopsis_v1" || len(fields) != 2 {
		return false
	}
	for key, limit := range map[string]int{"title": 256, "synopsis": 8192} {
		var text string
		if json.Unmarshal(fields[key], &text) != nil || len(text) == 0 || utf8.RuneCountInString(text) > limit {
			return false
		}
	}
	return true
}
func (s *AuthorEditorProjectionService) Read(ctx context.Context, a GenerationSourceActor, q AuthorEditorProjectionRequest) (AuthorEditorProjection, error) {
	empty := AuthorEditorProjection{}
	if s == nil || s.store == nil || s.validator == nil {
		return empty, ErrGenerationSourceUnavailable
	}
	if q.Validate(a) != nil {
		return empty, ErrGenerationSourceInvalid
	}
	owner, e := GenerationSourceScopeHash(a.Scope)
	if e != nil || q.OwnInput != nil && q.OwnInput.OwnerScopeHash != owner {
		return empty, ErrGenerationSourceInvalid
	}
	if q.OwnInput != nil {
		ref := *q.OwnInput
		q.OwnInput = &ref
	}
	// A store receives its own pointer snapshots; it cannot retarget the request
	// against which the returned certificate is checked.
	storedQuery := q
	if q.OwnInput != nil {
		ref := *q.OwnInput
		storedQuery.OwnInput = &ref
	}
	storedActor := a
	if a.Worker != nil {
		worker := *a.Worker
		storedActor.Worker = &worker
	}
	v, e := s.store.ReadAuthorEditorProjection(ctx, storedActor, storedQuery)
	if e != nil {
		return empty, e
	}
	if v.ProjectionKind != q.ProjectionKind || v.CurrentGovernanceEpoch > domain.MaxRevision || a.Worker != nil && v.CurrentGovernanceEpoch == 0 || domain.ValidateGenerationDependencies([]GenerationDependencyReference{v.Source}) != nil || v.Source.Revision != q.Revision || v.Source.ContentHash != q.ContentHash {
		return empty, ErrGenerationSourceUnavailable
	}
	if q.EditorKind == "character_asset" {
		if v.Source.Kind != "character_revision" || v.Source.CharacterAssetID != q.CharacterAssetID {
			return empty, ErrGenerationSourceUnavailable
		}
	} else if v.Source.Kind != "world_draft_revision" || v.Source.PackageID != q.PackageID {
		return empty, ErrGenerationSourceUnavailable
	}
	if !s.fields(v.ProjectionKind, v.CanonicalFieldsJSON) {
		return empty, ErrGenerationSourceUnavailable
	}
	certificate, e := AuthorEditorProjectionCertificate(a.Scope, q, v)
	if e != nil || certificate != v.CertificateHash {
		return empty, ErrGenerationSourceUnavailable
	}
	v.CanonicalFieldsJSON = append([]byte{}, v.CanonicalFieldsJSON...)
	return v, nil
}
