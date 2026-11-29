package facade

import (
	"context"
	"encoding/json"
	"time"

	asset "dreamecho.local/core/internal/asset/application/facade"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type ImageVideoCreatorSelector struct {
	Editor json.RawMessage       `json:"editor"`
	Target asset.AuthoringTarget `json:"target"`
	Slot   string                `json:"slot"`
	Locale string                `json:"locale"`
}
type ImageVideoExistingSource struct {
	Coordinator    *Service
	Sources        *content.GenerationSourceService
	Projections    *content.AuthorEditorProjectionService
	CreatorTargets func(context.Context, identity.Subject, asset.AuthoringTarget) error
	Validator      CanonicalValidator
}

func (s *ImageVideoExistingSource) Locate(ctx context.Context, sub identity.Subject, role string, q domain.ImageVideoSourceSelector) (Scope, error) {
	if s == nil || s.Coordinator == nil || s.Validator == nil || domain.ValidateImageVideoSelector(q, role) != nil {
		return Scope{}, domain.ErrImageVideoInvalid
	}
	if role == "AUTHOR" {
		return ownerScope(sub), nil
	}
	return (&PlayerMediaCommittedSource{Coordinator: s.Coordinator, Validator: s.Validator}).Locate(ctx, sub, q.World.SourceRunID)
}
func imageVideoCreatorProjection(q ImageVideoCreatorSelector) (content.AuthorEditorProjectionRequest, error) {
	var editor struct {
		Kind, CharacterAssetID, PackageID, ContentHash string
		Revision                                       uint64
	}
	if json.Unmarshal(q.Editor, &editor) != nil {
		return content.AuthorEditorProjectionRequest{}, domain.ErrImageVideoInvalid
	}
	p := content.AuthorEditorProjectionRequest{EditorKind: editor.Kind, CharacterAssetID: editor.CharacterAssetID, PackageID: editor.PackageID, Revision: editor.Revision, ContentHash: editor.ContentHash}
	switch editor.Kind {
	case "character_asset":
		if q.Target.Kind != "character" || q.Target.ID != editor.CharacterAssetID || (q.Slot != "portrait" && q.Slot != "motion") {
			return p, domain.ErrImageVideoInvalid
		}
		p.ProjectionKind = "character_public_v1"
	case "world_draft":
		if q.Target.Kind != "world" || q.Target.ID != editor.PackageID || q.Target.SceneID == "" || (q.Slot != "background" && q.Slot != "motion") {
			return p, domain.ErrImageVideoInvalid
		}
		p.ProjectionKind = "world_synopsis_v1"
	default:
		return p, domain.ErrImageVideoInvalid
	}
	if q.Target.Revision != editor.Revision || q.Target.ContentHash != editor.ContentHash {
		return p, domain.ErrImageVideoConflict
	}
	return p, nil
}
func (s *ImageVideoExistingSource) creator(ctx context.Context, sub identity.Subject, q domain.ImageVideoSourceSelector, lock content.GenerationGovernanceLock) (ImageVideoCreatorSelector, content.GenerationSourceActor, content.GenerationGovernance, content.AuthorEditorProjection, error) {
	var creator ImageVideoCreatorSelector
	var a content.GenerationSourceActor
	var g content.GenerationGovernance
	var baseline content.AuthorEditorProjection
	if s == nil || s.Sources == nil || s.Projections == nil || s.CreatorTargets == nil || s.Validator == nil || s.Validator.Validate("#/$defs/ImageVideoCreatorSelectorV2", q.Creator) != nil || json.Unmarshal(q.Creator, &creator) != nil {
		return creator, a, g, baseline, domain.ErrImageVideoUnavailable
	}
	projection, e := imageVideoCreatorProjection(creator)
	if e != nil {
		return creator, a, g, baseline, e
	}
	a = content.GenerationSourceActor{Scope: content.Scope{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region}, Purpose: "input_intake", SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, SubjectExpiresAt: sub.ExpiresAt.UTC().Format(time.RFC3339Nano)}
	g, e = s.Sources.LockGovernance(ctx, a, lock)
	if e != nil {
		return creator, a, g, baseline, e
	}
	if e := s.CreatorTargets(ctx, sub, creator.Target); e != nil {
		return creator, a, g, baseline, e
	}
	baseline, e = s.Projections.Read(ctx, a, projection)
	if e != nil || baseline.CurrentGovernanceEpoch != g.Revision {
		if e == nil {
			e = domain.ErrImageVideoConflict
		}
		return creator, a, g, baseline, e
	}
	return creator, a, g, baseline, nil
}
func (s *ImageVideoExistingSource) QuoteCurrent(ctx context.Context, sub identity.Subject, scope Scope, q domain.ImageVideoQuoteRequest) (domain.ImageVideoSource, error) {
	var out domain.ImageVideoSource
	if s == nil || s.Coordinator == nil || s.Validator == nil {
		return out, domain.ErrImageVideoUnavailable
	}
	if scope != ownerScope(sub) && q.Source.Kind == "author_creator" {
		return out, domain.ErrImageVideoInvalid
	}
	if q.Source.Kind == "world_committed" {
		if domain.ValidateImageVideoSelector(q.Source, "PLAYER") != nil {
			return out, domain.ErrImageVideoInvalid
		}
		v, e := (&PlayerMediaCommittedSource{Coordinator: s.Coordinator, Validator: s.Validator}).Current(ctx, scope, *q.Source.World)
		if e != nil {
			return out, e
		}
		dependency, e := playerMediaWorldDependency(v)
		if e != nil {
			return out, e
		}
		basis := mustPolicyJSON(map[string]any{"kind": "current_world_visual_source_v2", "worldDelivery": json.RawMessage(dependency.WorldSource), "sourceManifest": json.RawMessage(v.SourceManifest), "outputAudience": json.RawMessage(v.Audience)})
		sourceHash, e := imageVideoJSONHash(basis)
		if e != nil {
			return out, e
		}
		rightsHash, e := imageVideoObjectHash(map[string]any{"kind": "current_world_derivation_rights_v2", "source": json.RawMessage(v.DeliverySource), "sourceManifest": json.RawMessage(v.SourceManifest), "audience": json.RawMessage(v.Audience)})
		if e != nil {
			return out, e
		}
		return domain.ImageVideoSource{Kind: "world_committed", Locale: v.Locale, Scope: scope, Selector: q.Source, InputHash: v.InputHash, InputCanonicalBytes: uint64(len(v.InputJSON)), SourceHash: sourceHash, SourceManifest: v.SourceManifest, WorldDelivery: dependency.WorldSource, OutputAudience: v.Audience, OutputRightsHash: rightsHash, CreatorLease: nil, ValidUntil: mediaLeaseLimit(s.Coordinator.config.Now(), sub.ExpiresAt, v.ValidUntil), Prompt: v.Text, CanonicalInputJSON: v.InputJSON}, nil
	}
	creator, _, _, baseline, e := s.creator(ctx, sub, q.Source, content.GenerationReadLock)
	if e != nil {
		return out, e
	}
	if (q.Capability == "ugc_image" && creator.Slot == "motion") || (q.Capability == "ugc_video" && creator.Slot != "motion") {
		return out, domain.ErrImageVideoUnsupported
	}
	if !engineHash(q.InputHash) || q.InputCanonicalBytes < 1 || q.InputCanonicalBytes > 262144 {
		return out, domain.ErrImageVideoInvalid
	}
	owner, e := content.GenerationSourceScopeHash(content.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region})
	if e != nil {
		return out, e
	}
	projectionHash, e := imageVideoJSONHash(baseline.CanonicalFieldsJSON)
	if e != nil {
		return out, e
	}
	basis := mustPolicyJSON(map[string]any{"kind": "author_creator_baseline_v2", "ownerScopeHash": owner, "creator": creator, "source": baseline.Source, "projectionKind": baseline.ProjectionKind, "projectionHash": projectionHash, "certificateHash": baseline.CertificateHash})
	audience := mustPolicyJSON(map[string]any{"kind": "author_private", "ownerScopeHash": owner})
	sourceHash, e := imageVideoJSONHash(basis)
	if e != nil {
		return out, e
	}
	rightsHash, e := imageVideoObjectHash(map[string]any{"kind": "account_creator_derivation_rights_v2", "ownerScopeHash": owner, "baselineSource": baseline.Source, "baselineCertificateHash": baseline.CertificateHash})
	if e != nil {
		return out, e
	}
	return domain.ImageVideoSource{Kind: "author_creator", Locale: creator.Locale, Scope: scope, Selector: q.Source, InputHash: q.InputHash, InputCanonicalBytes: q.InputCanonicalBytes, SourceHash: sourceHash, SourceManifest: basis, OutputAudience: audience, OutputRightsHash: rightsHash, CreatorLease: basis, ValidUntil: sub.ExpiresAt}, nil
}

// The actual input and full direct source set are governed before financial
// admission. This method participates in the caller's UOW, never commits it.
func (s *ImageVideoExistingSource) CaptureAuthorInput(ctx context.Context, sub identity.Subject, selector domain.ImageVideoSourceSelector, input json.RawMessage, operation, sourceID string) (domain.ImageVideoSource, commerce.PerformanceContentWitness, error) {
	var out domain.ImageVideoSource
	var witness commerce.PerformanceContentWitness
	creator, a, g, baseline, e := s.creator(ctx, sub, selector, content.GenerationWriteLock)
	if e != nil {
		return out, witness, e
	}
	if s.Validator.Validate("#/$defs/PerformanceAuthorInstructionInputV1", input) != nil {
		return out, witness, domain.ErrImageVideoInvalid
	}
	canonicalInput, e := canonical(input)
	if e != nil {
		return out, witness, e
	}
	var value commerce.PerformanceAuthorInstructionInput
	if json.Unmarshal(canonicalInput, &value) != nil {
		return out, witness, domain.ErrImageVideoInvalid
	}
	deps := []content.GenerationDependencyReference{baseline.Source}
	references := []any{}
	for _, r := range value.ReferenceSources {
		ref := content.GenerationSourceReference{OwnerScopeHash: r.OwnerScopeHash, SourceID: r.SourceID, SourceRevision: r.SourceRevision, ContentHash: r.ContentHash}
		actual, e := s.Sources.Read(ctx, a, ref)
		if e != nil {
			return out, witness, e
		}
		if actual.ResolvedState != content.GenerationAvailable || actual.CurrentGovernanceEpoch != g.Revision || len(actual.CanonicalBody) < 1 {
			return out, witness, domain.ErrImageVideoUnavailable
		}
		deps = append(deps, content.GenerationDependencyReference{Kind: "generation_source", Source: &ref})
		references = append(references, map[string]any{"source": actual.Metadata.Reference, "kind": actual.Metadata.Kind, "body": json.RawMessage(actual.CanonicalBody)})
	}
	prompt, e := canonical(mustPolicyJSON(map[string]any{"kind": "author_visual_context_v2", "input": json.RawMessage(canonicalInput), "baseline": json.RawMessage(baseline.CanonicalFieldsJSON), "references": references, "target": creator.Target, "slot": creator.Slot, "locale": creator.Locale}))
	if e != nil || len(prompt) > 65536 {
		return out, witness, domain.ErrImageVideoUnsupported
	}
	prepared, e := s.Sources.PrepareSource(a, sourceID, operation, content.GenerationInput, canonicalInput, deps, g.Revision)
	if e != nil {
		return out, witness, e
	}
	record, e := s.Sources.Write(ctx, a, prepared)
	if e != nil {
		return out, witness, e
	}
	witness, e = authorGenerationContentWitness(record)
	if e != nil {
		return out, witness, e
	}
	if len(record.CanonicalClosureJSON) < 2 || len(record.CanonicalClosureJSON) > 262144 {
		return out, witness, domain.ErrImageVideoUnsupported
	}
	closure, e := visualClosureWire(record)
	if e != nil {
		return out, witness, e
	}
	owner := record.Metadata.Reference.OwnerScopeHash
	audience := mustPolicyJSON(map[string]any{"kind": "author_private", "ownerScopeHash": owner})
	manifest := mustPolicyJSON(map[string]any{"kind": "author_generation_dag_v2", "input": record.Metadata.Reference, "dependencies": record.Dependencies, "closure": closure, "dagHash": record.DAGHash, "certificateHash": record.CertificateHash, "ownerGovernanceEpoch": record.CurrentGovernanceEpoch})
	lease := mustPolicyJSON(map[string]any{"kind": "author_creator_lease_v2", "creator": creator, "baselineSource": baseline.Source, "baselineCertificateHash": baseline.CertificateHash, "input": record.Metadata.Reference, "ownerGovernanceEpoch": record.CurrentGovernanceEpoch})
	sourceHash, e := imageVideoJSONHash(manifest)
	if e != nil {
		return out, witness, e
	}
	rightsHash, e := imageVideoObjectHash(map[string]any{"kind": "account_creator_derivation_rights_v2", "ownerScopeHash": owner, "input": record.Metadata.Reference, "dagHash": record.DAGHash, "baselineSource": baseline.Source})
	if e != nil {
		return out, witness, e
	}
	out = domain.ImageVideoSource{Kind: "author_creator", Locale: creator.Locale, Scope: ownerScope(sub), Selector: selector, InputHash: record.Metadata.Reference.ContentHash, InputCanonicalBytes: record.Metadata.CanonicalBytes, SourceHash: sourceHash, SourceManifest: manifest, OutputAudience: audience, OutputRightsHash: rightsHash, GenerationInputSource: mustPolicyJSON(record.Metadata.Reference), CreatorLease: lease, ValidUntil: sub.ExpiresAt, Prompt: string(prompt), CanonicalInputJSON: canonicalInput}
	return out, witness, nil
}

func (s *ImageVideoExistingSource) CaptureWorldInput(ctx context.Context, sub identity.Subject, current domain.ImageVideoSource, operation, sourceID string) (domain.ImageVideoSource, commerce.PerformanceContentWitness, error) {
	var witness commerce.PerformanceContentWitness
	if s == nil || s.Sources == nil || s.Coordinator == nil || current.Kind != "world_committed" || domain.ValidateImageVideoSelector(current.Selector, "PLAYER") != nil {
		return current, witness, domain.ErrImageVideoInvalid
	}
	actual, e := (&PlayerMediaCommittedSource{Coordinator: s.Coordinator, Validator: s.Validator}).Current(ctx, current.Scope, *current.Selector.World)
	if e != nil {
		return current, witness, e
	}
	sameManifest, e := imageVideoJSONEqual(actual.SourceManifest, current.SourceManifest)
	if e != nil {
		return current, witness, e
	}
	if actual.InputHash != current.InputHash || !sameManifest {
		return current, witness, domain.ErrImageVideoConflict
	}
	a, e := playerMediaGenerationActor(sub, actual)
	if e != nil {
		return current, witness, e
	}
	g, e := s.Sources.LockGovernance(ctx, a, content.GenerationWriteLock)
	if e != nil {
		return current, witness, e
	}
	dependency, e := playerMediaWorldDependency(actual)
	if e != nil {
		return current, witness, e
	}
	prepared, e := s.Sources.PrepareSource(a, sourceID, operation, content.GenerationInput, actual.InputJSON, []content.GenerationDependencyReference{dependency}, g.Revision)
	if e != nil {
		return current, witness, e
	}
	record, e := s.Sources.Write(ctx, a, prepared)
	if e != nil {
		return current, witness, e
	}
	witness, e = authorGenerationContentWitness(record)
	if e != nil {
		return current, witness, e
	}
	if len(record.CanonicalClosureJSON) < 2 || len(record.CanonicalClosureJSON) > 262144 {
		return current, witness, domain.ErrImageVideoUnsupported
	}
	closure, e := visualClosureWire(record)
	if e != nil {
		return current, witness, e
	}
	current.GenerationInputSource = mustPolicyJSON(record.Metadata.Reference)
	current.CreatorLease = mustPolicyJSON(map[string]any{"kind": "committed_world_visual_lease_v2", "worldDelivery": json.RawMessage(dependency.WorldSource), "input": record.Metadata.Reference, "contentDagHash": record.DAGHash, "contentCertificateHash": record.CertificateHash, "contentClosure": closure})
	return current, witness, nil
}

// A worker never fabricates the original user's Subject/token. Its actual
// assigned lease/fence reads the admitted Content INPUT and complete parents.
func (s *ImageVideoExistingSource) WorkerCurrent(ctx context.Context, t domain.ImageVideoTask) (domain.ImageVideoSource, error) {
	var out domain.ImageVideoSource
	if s == nil || s.Sources == nil || s.Projections == nil || s.Coordinator == nil {
		return out, domain.ErrImageVideoUnavailable
	}
	w := &content.GenerationWorkerWitness{OperationID: t.Receipt.OperationID, ServiceLogin: t.AssignedServiceLogin, WorkerID: t.WorkerID, AssignmentID: t.AssignmentID, WriterID: t.WriterID, ControlVersion: t.ControlVersion, Fence: t.Fence, AuthorityGeneration: t.AuthorityGeneration, AuthorityEvidenceHash: t.WriterEvidenceHash}
	a := content.GenerationSourceActor{Scope: content.Scope{TenantID: t.Scope.TenantID, PrincipalID: t.Scope.PrincipalID, Region: t.Scope.Region}, Purpose: "worker_input", Worker: w}
	if t.Plan.RequiredRole == "PLAYER" {
		a.RequiredRole = "PLAYER"
		a.InstanceID = t.Scope.InstanceID
		a.BranchID = t.Scope.BranchID
	}
	g, e := s.Sources.LockGovernance(ctx, a, content.GenerationReadLock)
	if e != nil {
		return out, e
	}
	var ref content.GenerationSourceReference
	if json.Unmarshal(t.Source.GenerationInputSource, &ref) != nil || ref.Validate() != nil || ref.ContentHash != t.Source.InputHash {
		return out, domain.ErrImageVideoConflict
	}
	input, e := s.Sources.Read(ctx, a, ref)
	if e != nil {
		return out, e
	}
	if input.Metadata.Reference != ref || input.Metadata.OperationID != t.Receipt.OperationID || input.Metadata.Kind != content.GenerationInput || input.CurrentGovernanceEpoch != g.Revision {
		return out, domain.ErrImageVideoUnavailable
	}
	if input.ResolvedState == content.GenerationErased {
		return out, domain.ErrImageVideoSourceErased
	}
	if input.ResolvedState != content.GenerationAvailable || len(input.CanonicalBody) < 1 || len(input.CanonicalClosureJSON) < 2 || len(input.CanonicalClosureJSON) > 262144 {
		return out, domain.ErrImageVideoUnavailable
	}
	if t.Source.Kind == "world_committed" {
		if domain.ValidateImageVideoSelector(t.Source.Selector, "PLAYER") != nil {
			return out, domain.ErrImageVideoInvalid
		}
		current, e := (&PlayerMediaCommittedSource{Coordinator: s.Coordinator, Validator: s.Validator}).Current(ctx, t.Scope, *t.Source.Selector.World)
		if e != nil {
			return out, e
		}
		sameManifest, e := imageVideoJSONEqual(current.SourceManifest, t.Source.SourceManifest)
		if e != nil {
			return out, e
		}
		if current.InputHash != ref.ContentHash || !sameManifest {
			return out, domain.ErrImageVideoConflict
		}
		out = t.Source
		out.Prompt = current.Text
		out.CanonicalInputJSON = input.CanonicalBody
		out.ValidUntil = mediaLeaseLimit(s.Coordinator.config.Now(), current.ValidUntil, t.LeaseUntil, t.DeadlineAt)
		return out, nil
	}
	var lease struct {
		Kind                    string
		Creator                 ImageVideoCreatorSelector
		Input                   content.GenerationSourceReference
		BaselineCertificateHash string
	}
	if json.Unmarshal(t.Source.CreatorLease, &lease) != nil || lease.Kind != "author_creator_lease_v2" || lease.Input != ref {
		return out, domain.ErrImageVideoConflict
	}
	projection, e := imageVideoCreatorProjection(lease.Creator)
	if e != nil {
		return out, e
	}
	projection.OwnInput = &ref
	baseline, e := s.Projections.Read(ctx, a, projection)
	if e != nil || baseline.CurrentGovernanceEpoch != g.Revision {
		if e == nil {
			e = domain.ErrImageVideoConflict
		}
		return out, e
	}
	var originalManifest struct {
		Dependencies []content.GenerationDependencyReference
	}
	if json.Unmarshal(t.Source.SourceManifest, &originalManifest) != nil || !jsonEqual(mustPolicyJSON(originalManifest.Dependencies), mustPolicyJSON(input.Dependencies)) {
		return out, domain.ErrImageVideoConflict
	}
	var value commerce.PerformanceAuthorInstructionInput
	if json.Unmarshal(input.CanonicalBody, &value) != nil || s.Validator.Validate("#/$defs/PerformanceAuthorInstructionInputV1", input.CanonicalBody) != nil {
		return out, domain.ErrImageVideoConflict
	}
	references := []any{}
	referenceActor := a
	referenceActor.Purpose = "worker_reference"
	for _, r := range value.ReferenceSources {
		actual, e := s.Sources.Read(ctx, referenceActor, content.GenerationSourceReference{OwnerScopeHash: r.OwnerScopeHash, SourceID: r.SourceID, SourceRevision: r.SourceRevision, ContentHash: r.ContentHash})
		if e != nil {
			return out, e
		}
		if actual.ResolvedState != content.GenerationAvailable || actual.CurrentGovernanceEpoch != g.Revision || len(actual.CanonicalBody) < 1 {
			return out, domain.ErrImageVideoUnavailable
		}
		references = append(references, map[string]any{"source": actual.Metadata.Reference, "kind": actual.Metadata.Kind, "body": json.RawMessage(actual.CanonicalBody)})
	}
	prompt, e := canonical(mustPolicyJSON(map[string]any{"kind": "author_visual_context_v2", "input": json.RawMessage(input.CanonicalBody), "baseline": json.RawMessage(baseline.CanonicalFieldsJSON), "references": references, "target": lease.Creator.Target, "slot": lease.Creator.Slot, "locale": lease.Creator.Locale}))
	if e != nil || len(prompt) > 65536 {
		return out, domain.ErrImageVideoUnsupported
	}
	out = t.Source
	out.Prompt = string(prompt)
	out.CanonicalInputJSON = input.CanonicalBody
	out.ValidUntil = mediaLeaseLimit(s.Coordinator.config.Now(), t.LeaseUntil, t.DeadlineAt)
	closure, e := visualClosureWire(input)
	if e != nil {
		return out, e
	}
	out.SourceManifest = mustPolicyJSON(map[string]any{"kind": "author_generation_dag_v2", "input": input.Metadata.Reference, "dependencies": input.Dependencies, "closure": closure, "dagHash": input.DAGHash, "certificateHash": input.CertificateHash, "ownerGovernanceEpoch": input.CurrentGovernanceEpoch})
	return out, nil
}
