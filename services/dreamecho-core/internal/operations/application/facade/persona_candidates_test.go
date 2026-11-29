package facade

import (
	memory "dreamecho.local/core/internal/memory/application/facade"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPrivatePersonaResultRejectsMissingDirective(t *testing.T) {
	context, _ := json.Marshal(map[string]any{"role": "actor", "projectionKind": "public"})
	result, _ := json.Marshal(map[string]any{"schemaVersion": "1", "candidates": []any{}})
	if validatePrivatePersonaResult(context, result) == nil {
		t.Fatal("missing directive accepted")
	}
}

func personaFixture(t *testing.T) (map[string]any, map[string]any) {
	t.Helper()
	g := memory.GovernanceRevision{ScopeRevision: 1, SourceEpoch: 2, PermissionRevision: 3}
	ref := memory.SourceRef{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64), GovernanceRevision: memory.GovernanceRevision{ScopeRevision: 9, SourceEpoch: 8}}
	manifest := relationshipFixtureManifest(t, []memory.SourceRef{ref}, g)
	actor := "de_character_00000000000000000000000001"
	principal := "de_principal_00000000000000000000000001"
	groupID := "de_evidencegroup_00000000000000000000000001"
	scope := map[string]any{"tenantId": "tenant", "instanceId": "instance", "branchId": "branch"}
	audience := map[string]any{"kind": "private_character", "scope": scope, "principalId": principal, "observerCharacterId": actor, "audienceRevision": 1}
	wm := map[string]any{"sourceSequence": 1, "profileRevision": 1, "governanceRevision": g, "cutoffAt": "2026-01-02T00:00:00Z"}
	component := func(role string) map[string]any {
		return map[string]any{"source": ref, "role": role, "text": "evidence", "eventSequence": 1}
	}
	group := map[string]any{"groupId": groupID, "subjectId": principal, "scope": map[string]any{"kind": "public_scene", "scope": scope, "sceneId": "scene", "observerCharacterIds": []string{actor}, "purpose": "character_response", "permissions": []string{"read"}, "governanceRevision": g}, "completeness": "complete", "validPeriod": map[string]any{"startsAt": "2026-01-01T00:00:00Z"}, "sourceManifest": manifest, "governanceRevision": g, "watermark": wm, "components": map[string]any{"claim": component("claim"), "subjectBinding": component("subject_binding"), "corrections": []any{}, "negations": []any{}, "conditions": []any{}, "counterEvidence": []any{component("counterexample")}, "temporalLimits": []any{}}}
	hash := "sha256:" + strings.Repeat("b", 64)
	directive := map[string]any{"schemaVersion": "1", "policyVersion": privatePersonaPolicy, "observerCharacterId": actor, "subjectId": principal, "outputAudience": audience, "governanceRevision": g, "allowedFacets": []string{"current_goal"}, "maxCandidates": 1}
	context := map[string]any{"role": "actor", "projectionKind": "public", "contextId": "context", "turnId": "turn", "runId": "run", "personaLearning": directive, "governanceRevision": g, "sourceManifest": manifest, "watermark": wm, "delta": map[string]any{}, "presentationPreferences": map[string]any{}, "publicEvidenceGroups": []any{group}, "readScope": map[string]any{"kind": "character", "scope": scope, "sceneId": "scene", "observerCharacterId": actor, "purpose": "character_response", "permissions": []string{"read"}, "governanceRevision": g}, "outputAudience": map[string]any{"kind": "public_scene", "scope": scope, "sceneId": "scene", "participantCharacterIds": []string{actor}, "audienceRevision": 1}, "worldPerception": map[string]any{"scope": scope, "sceneId": "scene", "worldRevision": 1, "visibleCharacterIds": []any{}, "visibleItemIds": []any{}, "allowedActions": []any{}, "observationRefs": []any{}, "sourceManifest": manifest, "governanceRevision": g, "observerCharacterId": actor}, "contextReceipt": map[string]any{"contextId": "context", "contextHash": hash, "selections": []any{map[string]any{"groupId": groupID, "disposition": "selected", "reason": "relevant", "sourceRefs": []memory.SourceRef{ref}}}, "sourceManifest": manifest, "watermark": wm, "policyVersion": hash, "budgetVersion": hash, "governanceRevision": g}}
	result := map[string]any{"schemaVersion": "1", "policyVersion": privatePersonaPolicy, "contextId": "context", "contextHash": hash, "turnId": "turn", "runId": "run", "observerCharacterId": actor, "subjectId": principal, "outputAudience": audience, "governanceRevision": g, "candidates": []any{map[string]any{"kind": "story_persona_candidate", "facet": "current_goal", "value": map[string]any{"kind": "text", "text": "find a way home"}, "supportingEvidence": []string{groupID}, "counterEvidence": []string{}, "sourceManifest": manifest}}}
	return context, result
}

func TestPrivatePersonaResultBoundEvidence(t *testing.T) {
	tests := []struct {
		name   string
		valid  bool
		mutate func(map[string]any, map[string]any)
	}{
		{"complete evidence with source local watermark", true, func(c, r map[string]any) {}},
		{"empty result", true, func(c, r map[string]any) { r["candidates"] = []any{} }},
		{"modified context hash", false, func(c, r map[string]any) { c["presentationPreferences"] = map[string]any{"tampered": true} }},
		{"missing selected group", false, func(c, r map[string]any) { c["contextReceipt"].(map[string]any)["selections"] = []any{} }},
		{"selection source mismatch", false, func(c, r map[string]any) {
			c["contextReceipt"].(map[string]any)["selections"].([]any)[0].(map[string]any)["sourceRefs"] = []any{}
		}},
		{"wrong counterexample role", false, func(c, r map[string]any) {
			c["publicEvidenceGroups"].([]any)[0].(map[string]any)["components"].(map[string]any)["counterEvidence"].([]any)[0].(map[string]any)["role"] = "counter_evidence"
		}},
		{"wrong subject", false, func(c, r map[string]any) {
			c["publicEvidenceGroups"].([]any)[0].(map[string]any)["subjectId"] = "another"
		}},
		{"wrong scene", false, func(c, r map[string]any) {
			c["publicEvidenceGroups"].([]any)[0].(map[string]any)["scope"].(map[string]any)["sceneId"] = "another"
		}},
		{"expired evidence", false, func(c, r map[string]any) {
			c["publicEvidenceGroups"].([]any)[0].(map[string]any)["validPeriod"].(map[string]any)["endsAt"] = "2026-01-02T00:00:00Z"
		}},
		{"result hash mismatch", false, func(c, r map[string]any) { r["contextHash"] = "sha256:" + strings.Repeat("c", 64) }},
		{"extra result field", false, func(c, r map[string]any) { r["authority"] = "forged" }},
		{"overlapping evidence", false, func(c, r map[string]any) {
			v := r["candidates"].([]any)[0].(map[string]any)
			v["counterEvidence"] = v["supportingEvidence"]
		}},
		{"omitted qualifier source", false, func(c, r map[string]any) {
			group := c["publicEvidenceGroups"].([]any)[0].(map[string]any)
			ref := memory.SourceRef{SourceID: "de_source_00000000000000000000000002", SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
			group["components"].(map[string]any)["conditions"] = []any{map[string]any{"source": ref, "role": "condition", "text": "qualifier", "eventSequence": 1}}
		}},
		{"forged manifest", false, func(c, r map[string]any) {
			m := r["candidates"].([]any)[0].(map[string]any)["sourceManifest"].(memory.SourceManifest)
			m.ManifestHash = "sha256:" + strings.Repeat("f", 64)
			r["candidates"].([]any)[0].(map[string]any)["sourceManifest"] = m
		}},
		{"wrong private audience revision", false, func(c, r map[string]any) { c["worldPerception"].(map[string]any)["worldRevision"] = 2 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, r := personaFixture(t)
			tt.mutate(c, r)
			receipt := c["contextReceipt"].(map[string]any)
			delete(receipt, "contextHash")
			raw, _ := json.Marshal(c)
			h, _ := canonicalHash(raw)
			receipt["contextHash"] = h
			if tt.name != "result hash mismatch" {
				r["contextHash"] = h
			}
			if tt.name == "modified context hash" {
				c["presentationPreferences"] = map[string]any{"tamperedAgain": true}
			}
			a, _ := json.Marshal(c)
			b, _ := json.Marshal(r)
			err := validatePrivatePersonaResult(a, b)
			if (err == nil) != tt.valid {
				t.Fatalf("valid=%v error=%v", tt.valid, err)
			}
		})
	}
}

func TestPrivatePersonaSharedContractFixtures(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate fixtures")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "..")
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(root, "contracts", "examples", "accepted", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if err := validatePrivatePersonaResult(read("PersonaLearningPublicActorContextV1"), read("RuntimePrivatePersonaResultV1")); err != nil {
		t.Fatal(err)
	}
}
