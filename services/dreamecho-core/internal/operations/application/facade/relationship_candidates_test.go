package facade

import (
	"encoding/json"
	"strings"
	"testing"

	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/platform/wire"
)

func relationshipFixtureManifest(t *testing.T, refs []memory.SourceRef, g memory.GovernanceRevision) memory.SourceManifest {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"sources": refs, "governanceRevision": g})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := wire.CanonicalHash(raw)
	if err != nil {
		t.Fatal(err)
	}
	return memory.SourceManifest{ManifestHash: hash, Sources: refs, GovernanceRevision: g}
}

func relationshipFixture(t *testing.T) (map[string]any, map[string]any) {
	t.Helper()
	g := memory.GovernanceRevision{ScopeRevision: 1, SourceEpoch: 2, PermissionRevision: 3}
	refs := []memory.SourceRef{{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64), GovernanceRevision: g}, {SourceID: "de_source_00000000000000000000000002", SourceRevision: 2, ContentHash: "sha256:" + strings.Repeat("b", 64), GovernanceRevision: g}}
	component := func(ref memory.SourceRef, role string) map[string]any {
		return map[string]any{"source": ref, "role": role, "text": "complete evidence"}
	}
	groups := []any{
		map[string]any{"groupId": "de_evidencegroup_00000000000000000000000001", "completeness": "complete", "sourceManifest": relationshipFixtureManifest(t, refs[:1], g), "governanceRevision": g, "components": map[string]any{"claim": component(refs[0], "claim"), "counterEvidence": []any{}, "conditions": []any{}, "temporalLimits": []any{}}},
		map[string]any{"groupId": "de_evidencegroup_00000000000000000000000002", "completeness": "complete", "sourceManifest": relationshipFixtureManifest(t, refs[1:], g), "governanceRevision": g, "components": map[string]any{"claim": component(refs[1], "claim"), "counterEvidence": []any{component(refs[1], "counter_evidence")}, "conditions": []any{component(refs[1], "condition")}, "temporalLimits": []any{component(refs[1], "temporal_limit")}}},
	}
	actor := "de_character_00000000000000000000000001"
	context := map[string]any{"governanceRevision": g, "relationshipLearning": map[string]any{"schemaVersion": "1", "policyVersion": "dreamecho.relationship_learning.public_evidence.v1", "observerCharacterId": actor, "governanceRevision": g, "allowedLayers": []string{"l5_relationship"}, "maxCandidates": 1}, "publicEvidenceGroups": groups}
	context["role"], context["projectionKind"] = "actor", "public"
	context["readScope"] = map[string]any{"kind": "character", "purpose": "character_response", "observerCharacterId": actor, "governanceRevision": g}
	context["outputAudience"] = map[string]any{"kind": "public_scene", "participantCharacterIds": []string{actor}}
	candidate := map[string]any{"kind": "memory_candidate", "layer": "l5_relationship", "observerCharacterId": actor, "summary": "guarded relationship observation", "evidenceGroupIds": []string{"de_evidencegroup_00000000000000000000000001", "de_evidencegroup_00000000000000000000000002"}, "sourceManifest": relationshipFixtureManifest(t, refs, g)}
	return context, map[string]any{"items": []any{map[string]any{"kind": "dialogue", "text": "hello"}, candidate}}
}

func TestPlayerTextRelationshipCandidatesGuard(t *testing.T) {
	tests := []struct {
		name   string
		valid  bool
		mutate func(map[string]any, map[string]any)
	}{
		{"valid complete union", true, func(c, p map[string]any) {}},
		{"dialogue without directive", true, func(c, p map[string]any) {
			delete(c, "relationshipLearning")
			p["items"] = []any{map[string]any{"kind": "dialogue"}}
		}},
		{"other item delegated to world guard", true, func(c, p map[string]any) {
			delete(c, "relationshipLearning")
			p["items"] = []any{map[string]any{"kind": "world_action"}}
		}},
		{"profile always rejected", false, func(c, p map[string]any) { p["items"] = []any{map[string]any{"kind": "profile_candidate"}} }},
		{"candidate without directive", false, func(c, p map[string]any) { delete(c, "relationshipLearning") }},
		{"candidate without dialogue", false, func(c, p map[string]any) { p["items"] = p["items"].([]any)[1:] }},
		{"observer context mismatch", false, func(c, p map[string]any) {
			c["readScope"].(map[string]any)["observerCharacterId"] = "de_character_00000000000000000000000002"
		}},
		{"missing qualifier in group manifest", false, func(c, p map[string]any) {
			group := c["publicEvidenceGroups"].([]any)[1].(map[string]any)
			ref := group["sourceManifest"].(memory.SourceManifest).Sources[0]
			ref.SourceID = "de_source_00000000000000000000000003"
			group["components"].(map[string]any)["conditions"] = []any{map[string]any{"source": ref, "role": "condition", "text": "required qualifier"}}
		}},
		{"wrong policy", false, func(c, p map[string]any) { c["relationshipLearning"].(map[string]any)["policyVersion"] = "other" }},
		{"wrong directive version", false, func(c, p map[string]any) { c["relationshipLearning"].(map[string]any)["schemaVersion"] = "2" }},
		{"wrong layer", false, func(c, p map[string]any) { p["items"].([]any)[1].(map[string]any)["layer"] = "l4_semantic" }},
		{"wrong observer", false, func(c, p map[string]any) {
			p["items"].([]any)[1].(map[string]any)["observerCharacterId"] = "de_character_00000000000000000000000002"
		}},
		{"multiple candidates", false, func(c, p map[string]any) { items := p["items"].([]any); p["items"] = append(items, items[1]) }},
		{"unknown group", false, func(c, p map[string]any) {
			p["items"].([]any)[1].(map[string]any)["evidenceGroupIds"] = []string{"de_evidencegroup_00000000000000000000000003"}
		}},
		{"duplicate group", false, func(c, p map[string]any) {
			p["items"].([]any)[1].(map[string]any)["evidenceGroupIds"] = []string{"de_evidencegroup_00000000000000000000000001", "de_evidencegroup_00000000000000000000000001"}
		}},
		{"no evidence", false, func(c, p map[string]any) { p["items"].([]any)[1].(map[string]any)["evidenceGroupIds"] = []string{} }},
		{"missing counterevidence source", false, func(c, p map[string]any) {
			m := p["items"].([]any)[1].(map[string]any)["sourceManifest"].(memory.SourceManifest)
			p["items"].([]any)[1].(map[string]any)["sourceManifest"] = relationshipFixtureManifest(t, m.Sources[:1], m.GovernanceRevision)
		}},
		{"forged manifest hash", false, func(c, p map[string]any) {
			m := p["items"].([]any)[1].(map[string]any)["sourceManifest"].(memory.SourceManifest)
			m.ManifestHash = "sha256:" + strings.Repeat("f", 64)
			p["items"].([]any)[1].(map[string]any)["sourceManifest"] = m
		}},
		{"stale governance", false, func(c, p map[string]any) {
			m := p["items"].([]any)[1].(map[string]any)["sourceManifest"].(memory.SourceManifest)
			m.GovernanceRevision.SourceEpoch++
			p["items"].([]any)[1].(map[string]any)["sourceManifest"] = relationshipFixtureManifest(t, m.Sources, m.GovernanceRevision)
		}},
		{"bad allowed layers", false, func(c, p map[string]any) {
			c["relationshipLearning"].(map[string]any)["allowedLayers"] = []string{"l5_relationship", "l4_semantic"}
		}},
		{"bad candidate limit", false, func(c, p map[string]any) { c["relationshipLearning"].(map[string]any)["maxCandidates"] = 2 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, p := relationshipFixture(t)
			tc.mutate(c, p)
			context, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			proposal, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			err = validatePlayerTextRelationshipCandidates(context, proposal)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

func TestPlayerTextRelationshipCandidatesPreserveSourceWatermarks(t *testing.T) {
	c, p := relationshipFixture(t)
	g := c["governanceRevision"].(memory.GovernanceRevision)
	refs := []memory.SourceRef{}
	var rewrite func(any) any
	rewrite = func(v any) any {
		switch x := v.(type) {
		case memory.SourceRef:
			x.GovernanceRevision = memory.GovernanceRevision{ScopeRevision: x.SourceRevision, SourceEpoch: x.SourceRevision, PurposeControlRevision: g.PurposeControlRevision}
			return x
		case map[string]any:
			for key, value := range x {
				x[key] = rewrite(value)
			}
			return x
		case []any:
			for i, value := range x {
				x[i] = rewrite(value)
			}
			return x
		default:
			return v
		}
	}
	for _, raw := range c["publicEvidenceGroups"].([]any) {
		group := raw.(map[string]any)
		m := group["sourceManifest"].(memory.SourceManifest)
		for i, ref := range m.Sources {
			m.Sources[i] = rewrite(ref).(memory.SourceRef)
			refs = append(refs, m.Sources[i])
		}
		group["components"] = rewrite(group["components"])
		group["sourceManifest"] = relationshipFixtureManifest(t, m.Sources, g)
	}
	p["items"].([]any)[1].(map[string]any)["sourceManifest"] = relationshipFixtureManifest(t, refs, g)
	context, _ := json.Marshal(c)
	proposal, _ := json.Marshal(p)
	if err := validatePlayerTextRelationshipCandidates(context, proposal); err != nil {
		t.Fatal("source-local watermarks need not equal the branch watermark", err)
	}
}
