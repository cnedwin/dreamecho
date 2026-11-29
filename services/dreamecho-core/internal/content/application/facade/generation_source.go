package facade

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"unicode/utf8"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

type GenerationSourceActor = domain.GenerationSourceActor
type GenerationWorkerWitness = domain.GenerationWorkerWitness
type GenerationSourceReference = domain.GenerationSourceReference
type GenerationDependencyReference = domain.GenerationDependencyReference
type GenerationGovernance = domain.GenerationGovernance
type GenerationGovernanceLock = domain.GenerationGovernanceLock
type GenerationSourceMetadata = domain.GenerationSourceMetadata
type GenerationSourceRecord = domain.GenerationSourceRecord
type GenerationSourceWrite = domain.GenerationSourceWrite
type GenerationSourceErase = domain.GenerationSourceErase

const (
	GenerationInput     = domain.GenerationInput
	GenerationResult    = domain.GenerationResult
	GenerationAvailable = domain.GenerationAvailable
	GenerationErased    = domain.GenerationErased
	GenerationReadLock  = domain.GenerationReadLock
	GenerationWriteLock = domain.GenerationWriteLock
)

var (
	ErrGenerationSourceInvalid     = domain.ErrGenerationSourceInvalid
	ErrGenerationSourceUnavailable = domain.ErrGenerationSourceUnavailable
	ErrGenerationSourceErased      = domain.ErrGenerationSourceErased
	ErrGenerationSourceConflict    = domain.ErrGenerationSourceConflict
	ErrGenerationSourceNotFound    = domain.ErrGenerationSourceNotFound
)

// GenerationSourceService owns content bytes and lineage. Its caller owns the
// transaction; it neither commits money nor treats a source reference as access.
type GenerationSourceService struct {
	store     ports.GenerationSourceStore
	validator ports.GenerationSourceValidator
}

func NewGenerationSourceService(store ports.GenerationSourceStore, validator ports.GenerationSourceValidator) *GenerationSourceService {
	return &GenerationSourceService{store: store, validator: validator}
}

func generationHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}
func generationCanonical(raw []byte) ([]byte, error) {
	if !utf8.Valid(raw) || !json.Valid(raw) || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return nil, ErrGenerationSourceInvalid
	}
	canonical, e := jsoncanonicalizer.Transform(raw)
	if e != nil {
		return nil, ErrGenerationSourceInvalid
	}
	return canonical, nil
}
func generationCanonicalValue(value any) ([]byte, error) {
	raw, e := json.Marshal(value)
	if e != nil {
		return nil, ErrGenerationSourceInvalid
	}
	return generationCanonical(raw)
}
func GenerationSourceScopeHash(scope Scope) (string, error) {
	if scope.Validate() != nil || !utf8.ValidString(scope.Region) {
		return "", ErrGenerationSourceInvalid
	}
	for _, r := range scope.Region {
		if r < 0x20 || r == 0x7f {
			return "", ErrGenerationSourceInvalid
		}
	}
	raw, e := generationCanonicalValue(map[string]string{"tenantId": scope.TenantID, "principalId": scope.PrincipalID, "region": scope.Region})
	if e != nil {
		return "", e
	}
	return generationHash(raw), nil
}
func generationDependenciesCopy(values []GenerationDependencyReference) []GenerationDependencyReference {
	if values == nil {
		return nil
	}
	out := append([]GenerationDependencyReference{}, values...)
	for i := range out {
		out[i].WorldSource=append(json.RawMessage(nil),out[i].WorldSource...)
		if out[i].Source != nil {
			v := *out[i].Source
			out[i].Source = &v
		}
	}
	return out
}
func generationBodyRule(kind string) (string, int, int, bool) {
	switch kind {
	case GenerationInput:
		return "PerformanceAuthorInputV1", domain.MaxGenerationInputBytes, 278528, true
	case GenerationResult:
		return "PerformanceAuthorResultPayloadV1", domain.MaxGenerationResultBytes, 1052672, true
	}
	return "", 0, 0, false
}
func (s *GenerationSourceService) body(kind string, raw []byte) ([]byte, error) {
	name, limit, rawLimit, ok := generationBodyRule(kind)
	if s == nil || s.validator == nil {
		return nil, ErrGenerationSourceUnavailable
	}
	if !ok || len(raw) == 0 || len(raw) > rawLimit {
		return nil, ErrGenerationSourceInvalid
	}
	canonical, e := generationCanonical(raw)
	if e != nil || len(canonical) > limit {
		return nil, ErrGenerationSourceInvalid
	}
	if variant:=playerMediaGenerationBodySchema(canonical);variant!="" { name=variant }; if variant:=imageVideoGenerationBodySchema(canonical);variant!="" { name=variant }
	if s.validator.Validate("#/$defs/"+name, canonical) != nil {
		return nil, ErrGenerationSourceInvalid
	}
	return canonical, nil
}
func generationLineageMatchesBody(kind string, canonical []byte, dependencies []GenerationDependencyReference) bool {
	if kind == GenerationResult {
		return len(dependencies) == 1 && dependencies[0].Kind == "generation_source"
	}
	var input struct {
		ReferenceSources []GenerationSourceReference `json:"referenceSources"`
	}
	if json.Unmarshal(canonical, &input) != nil || input.ReferenceSources == nil {
		return false
	}
	references := map[GenerationSourceReference]bool{}
	for _, ref := range input.ReferenceSources {
		if references[ref] {
			return false
		}
		references[ref] = true
	}
	baselines := 0
	for _, dep := range dependencies {
		if dep.Kind == "generation_source" {
			if dep.Source == nil || !references[*dep.Source] {
				return false
			}
			delete(references, *dep.Source)
		} else {
			baselines++
		}
	}
	return len(references) == 0 && baselines == 1
}

// PrepareSource freezes exact, validated bytes before any asynchronous work or
// financial lock. It performs no storage access and grants no execution rights.
func (s *GenerationSourceService) PrepareSource(actor GenerationSourceActor, sourceID, operationID, kind string, raw []byte, dependencies []GenerationDependencyReference, expectedGovernanceEpoch uint64) (GenerationSourceWrite, error) {
	raw = append([]byte{}, raw...)
	dependencies = generationDependenciesCopy(dependencies)
	empty := GenerationSourceWrite{}
	if actor.Validate() != nil || !domain.TypedID(sourceID, "gensource") || !domain.TypedID(operationID, "perfop") || expectedGovernanceEpoch > domain.MaxRevision || domain.ValidateGenerationDependencies(dependencies) != nil {
		return empty, ErrGenerationSourceInvalid
	}
	if kind == GenerationInput {
		if actor.Purpose != "input_intake" {
			return empty, ErrGenerationSourceInvalid
		}
	} else if kind == GenerationResult {
		if actor.Purpose != "result_prepare" || actor.Worker == nil || actor.Worker.OperationID != operationID {
			return empty, ErrGenerationSourceInvalid
		}
	} else {
		return empty, ErrGenerationSourceInvalid
	}
	owner, e := GenerationSourceScopeHash(actor.Scope)
	if e != nil {
		return empty, e
	}
	for _, dep := range dependencies {
		if dep.Source != nil && dep.Source.OwnerScopeHash != owner {
			return empty, ErrGenerationSourceInvalid
		}
	}
	canonical, e := s.body(kind, raw)
	if e != nil {
		return empty, e
	}
	if !generationLineageMatchesBody(kind, canonical, dependencies) {
		return empty, ErrGenerationSourceInvalid
	}
	manifest, e := generationCanonicalValue(dependencies)
	if e != nil {
		return empty, e
	}
	return GenerationSourceWrite{SourceID: sourceID, OperationID: operationID, Kind: kind, CanonicalBody: canonical, ContentHash: generationHash(canonical), CanonicalBytes: uint64(len(canonical)), Dependencies: dependencies, DependencyManifestHash: generationHash(manifest), ExpectedGovernanceEpoch: expectedGovernanceEpoch}, nil
}
func (s *GenerationSourceService) ready(actor GenerationSourceActor) error {
	if s == nil || s.store == nil || s.validator == nil {
		return ErrGenerationSourceUnavailable
	}
	if actor.Validate() != nil {
		return ErrGenerationSourceInvalid
	}
	return nil
}
func (s *GenerationSourceService) LockGovernance(ctx context.Context, actor GenerationSourceActor, mode GenerationGovernanceLock) (GenerationGovernance, error) {
	if e := s.ready(actor); e != nil {
		return GenerationGovernance{}, e
	}
	if mode != GenerationReadLock && mode != GenerationWriteLock {
		return GenerationGovernance{}, ErrGenerationSourceInvalid
	}
	g, e := s.store.LockGenerationGovernance(ctx, actor, mode)
	if e != nil {
		return GenerationGovernance{}, e
	}
	owner, e := GenerationSourceScopeHash(actor.Scope)
	if e != nil || g.OwnerScopeHash != owner || g.Revision > domain.MaxRevision || g.EvaluatedAt.IsZero() {
		return GenerationGovernance{}, ErrGenerationSourceUnavailable
	}
	return g, nil
}
func (s *GenerationSourceService) validateRecord(actor GenerationSourceActor, r GenerationSourceRecord) error {
	owner, e := GenerationSourceScopeHash(actor.Scope)
	m := r.Metadata
	if e != nil || m.Reference.Validate() != nil || m.Reference.OwnerScopeHash != owner || !domain.TypedID(m.OperationID, "perfop") || m.SourceEpoch < 1 || m.SourceEpoch > domain.MaxRevision || m.OwnerGovernanceEpoch < 1 || m.OwnerGovernanceEpoch > domain.MaxRevision || m.CreatedAt.IsZero() || !domain.ValidHash(m.DependencyManifestHash) || domain.ValidateGenerationDependencies(r.Dependencies) != nil {
		return ErrGenerationSourceUnavailable
	}
	_, limit, _, ok := generationBodyRule(m.Kind)
	if !ok || m.CanonicalBytes < 1 || m.CanonicalBytes > uint64(limit) {
		return ErrGenerationSourceUnavailable
	}
	for _, dep := range r.Dependencies {
		if dep.Source != nil && dep.Source.OwnerScopeHash != owner {
			return ErrGenerationSourceUnavailable
		}
	}
	deps, e := generationCanonicalValue(r.Dependencies)
	if e != nil || generationHash(deps) != m.DependencyManifestHash {
		return ErrGenerationSourceUnavailable
	}
	if e = validateGenerationClosure(r); e != nil {
		return e
	}
	if m.BodyState != GenerationAvailable && m.BodyState != GenerationErased {
		return ErrGenerationSourceUnavailable
	}
	if (m.BodyState == GenerationErased) != (m.ErasedAt != nil) || m.ErasedAt != nil && m.ErasedAt.IsZero() {
		return ErrGenerationSourceUnavailable
	}
	if r.ResolvedState == GenerationErased {
		if len(r.CanonicalBody) != 0 {
			return ErrGenerationSourceUnavailable
		}
		return nil
	}
	if r.ResolvedState != GenerationAvailable || m.BodyState != GenerationAvailable {
		return ErrGenerationSourceUnavailable
	}
	canonical, e := s.body(m.Kind, r.CanonicalBody)
	if e != nil || !bytes.Equal(canonical, r.CanonicalBody) || uint64(len(canonical)) != m.CanonicalBytes || generationHash(canonical) != m.Reference.ContentHash || !generationLineageMatchesBody(m.Kind, canonical, r.Dependencies) {
		return ErrGenerationSourceUnavailable
	}
	return nil
}
func (s *GenerationSourceService) Write(ctx context.Context, actor GenerationSourceActor, write GenerationSourceWrite) (GenerationSourceRecord, error) {
	if e := s.ready(actor); e != nil {
		return GenerationSourceRecord{}, e
	}
	prepared, e := s.PrepareSource(actor, write.SourceID, write.OperationID, write.Kind, write.CanonicalBody, write.Dependencies, write.ExpectedGovernanceEpoch)
	if e != nil {
		return GenerationSourceRecord{}, e
	}
	if !bytes.Equal(prepared.CanonicalBody, write.CanonicalBody) || prepared.ContentHash != write.ContentHash || prepared.CanonicalBytes != write.CanonicalBytes || prepared.DependencyManifestHash != write.DependencyManifestHash {
		return GenerationSourceRecord{}, ErrGenerationSourceInvalid
	}
	r, e := s.store.WriteGenerationSource(ctx, actor, prepared)
	if e != nil {
		return GenerationSourceRecord{}, e
	}
	if e = s.validateRecord(actor, r); e != nil {
		return GenerationSourceRecord{}, e
	}
	if r.Metadata.Reference.SourceID != prepared.SourceID || r.Metadata.Reference.SourceRevision != 1 || r.Metadata.Reference.ContentHash != prepared.ContentHash || r.Metadata.OperationID != prepared.OperationID || r.Metadata.Kind != prepared.Kind || r.Metadata.DependencyManifestHash != prepared.DependencyManifestHash || r.ResolvedState != GenerationAvailable {
		return GenerationSourceRecord{}, ErrGenerationSourceUnavailable
	}
	return r, nil
}
func (s *GenerationSourceService) Read(ctx context.Context, actor GenerationSourceActor, reference GenerationSourceReference) (GenerationSourceRecord, error) {
	if e := s.ready(actor); e != nil {
		return GenerationSourceRecord{}, e
	}
	owner, e := GenerationSourceScopeHash(actor.Scope)
	if e != nil || reference.Validate() != nil || reference.OwnerScopeHash != owner {
		return GenerationSourceRecord{}, ErrGenerationSourceInvalid
	}
	if actor.Purpose != "input_intake" && actor.Purpose != "author_result_read" && actor.Purpose != "worker_input" && actor.Purpose != "worker_result" && actor.Purpose != "worker_reference" {
		return GenerationSourceRecord{}, ErrGenerationSourceInvalid
	}
	r, e := s.store.ReadGenerationSource(ctx, actor, reference)
	if e != nil {
		return GenerationSourceRecord{}, e
	}
	if e = s.validateRecord(actor, r); e != nil {
		return GenerationSourceRecord{}, e
	}
	if r.Metadata.Reference != reference {
		return GenerationSourceRecord{}, ErrGenerationSourceUnavailable
	}
	if actor.Worker != nil && actor.Purpose != "worker_reference" && r.Metadata.OperationID != actor.Worker.OperationID {
		return GenerationSourceRecord{}, ErrGenerationSourceUnavailable
	}
	if (actor.Purpose == "author_result_read" || actor.Purpose == "worker_result") && r.Metadata.Kind != GenerationResult || actor.Purpose == "worker_input" && r.Metadata.Kind != GenerationInput {
		return GenerationSourceRecord{}, ErrGenerationSourceUnavailable
	}
	return r, nil
}
func (s *GenerationSourceService) Erase(ctx context.Context, actor GenerationSourceActor, erase GenerationSourceErase) (GenerationSourceRecord, error) {
	if e := s.ready(actor); e != nil {
		return GenerationSourceRecord{}, e
	}
	owner, e := GenerationSourceScopeHash(actor.Scope)
	if e != nil || actor.Purpose != "erase" || erase.Reference.Validate() != nil || erase.Reference.OwnerScopeHash != owner || !domain.TypedID(erase.ErasureID, "erasure") || erase.ExpectedGovernanceEpoch < 1 || erase.ExpectedGovernanceEpoch > domain.MaxRevision {
		return GenerationSourceRecord{}, ErrGenerationSourceInvalid
	}
	r, e := s.store.EraseGenerationSource(ctx, actor, erase)
	if e != nil {
		return GenerationSourceRecord{}, e
	}
	if e = s.validateRecord(actor, r); e != nil {
		return GenerationSourceRecord{}, e
	}
	if r.Metadata.Reference != erase.Reference || r.Metadata.BodyState != GenerationErased || r.ResolvedState != GenerationErased {
		return GenerationSourceRecord{}, ErrGenerationSourceUnavailable
	}
	return r, nil
}
