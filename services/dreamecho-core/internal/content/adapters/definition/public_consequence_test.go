package definition_test

import (
	"bytes"
	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"testing"
)

func publicConsequence() map[string]any {
	c := authoredChoice()
	opts := c["options"].([]any)
	return map[string]any{"schemaVersion": "1", "decisionPointId": c["decisionPointId"], "characterId": id("character"), "metric": "trust", "initialValue": 50, "minimum": 0, "maximum": 100, "optionEffects": []any{map[string]any{"optionId": opts[0].(map[string]any)["optionId"], "delta": 5}, map[string]any{"optionId": opts[1].(map[string]any)["optionId"], "delta": -10}}}
}
func consequenceDefinition() map[string]any {
	d := authoredDefinition()
	d["scenes"].([]any)[0].(map[string]any)["authoredChoiceConsequences"] = []any{publicConsequence()}
	return d
}
func TestContentPublicConsequenceCompilesExplicitV3AndPreservesOldLanes(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	d := consequenceDefinition()
	decoded, err := dec.DecodeCreate(marshal(t, map[string]any{"definition": d, "locale": "zh-CN"}))
	if err != nil || len(decoded.DefinitionJSON) == 0 {
		t.Fatal("new authored consequence rejected", err)
	}
	p, err := dec.CompilePrivatePlaytest(marshal(t, d))
	if err != nil {
		t.Fatal(err)
	}
	want := expectedAuthoredProjection(d)
	want["schemaVersion"] = "3"
	want["compilerPolicy"] = "dreamecho.private_playtest.public_projection.v3"
	want["scene"].(map[string]any)["authoredChoiceConsequences"] = d["scenes"].([]any)[0].(map[string]any)["authoredChoiceConsequences"]
	if !bytes.Equal(p.JSON, canonicalChoiceBytes(t, want)) {
		t.Fatal("V3 omitted/rewrote public declaration", string(p.JSON))
	}
	owner, _, m, _, _ := playtestValueFixture(t)
	v, err := dec.SealPlaytestVersion(owner, m.Version.WorldVersionID, m.Version.ContentRevision, p)
	if err != nil || v.CompilerPolicy != "dreamecho.private_playtest.public_projection.v3" {
		t.Fatal("V3 cannot seal", err)
	}
	old := authoredDefinition()
	base, err := dec.CompilePrivatePlaytest(marshal(t, old))
	if err != nil {
		t.Fatal(err)
	}
	old["scenes"].([]any)[0].(map[string]any)["authoredChoiceConsequences"] = []any{}
	empty, err := dec.CompilePrivatePlaytest(marshal(t, old))
	if err != nil || !bytes.Equal(base.JSON, empty.JSON) {
		t.Fatal("empty new sibling changed V2 bytes", err)
	}
}
func TestContentPublicConsequenceRejectsForeignOrIncompleteSemanticBindingsWhole(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	for name, mutate := range map[string]func(map[string]any){
		"foreign_character": func(c map[string]any) { c["characterId"] = "de_character_11111111111111111111111111" },
		"foreign_decision":  func(c map[string]any) { c["decisionPointId"] = "de_decisionpoint_11111111111111111111111111" },
		"foreign_option": func(c map[string]any) {
			c["optionEffects"].([]any)[0].(map[string]any)["optionId"] = "de_option_22222222222222222222222222"
		},
		"duplicate_option": func(c map[string]any) {
			c["optionEffects"].([]any)[1].(map[string]any)["optionId"] = c["optionEffects"].([]any)[0].(map[string]any)["optionId"]
		},
		"reordered": func(c map[string]any) { a := c["optionEffects"].([]any); c["optionEffects"] = []any{a[1], a[0]} },
	} {
		t.Run(name, func(t *testing.T) {
			d := consequenceDefinition()
			mutate(d["scenes"].([]any)[0].(map[string]any)["authoredChoiceConsequences"].([]any)[0].(map[string]any))
			if v, e := dec.DecodeCreate(marshal(t, map[string]any{"definition": d, "locale": "en-US"})); e == nil || len(v.DefinitionJSON) != 0 {
				t.Fatal("invalid relation admitted or partially decoded")
			}
			if p, e := dec.CompilePrivatePlaytest(marshal(t, d)); e == nil || len(p.JSON) != 0 {
				t.Fatal("invalid relation compiled")
			}
		})
	}
	d := consequenceDefinition()
	delete(d["scenes"].([]any)[0].(map[string]any), "authoredChoices")
	if _, err := dec.DecodeCreate(marshal(t, map[string]any{"definition": d, "locale": "en-US"})); err == nil {
		t.Fatal("orphan consequence admitted")
	}
}
func TestContentPublicConsequenceSealRevalidatesCoherentForgedProjection(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	p, err := dec.CompilePrivatePlaytest(marshal(t, consequenceDefinition()))
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if json.Unmarshal(p.JSON, &body) != nil {
		t.Fatal("decode")
	}
	if body["schemaVersion"] != "3" {
		t.Fatal("missing V3 source projection")
	}
	body["scene"].(map[string]any)["authoredChoiceConsequences"].([]any)[0].(map[string]any)["characterId"] = "de_character_11111111111111111111111111"
	p.JSON = canonicalChoiceBytes(t, body)
	p.ProjectionHash, _ = wire.CanonicalHash(p.JSON)
	owner, _, m, _, _ := playtestValueFixture(t)
	if v, e := dec.SealPlaytestVersion(owner, m.Version.WorldVersionID, m.Version.ContentRevision, p); e == nil || v != (domain.PlaytestVersionMetadata{}) {
		t.Fatal("coherent foreign metric sealed")
	}
}
