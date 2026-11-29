package facade

import (
	"strings"
	"testing"
	"time"
)

func TestGenerationAdoptionClosureRetainsSavedRevisionResultParent(t *testing.T) {
	s := generationSourceCodec(t)
	a := generationSourceAuthor()
	owner, _ := GenerationSourceScopeHash(a.Scope)
	body := generationSourceInput("new explicitly reviewed generation after adoption")
	ref := GenerationSourceReference{OwnerScopeHash: owner, SourceID: "de_gensource_" + strings.Repeat("1", 26), SourceRevision: 1, ContentHash: generationHash(body)}
	dependency := GenerationDependencyReference{Kind: "character_revision", CharacterAssetID: "de_characterasset_" + strings.Repeat("1", 26), Revision: 2, ContentHash: "sha256:" + strings.Repeat("1", 64)}
	dependencies := []GenerationDependencyReference{dependency}
	deps, _ := generationCanonicalValue(dependencies)
	r := GenerationSourceRecord{Metadata: GenerationSourceMetadata{Reference: ref, OperationID: "de_perfop_" + strings.Repeat("1", 26), Kind: GenerationInput, CanonicalBytes: uint64(len(body)), BodyState: GenerationAvailable, SourceEpoch: 1, OwnerGovernanceEpoch: 1, DependencyManifestHash: generationHash(deps), CreatedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}, CanonicalBody: body, Dependencies: dependencies, ResolvedState: GenerationAvailable, CurrentGovernanceEpoch: 1}
	root := generationClosureKey("generation_source", ref.SourceID, "", 1, ref.ContentHash)
	saved := generationClosureKey("character_revision", dependency.CharacterAssetID, "", 2, dependency.ContentHash)
	oldResult := generationClosureKey("generation_source", "de_gensource_"+strings.Repeat("2", 26), "", 1, "sha256:"+strings.Repeat("2", 64))
	baseline := generationClosureKey("character_revision", dependency.CharacterAssetID, "", 1, "sha256:"+strings.Repeat("3", 64))
	r.CanonicalClosureJSON, _ = generationCanonicalValue(map[string]any{root: map[string]any{"depth": 3, "erased": false, "parents": []string{saved}}, saved: map[string]any{"depth": 2, "erased": false, "parents": []string{oldResult}}, oldResult: map[string]any{"depth": 1, "erased": false, "parents": []string{baseline}}, baseline: map[string]any{"depth": 0, "erased": false, "parents": []string{}}})
	r.DAGHash = generationHash(r.CanonicalClosureJSON)
	r.CertificateHash, _ = generationCertificateHash(r)
	if e := s.validateRecord(a, r); e != nil {
		t.Fatal("real saved result parent was discarded by old leaf assumption", e)
	}
}
