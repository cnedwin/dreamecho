package definition_test

import (
	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
	"errors"
	"testing"
)

func TestPrivatePlaytestProjectionKeepsFiniteRejectionReason(t *testing.T) {
	for name, row := range map[string]struct {
		want   string
		mutate func(map[string]any)
	}{
		"actor count": {"actor_count", func(d map[string]any) {
			c := character()
			c["characterId"] = "de_character_00000000000000000000000002"
			d["characters"] = append(d["characters"].([]any), c)
		}},
		"scene count": {"scene_count", func(d map[string]any) {
			c := scene()
			c["sceneId"] = "de_scene_00000000000000000000000001"
			d["scenes"] = append(d["scenes"].([]any), c)
		}},
		"fallback": {"fallback", func(d map[string]any) {
			d["compatibilityRequirements"].(map[string]any)["approvedFallbackSemanticIdentity"] = sampleHash
		}},
		"knowledge": {"initial_knowledge", func(d map[string]any) {
			d["characters"].([]any)[0].(map[string]any)["initialKnowledgeSources"] = []any{map[string]any{"sourceId": id("source"), "sourceRevision": 1, "contentHash": sampleHash, "governanceRevision": zeroGovernance()}}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			d := playtestDefinition()
			row.mutate(d)
			got, e := definition.NewDecoder(contractValidator(t)).CompilePrivatePlaytest(marshal(t, d))
			var rejected domain.PlaytestUnsupportedError
			if !errors.Is(e, domain.ErrUnsupportedDraft) || !errors.As(e, &rejected) || rejected.Violation != row.want || len(got.JSON) != 0 {
				t.Fatalf("finite rejection lost: %v", e)
			}
		})
	}
}
