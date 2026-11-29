package facade

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGenerationSourceClosureRequiresCompleteBoundedGraphAndCurrentCertificate(t *testing.T) {
	a := generationSourceAuthor()
	owner, _ := GenerationSourceScopeHash(a.Scope)
	ref := GenerationSourceReference{OwnerScopeHash: owner, SourceID: "de_gensource_" + strings.Repeat("0", 26), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
	root := generationClosureKey("generation_source", ref.SourceID, "", 1, ref.ContentHash)
	leaf := generationClosureKey("character_revision", "de_characterasset_"+strings.Repeat("0", 26), "", 1, "sha256:"+strings.Repeat("b", 64))
	memo := map[string]any{root: map[string]any{"depth": 1, "erased": false, "parents": []string{leaf}}, leaf: map[string]any{"depth": 0, "erased": false, "parents": []string{}}}
	raw, _ := generationCanonicalValue(memo)
	record := GenerationSourceRecord{Metadata: GenerationSourceMetadata{Reference: ref, SourceEpoch: 1, OwnerGovernanceEpoch: 1}, ResolvedState: GenerationAvailable, CurrentGovernanceEpoch: 2, CanonicalClosureJSON: raw, DAGHash: generationHash(raw)}
	record.CertificateHash, _ = generationCertificateHash(record)
	if e := validateGenerationClosure(record); e != nil {
		t.Fatal("complete shared graph rejected", e)
	}
	record.CurrentGovernanceEpoch = 3
	if e := validateGenerationClosure(record); e == nil {
		t.Fatal("stale current certificate reused")
	}
	record.CurrentGovernanceEpoch = 2
	memo[root].(map[string]any)["parents"] = []string{leaf, leaf}
	raw, _ = generationCanonicalValue(memo)
	record.CanonicalClosureJSON = raw
	record.DAGHash = generationHash(raw)
	record.CertificateHash, _ = generationCertificateHash(record)
	if e := validateGenerationClosure(record); e == nil {
		t.Fatal("duplicate parent traversal admitted")
	}
	memo[root].(map[string]any)["parents"] = []string{leaf}
	memo[leaf].(map[string]any)["parents"] = []string{root}
	raw, _ = generationCanonicalValue(memo)
	record.CanonicalClosureJSON = raw
	record.DAGHash = generationHash(raw)
	record.CertificateHash, _ = generationCertificateHash(record)
	if e := validateGenerationClosure(record); e == nil {
		t.Fatal("actual graph cycle admitted")
	}
}
func TestGenerationSourceClosureRejectsDisconnectedOrMissingNodesWithoutTruncation(t *testing.T) {
	a := generationSourceAuthor()
	owner, _ := GenerationSourceScopeHash(a.Scope)
	ref := GenerationSourceReference{OwnerScopeHash: owner, SourceID: "de_gensource_" + strings.Repeat("0", 26), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
	root := generationClosureKey("generation_source", ref.SourceID, "", 1, ref.ContentHash)
	leaf := generationClosureKey("character_revision", "de_characterasset_"+strings.Repeat("0", 26), "", 1, "sha256:"+strings.Repeat("b", 64))
	for _, memo := range []map[string]any{
		{root: map[string]any{"depth": 0, "erased": false, "parents": []string{}}, leaf: map[string]any{"depth": 0, "erased": false, "parents": []string{}}},
		{root: map[string]any{"depth": 1, "erased": false, "parents": []string{leaf}}},
		{root: map[string]any{"depth": 0, "parents": []string{}}},
	} {
		raw, _ := json.Marshal(memo)
		raw, _ = generationCanonical(raw)
		r := GenerationSourceRecord{Metadata: GenerationSourceMetadata{Reference: ref, SourceEpoch: 1, OwnerGovernanceEpoch: 1}, ResolvedState: GenerationAvailable, CurrentGovernanceEpoch: 1, CanonicalClosureJSON: raw, DAGHash: generationHash(raw)}
		r.CertificateHash, _ = generationCertificateHash(r)
		if e := validateGenerationClosure(r); e == nil {
			t.Fatal("incomplete/disconnected proof accepted")
		}
	}
}
