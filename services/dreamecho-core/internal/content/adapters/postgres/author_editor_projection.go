package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
)

var _ ports.AuthorEditorProjectionStore = (*GenerationStore)(nil)

// ReadAuthorEditorProjection returns a fixed public field group. In particular,
// the worker never receives the rest of the character/world body or any body
// reached merely through erasure ancestry.
func (s *GenerationStore) ReadAuthorEditorProjection(ctx context.Context, a domain.GenerationSourceActor, q domain.AuthorEditorProjectionRequest) (domain.AuthorEditorProjection, error) {
	var out domain.AuthorEditorProjection
	if q.Validate(a) != nil {
		return out, domain.ErrGenerationSourceInvalid
	}
	governance, e := s.LockGenerationGovernance(ctx, a, domain.GenerationReadLock)
	if e != nil {
		return out, e
	}
	tx, _, e := generationExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	var admittedBaseline *domain.GenerationDependencyReference
	if a.Worker != nil {
		if q.OwnInput.OwnerScopeHash != governance.OwnerScopeHash {
			return out, domain.ErrGenerationSourceInvalid
		}
		workerJSON, err := json.Marshal(a.Worker)
		if err != nil {
			return out, err
		}
		if _, e = tx.Exec(ctx, `SELECT dreamecho_operations.require_author_editor_execution_claim($1,$2,$3,$4,$5::jsonb)`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, a.Worker.OperationID, string(workerJSON)); e != nil {
			return out, e
		}
		input, e := s.ReadGenerationSource(ctx, a, *q.OwnInput)
		if e != nil {
			return out, e
		}
		if input.Metadata.OperationID != a.Worker.OperationID || input.Metadata.Kind != domain.GenerationInput {
			return out, domain.ErrGenerationSourceUnavailable
		}
		if input.ResolvedState == domain.GenerationErased {
			return out, domain.ErrGenerationSourceErased
		}
		for _, dependency := range input.Dependencies {
			if dependency.Kind != "generation_source" {
				if admittedBaseline != nil {
					return out, domain.ErrGenerationSourceUnavailable
				}
				copy := dependency
				admittedBaseline = &copy
			}
		}
		if admittedBaseline == nil {
			return out, domain.ErrGenerationSourceUnavailable
		}
		var editorRaw string
		e = tx.QueryRow(ctx, `SELECT (admission_json::jsonb->'binding'->'task'->'purpose'->'editor')::text FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4 AND input_source_id=$5 AND input_source_revision=$6 AND input_hash=$7`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, a.Worker.OperationID, q.OwnInput.SourceID, q.OwnInput.SourceRevision, q.OwnInput.ContentHash).Scan(&editorRaw)
		if e != nil {
			return out, domain.ErrGenerationSourceUnavailable
		}
		var editor struct {
			Kind             string `json:"kind"`
			CharacterAssetID string `json:"characterAssetId"`
			PackageID        string `json:"packageId"`
			Revision         uint64 `json:"revision"`
			ContentHash      string `json:"contentHash"`
		}
		if json.Unmarshal([]byte(editorRaw), &editor) != nil || editor.Kind != q.EditorKind || editor.CharacterAssetID != q.CharacterAssetID || editor.PackageID != q.PackageID || editor.Revision != q.Revision || editor.ContentHash != q.ContentHash {
			return out, domain.ErrGenerationSourceInvalid
		}
	}
	var fields *string
	var actualHash string
	if q.EditorKind == "character_asset" {
		out.Source = domain.GenerationDependencyReference{Kind: "character_revision", CharacterAssetID: q.CharacterAssetID, Revision: q.Revision}
		if admittedBaseline != nil && (admittedBaseline.Kind != "character_revision" || admittedBaseline.CharacterAssetID != q.CharacterAssetID || admittedBaseline.Revision != q.Revision || admittedBaseline.ContentHash != q.ContentHash) {
			return out, domain.ErrGenerationSourceInvalid
		}
		e = tx.QueryRow(ctx, `SELECT r.content_hash,CASE WHEN b.body_state='ACTIVE' AND t.content_hash IS NULL AND dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'character_revision',r.character_asset_id,r.revision) IS NULL THEN jsonb_build_object('displayName',b.definition_json::jsonb->'displayName','publicDescription',b.definition_json::jsonb->'publicDescription','tags',b.definition_json::jsonb->'tags')::text ELSE NULL END FROM dreamecho_content.character_revisions r JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) LEFT JOIN dreamecho_content.character_suppressions t USING(tenant_id,principal_id,region,content_hash) WHERE r.tenant_id=$1 AND r.principal_id=$2 AND r.region=$3 AND r.character_asset_id=$4 AND r.revision=$5`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, q.CharacterAssetID, q.Revision).Scan(&actualHash, &fields)
		if e == nil && a.Worker == nil {
			var revision uint64
			var hash, status string
			e = tx.QueryRow(ctx, `SELECT r.revision,r.content_hash,r.status FROM dreamecho_content.character_heads h JOIN dreamecho_content.character_revisions r USING(tenant_id,principal_id,region,character_asset_id,revision,operation_id) WHERE h.tenant_id=$1 AND h.principal_id=$2 AND h.region=$3 AND h.character_asset_id=$4`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, q.CharacterAssetID).Scan(&revision, &hash, &status)
			if e == nil && (revision != q.Revision || hash != q.ContentHash || status != "active") {
				return out, domain.ErrGenerationSourceConflict
			}
		}
	} else {
		var draft string
		e = tx.QueryRow(ctx, `SELECT r.draft_id,r.content_hash,CASE WHEN b.body_state='ACTIVE' AND t.content_hash IS NULL AND z.package_id IS NULL AND dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'world_draft_revision',r.package_id,r.revision) IS NULL THEN jsonb_build_object('title',b.definition_json::jsonb->'title','synopsis',b.definition_json::jsonb->'synopsis')::text ELSE NULL END FROM dreamecho_content.draft_revisions r JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) LEFT JOIN dreamecho_content.draft_suppressions t USING(tenant_id,principal_id,region,content_hash) LEFT JOIN dreamecho_content.draft_revision_suppressions z ON z.tenant_id=r.tenant_id AND z.principal_id=r.principal_id AND z.region=r.region AND z.package_id=r.package_id AND z.revision=r.revision WHERE r.tenant_id=$1 AND r.principal_id=$2 AND r.region=$3 AND r.package_id=$4 AND r.revision=$5`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, q.PackageID, q.Revision).Scan(&draft, &actualHash, &fields)
		out.Source = domain.GenerationDependencyReference{Kind: "world_draft_revision", PackageID: q.PackageID, DraftID: draft, Revision: q.Revision}
		if e == nil && admittedBaseline != nil && (admittedBaseline.Kind != "world_draft_revision" || admittedBaseline.PackageID != q.PackageID || admittedBaseline.DraftID != draft || admittedBaseline.Revision != q.Revision || admittedBaseline.ContentHash != q.ContentHash) {
			return out, domain.ErrGenerationSourceInvalid
		}
		if e == nil && a.Worker == nil {
			var revision uint64
			e = tx.QueryRow(ctx, `SELECT head_revision FROM dreamecho_content.draft_heads WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, q.PackageID).Scan(&revision)
			if e == nil && revision != q.Revision {
				return out, domain.ErrGenerationSourceConflict
			}
		}
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.AuthorEditorProjection{}, domain.ErrGenerationSourceNotFound
	}
	if e != nil {
		return domain.AuthorEditorProjection{}, e
	}
	if actualHash != q.ContentHash {
		return domain.AuthorEditorProjection{}, domain.ErrGenerationSourceConflict
	}
	if fields == nil {
		return domain.AuthorEditorProjection{}, domain.ErrGenerationSourceErased
	}
	raw, e := jsoncanonicalizer.Transform([]byte(*fields))
	if e != nil || len(raw) > 131072 {
		return domain.AuthorEditorProjection{}, domain.ErrGenerationSourceUnavailable
	}
	out.Source.ContentHash = actualHash
	out.ProjectionKind = q.ProjectionKind
	out.CanonicalFieldsJSON = raw
	out.CurrentGovernanceEpoch = governance.Revision
	certificate, e := generationCanonical(map[string]any{"kind": "dreamecho.content.author_editor_projection.v1", "ownerScopeHash": governance.OwnerScopeHash, "request": q, "source": out.Source, "projectionKind": out.ProjectionKind, "projectionHash": generationRawHash(raw), "currentGovernanceEpoch": out.CurrentGovernanceEpoch})
	if e != nil {
		return domain.AuthorEditorProjection{}, e
	}
	out.CertificateHash = generationRawHash(certificate)
	return out, nil
}
