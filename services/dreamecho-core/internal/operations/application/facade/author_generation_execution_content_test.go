package facade

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
)

func TestAuthorGenerationEditorProjectionRejectsScratchAndUnsupportedWorldTags(t *testing.T) {
	for _, test := range []struct {
		kind, capability string
		want             bool
	}{{"character_asset", "ugc_text", true}, {"character_asset", "ugc_tags", true}, {"world_draft", "ugc_text", true}, {"world_draft", "ugc_tags", false}, {"scratch", "ugc_text", false}} {
		purpose := map[string]any{"kind": "account_generation", "locale": "en-US", "editor": map[string]any{"kind": test.kind, "revision": 1, "contentHash": "sha256:" + strings.Repeat("a", 64)}}
		editor := purpose["editor"].(map[string]any)
		if test.kind == "character_asset" {
			editor["characterAssetId"] = "de_characterasset_" + strings.Repeat("0", 26)
		}
		if test.kind == "world_draft" {
			editor["packageId"] = "de_package_" + strings.Repeat("0", 26)
		}
		raw, _ := json.Marshal(purpose)
		q, locale, e := authorGenerationEditorProjection(raw, test.capability)
		if test.want {
			if e != nil || locale != "en-US" || q.EditorKind != test.kind {
				t.Fatal("supported saved editor rejected", test, e)
			}
		} else if !errors.Is(e, commerce.ErrPerformanceOperationUnavailable) {
			t.Fatal("unsupported editor admitted", test, e)
		}
	}
}
func TestAuthorGenerationContentWitnessRequiresAvailableFullSourceEvidence(t *testing.T) {
	r := content.GenerationSourceRecord{Metadata: content.GenerationSourceMetadata{Reference: content.GenerationSourceReference{OwnerScopeHash: "sha256:" + strings.Repeat("a", 64), SourceID: "de_gensource_" + strings.Repeat("0", 26), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("b", 64)}, OperationID: "de_perfop_" + strings.Repeat("0", 26), Kind: content.GenerationInput, BodyState: content.GenerationAvailable, CanonicalBytes: 12, SourceEpoch: 1, DependencyManifestHash: "sha256:" + strings.Repeat("c", 64)}, CanonicalBody: []byte("actual input"), ResolvedState: content.GenerationAvailable, CurrentGovernanceEpoch: 1, DAGHash: "sha256:" + strings.Repeat("d", 64), CertificateHash: "sha256:" + strings.Repeat("e", 64)}
	if _, e := authorGenerationContentWitness(r); e != nil {
		t.Fatal(e)
	}
	r.ResolvedState = content.GenerationErased
	if _, e := authorGenerationContentWitness(r); !errors.Is(e, content.ErrGenerationSourceErased) {
		t.Fatal("ancestor erasure yielded financial content witness", e)
	}
	r.ResolvedState = content.GenerationAvailable
	r.CurrentGovernanceEpoch = 0
	if _, e := authorGenerationContentWitness(r); !errors.Is(e, content.ErrGenerationSourceUnavailable) {
		t.Fatal("unpersisted source witness admitted", e)
	}
}
