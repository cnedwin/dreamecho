package facade

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/platform/wire"
)

func generationSourceCodec(t *testing.T) *GenerationSourceService {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	validator, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	return NewGenerationSourceService(nil, validator)
}
func TestGenerationSourceRecordAncestorErasureNeverExposesRetainedBytes(t *testing.T) {
	s := generationSourceCodec(t)
	a := generationSourceAuthor()
	owner, _ := GenerationSourceScopeHash(a.Scope)
	w, e := s.PrepareSource(a, "de_gensource_"+strings.Repeat("0", 26), "de_perfop_"+strings.Repeat("0", 26), GenerationInput, generationSourceInput("candidate"), []GenerationDependencyReference{generationSourceBaseline()}, 1)
	if e != nil {
		t.Fatal(e)
	}
	record := GenerationSourceRecord{Metadata: GenerationSourceMetadata{Reference: GenerationSourceReference{OwnerScopeHash: owner, SourceID: w.SourceID, SourceRevision: 1, ContentHash: w.ContentHash}, OperationID: w.OperationID, Kind: w.Kind, CanonicalBytes: w.CanonicalBytes, BodyState: GenerationAvailable, SourceEpoch: 1, OwnerGovernanceEpoch: 1, DependencyManifestHash: w.DependencyManifestHash, CreatedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}, CanonicalBody: w.CanonicalBody, Dependencies: w.Dependencies, ResolvedState: GenerationAvailable}
	generationSourceRecordClosure(t, &record, false)
	if e = s.validateRecord(a, record); e != nil {
		t.Fatal("valid content rejected", e)
	}
	missing := record
	rootKey := generationClosureKey("generation_source", record.Metadata.Reference.SourceID, "", record.Metadata.Reference.SourceRevision, record.Metadata.Reference.ContentHash)
	missing.CanonicalClosureJSON, _ = generationCanonicalValue(map[string]any{rootKey: map[string]any{"depth": 0, "erased": false, "parents": []string{}}})
	missing.DAGHash = generationHash(missing.CanonicalClosureJSON)
	missing.CertificateHash, _ = generationCertificateHash(missing)
	if e = s.validateRecord(a, missing); !errors.Is(e, ErrGenerationSourceUnavailable) {
		t.Fatal("self-consistent closure omitted actual direct manifest", e)
	}
	record.ResolvedState = GenerationErased
	generationSourceRecordClosure(t, &record, true)
	if e = s.validateRecord(a, record); !errors.Is(e, ErrGenerationSourceUnavailable) {
		t.Fatal("ancestor erasure retained accessible raw bytes", e)
	}
	record.CanonicalBody = nil
	if e = s.validateRecord(a, record); e != nil {
		t.Fatal("ancestor-erased metadata requires false direct tombstone", e)
	}
	record.Metadata.BodyState = GenerationErased
	if e = s.validateRecord(a, record); !errors.Is(e, ErrGenerationSourceUnavailable) {
		t.Fatal("direct erasure without tombstone time accepted", e)
	}
	now := time.Date(2026, 11, 1, 1, 0, 0, 0, time.UTC)
	record.Metadata.ErasedAt = &now
	if e = s.validateRecord(a, record); e != nil {
		t.Fatal("complete direct tombstone rejected", e)
	}
}
func generationSourceRecordClosure(t *testing.T, r *GenerationSourceRecord, erased bool) {
	t.Helper()
	root := generationClosureKey("generation_source", r.Metadata.Reference.SourceID, "", r.Metadata.Reference.SourceRevision, r.Metadata.Reference.ContentHash)
	leaf := generationClosureKey("character_revision", r.Dependencies[0].CharacterAssetID, "", r.Dependencies[0].Revision, r.Dependencies[0].ContentHash)
	memo := map[string]any{root: map[string]any{"depth": 1, "erased": erased, "parents": []string{leaf}}, leaf: map[string]any{"depth": 0, "erased": erased, "parents": []string{}}}
	raw, e := generationCanonicalValue(memo)
	if e != nil {
		t.Fatal(e)
	}
	r.CurrentGovernanceEpoch = 2
	r.CanonicalClosureJSON = raw
	r.DAGHash = generationHash(raw)
	r.CertificateHash, e = generationCertificateHash(*r)
	if e != nil {
		t.Fatal(e)
	}
}
func generationSourceAuthor() GenerationSourceActor {
	return GenerationSourceActor{Scope: Scope{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "generation-test"}, Purpose: "input_intake", AuthorizationVersion: 1, SubjectExpiresAt: "2026-11-02T00:00:00Z"}
}
func generationSourceInput(text string) []byte {
	v, _ := json.Marshal(map[string]any{"kind": "author_instruction", "instruction": text, "referenceSources": []any{}})
	return v
}
func generationSourceBaseline() GenerationDependencyReference {
	return GenerationDependencyReference{Kind: "character_revision", CharacterAssetID: "de_characterasset_" + strings.Repeat("0", 26), Revision: 1, ContentHash: "sha256:" + strings.Repeat("c", 64)}
}
func TestGenerationSourceFirstWriteUsesVirtualZeroGovernanceWithoutSeeding(t *testing.T) {
	s := generationSourceCodec(t)
	a := generationSourceAuthor()
	write, e := s.PrepareSource(a, "de_gensource_"+strings.Repeat("0", 26), "de_perfop_"+strings.Repeat("0", 26), GenerationInput, generationSourceInput("first intake"), []GenerationDependencyReference{generationSourceBaseline()}, 0)
	if e != nil || write.ExpectedGovernanceEpoch != 0 {
		t.Fatal("first-write virtual0 CAS rejected or rewritten", e)
	}
}
func TestGenerationSourcePreparePinsCanonicalActualBytesAndCopies(t *testing.T) {
	s := generationSourceCodec(t)
	actor := generationSourceAuthor()
	raw := generationSourceInput("é / é / 🌌\n0 false null")
	owner, e := GenerationSourceScopeHash(actor.Scope)
	if e != nil {
		t.Fatal(e)
	}
	ref := GenerationSourceReference{OwnerScopeHash: owner, SourceID: "de_gensource_" + strings.Repeat("1", 26), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
	var input map[string]any
	json.Unmarshal(raw, &input)
	input["referenceSources"] = []GenerationSourceReference{ref}
	raw, _ = json.Marshal(input)
	deps := []GenerationDependencyReference{{Kind: "generation_source", Source: &ref}, generationSourceBaseline()}
	w, e := s.PrepareSource(actor, "de_gensource_"+strings.Repeat("0", 26), "de_perfop_"+strings.Repeat("0", 26), GenerationInput, raw, deps, 1)
	if e != nil {
		t.Fatal(e)
	}
	h, e := wire.CanonicalHash(raw)
	if e != nil || w.ContentHash != h || w.CanonicalBytes != uint64(len(w.CanonicalBody)) {
		t.Fatal("actual input hash/size not bound", e)
	}
	depRaw, _ := json.Marshal(deps)
	dh, _ := wire.CanonicalHash(depRaw)
	if w.DependencyManifestHash != dh {
		t.Fatal("whole dependency order not pinned")
	}
	before := append([]byte{}, w.CanonicalBody...)
	raw[0] = '['
	ref.ContentHash = "sha256:" + strings.Repeat("b", 64)
	deps[0].Kind = "unknown"
	if !bytes.Equal(before, w.CanonicalBody) || w.Dependencies[0].Kind != "generation_source" || w.Dependencies[0].Source.ContentHash == ref.ContentHash {
		t.Fatal("caller mutation changed prepared immutable source")
	}
}
func TestGenerationSourcePrepareRequiresCompleteActualInputLineage(t *testing.T) {
	s := generationSourceCodec(t)
	a := generationSourceAuthor()
	source := "de_gensource_" + strings.Repeat("0", 26)
	operation := "de_perfop_" + strings.Repeat("0", 26)
	owner, _ := GenerationSourceScopeHash(a.Scope)
	ref := GenerationSourceReference{OwnerScopeHash: owner, SourceID: "de_gensource_" + strings.Repeat("1", 26), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
	input := map[string]any{"kind": "author_instruction", "instruction": "sourced instruction", "referenceSources": []GenerationSourceReference{ref}}
	raw, _ := json.Marshal(input)
	if _, e := s.PrepareSource(a, source, operation, GenerationInput, raw, []GenerationDependencyReference{generationSourceBaseline()}, 1); !errors.Is(e, ErrGenerationSourceInvalid) {
		t.Fatal("input source omitted from erasure DAG", e)
	}
	if _, e := s.PrepareSource(a, source, operation, GenerationInput, generationSourceInput("x"), []GenerationDependencyReference{}, 1); !errors.Is(e, ErrGenerationSourceInvalid) {
		t.Fatal("saved editor baseline omitted from erasure DAG", e)
	}
	if _, e := s.PrepareSource(a, source, operation, GenerationInput, generationSourceInput("x"), []GenerationDependencyReference{generationSourceBaseline()}, 1); e != nil {
		t.Fatal("complete empty-reference input rejected", e)
	}
}
func TestGenerationSourcePrepareRejectsLossyJSONAndWholeBudget(t *testing.T) {
	s := generationSourceCodec(t)
	a := generationSourceAuthor()
	source := "de_gensource_" + strings.Repeat("0", 26)
	operation := "de_perfop_" + strings.Repeat("0", 26)
	for _, bad := range [][]byte{[]byte(`{"kind":"author_instruction","instruction":"first","instruction":"second","referenceSources":[]}`), []byte(`{"kind":"author_instruction","instruction":"\ud800","referenceSources":[]}`), append([]byte{0xef, 0xbb, 0xbf}, generationSourceInput("x")...), append(generationSourceInput("x"), []byte(` {}`)...), generationSourceInput(strings.Repeat("a", 262144))} {
		if _, e := s.PrepareSource(a, source, operation, GenerationInput, bad, []GenerationDependencyReference{}, 1); !errors.Is(e, ErrGenerationSourceInvalid) {
			t.Fatal("ambiguous or oversized whole input accepted", e)
		}
	}
	if _, e := s.PrepareSource(a, source, operation, GenerationInput, generationSourceInput("x"), nil, 1); !errors.Is(e, ErrGenerationSourceInvalid) {
		t.Fatal("missing manifest defaulted")
	}
}
func TestGenerationSourcePrepareRejectsCrossOwnerAndWrongPurpose(t *testing.T) {
	s := generationSourceCodec(t)
	a := generationSourceAuthor()
	source := "de_gensource_" + strings.Repeat("0", 26)
	operation := "de_perfop_" + strings.Repeat("0", 26)
	ref := GenerationSourceReference{OwnerScopeHash: "sha256:" + strings.Repeat("f", 64), SourceID: source, SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
	if _, e := s.PrepareSource(a, source, operation, GenerationInput, generationSourceInput("x"), []GenerationDependencyReference{{Kind: "generation_source", Source: &ref}}, 1); !errors.Is(e, ErrGenerationSourceInvalid) {
		t.Fatal("foreign owner ref accepted", e)
	}
	if _, e := s.PrepareSource(a, source, operation, GenerationResult, []byte(`{"kind":"text","text":"candidate"}`), []GenerationDependencyReference{}, 1); !errors.Is(e, ErrGenerationSourceInvalid) {
		t.Fatal("author became terminal worker", e)
	}
}
