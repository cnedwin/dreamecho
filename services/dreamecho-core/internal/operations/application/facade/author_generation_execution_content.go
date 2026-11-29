package facade

import (
	"context"
	"encoding/json"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

type authorGenerationPreparedContent struct {
	Actor      content.GenerationSourceActor
	Governance content.GenerationGovernance
	Baseline   content.AuthorEditorProjection
	References []content.GenerationSourceRecord
	Source     content.GenerationSourceWrite
	Locale     string
}

func authorGenerationEditorProjection(raw []byte, capability string) (content.AuthorEditorProjectionRequest, string, error) {
	var p performanceQuotePurpose
	if json.Unmarshal(raw, &p) != nil || p.Kind != "account_generation" || p.Editor == nil || (capability != "ugc_text" && capability != "ugc_tags") {
		return content.AuthorEditorProjectionRequest{}, "", commerce.ErrPerformanceOperationUnavailable
	}
	e := p.Editor
	q := content.AuthorEditorProjectionRequest{EditorKind: e.Kind, CharacterAssetID: e.CharacterAssetID, PackageID: e.PackageID, Revision: e.Revision, ContentHash: e.ContentHash}
	switch e.Kind {
	case "character_asset":
		q.ProjectionKind = "character_public_v1"
	case "world_draft":
		if capability != "ugc_text" {
			return q, "", commerce.ErrPerformanceOperationUnavailable
		}
		q.ProjectionKind = "world_synopsis_v1"
	default:
		return q, "", commerce.ErrPerformanceOperationUnavailable
	}
	return q, p.Locale, nil
}
func authorGenerationContentWitness(r content.GenerationSourceRecord) (commerce.PerformanceContentWitness, error) {
	if r.ResolvedState == content.GenerationErased {
		return commerce.PerformanceContentWitness{}, content.ErrGenerationSourceErased
	}
	m := r.Metadata
	if r.ResolvedState != content.GenerationAvailable || m.BodyState != content.GenerationAvailable || len(r.CanonicalBody) == 0 || r.CurrentGovernanceEpoch == 0 || m.SourceEpoch == 0 || m.Reference.Validate() != nil || r.DAGHash == "" || r.CertificateHash == "" || m.DependencyManifestHash == "" {
		return commerce.PerformanceContentWitness{}, content.ErrGenerationSourceUnavailable
	}
	return commerce.PerformanceContentWitness{Source: commerce.PerformanceGenerationSourceReference{OwnerScopeHash: m.Reference.OwnerScopeHash, SourceID: m.Reference.SourceID, SourceRevision: m.Reference.SourceRevision, ContentHash: m.Reference.ContentHash}, Kind: m.Kind, OperationID: m.OperationID, CanonicalBytes: m.CanonicalBytes, SourceEpoch: m.SourceEpoch, OwnerFence: r.CurrentGovernanceEpoch, DAGHash: r.DAGHash, DependencyManifestHash: m.DependencyManifestHash, CertificateHash: r.CertificateHash}, nil
}

// All selected direct references and the saved baseline are resolved before
// any money/quota reservation. The retained exclusive governance prefix is also
// used by the subsequent INPUT write; a SHARED-to-EXCLUSIVE upgrade is avoided.
func prepareAuthorGenerationContent(ctx context.Context, subject identity.Subject, command commerce.CreateAuthoringPerformanceCommand, quote commerce.PerformanceQuoteRecord, sources *content.GenerationSourceService, projections *content.AuthorEditorProjectionService, operationID, sourceID string) (authorGenerationPreparedContent, error) {
	out := authorGenerationPreparedContent{}
	if sources == nil || projections == nil {
		return out, commerce.ErrPerformanceOperationUnavailable
	}
	task := quote.Command.Request.Task
	if task.InputHash != command.InputHash || task.InputCanonicalBytes != command.InputCanonicalBytes {
		return out, commerce.ErrPerformanceOperationConflict
	}
	query, locale, e := authorGenerationEditorProjection(task.Purpose, task.Selection.Capability)
	if e != nil {
		return out, e
	}
	a := content.GenerationSourceActor{Scope: content.Scope{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region}, Purpose: "input_intake", SessionEpoch: subject.SessionEpoch, AuthorizationVersion: subject.AuthorizationVersion, SubjectExpiresAt: subject.ExpiresAt.UTC().Format(time.RFC3339Nano)}
	g, e := sources.LockGovernance(ctx, a, content.GenerationWriteLock)
	if e != nil {
		return out, e
	}
	baseline, e := projections.Read(ctx, a, query)
	if e != nil {
		return out, e
	}
	if baseline.CurrentGovernanceEpoch != g.Revision {
		return out, content.ErrGenerationSourceConflict
	}
	refs := make([]content.GenerationSourceRecord, 0, len(command.Request.Input.ReferenceSources))
	deps := make([]content.GenerationDependencyReference, 0, len(command.Request.Input.ReferenceSources)+1)
	for _, ref := range command.Request.Input.ReferenceSources {
		actual := content.GenerationSourceReference{OwnerScopeHash: ref.OwnerScopeHash, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ContentHash: ref.ContentHash}
		record, e := sources.Read(ctx, a, actual)
		if e != nil {
			return out, e
		}
		if record.ResolvedState == content.GenerationErased {
			return out, content.ErrGenerationSourceErased
		}
		if record.ResolvedState != content.GenerationAvailable || record.CurrentGovernanceEpoch != g.Revision {
			return out, content.ErrGenerationSourceConflict
		}
		refs = append(refs, record)
		deps = append(deps, content.GenerationDependencyReference{Kind: "generation_source", Source: &actual})
	}
	deps = append(deps, baseline.Source)
	prepared, e := sources.PrepareSource(a, sourceID, operationID, content.GenerationInput, command.CanonicalInputJSON, deps, g.Revision)
	if e != nil {
		return out, e
	}
	return authorGenerationPreparedContent{Actor: a, Governance: g, Baseline: baseline, References: refs, Source: prepared, Locale: locale}, nil
}
