package definition_test

import (
	"bytes"
	"dreamecho.local/core/internal/content/adapters/definition"
	"encoding/json"
	"testing"
)

func twoSceneDefinition() map[string]any {
	d := consequenceDefinition()
	first := d["scenes"].([]any)[0].(map[string]any)
	next := "de_scene_11111111111111111111111111"
	c := first["authoredChoices"].([]any)[0].(map[string]any)
	options := c["options"].([]any)
	targets := []any{}
	for _, o := range options {
		targets = append(targets, map[string]any{"optionId": o.(map[string]any)["optionId"], "targetSceneId": next})
	}
	first["authoredSceneTransitions"] = []any{map[string]any{"schemaVersion": "1", "decisionPointId": c["decisionPointId"], "optionTargets": targets}}
	d["entrySceneId"] = first["sceneId"]
	d["scenes"] = []any{first, map[string]any{"sceneId": next, "title": "The garden at dawn", "characterIds": first["characterIds"], "decisionPoints": []any{}}}
	return d
}
func TestContentTwoPublicScenesCompileV4FromExplicitEntryWithoutReorderingAuthority(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	d := twoSceneDefinition()
	p, e := dec.CompilePrivatePlaytest(marshal(t, d))
	if e != nil {
		t.Fatal("two-public-scene source not compiled", e)
	}
	var projected map[string]any
	if json.Unmarshal(p.JSON, &projected) != nil || projected["schemaVersion"] != "4" || projected["compilerPolicy"] != "dreamecho.private_playtest.public_projection.v4" || projected["nextScene"].(map[string]any)["kind"] != "conditional_preview" || projected["nextScene"].(map[string]any)["title"] != "The garden at dawn" {
		t.Fatal("missing exact V4 source", string(p.JSON))
	}
	scenes := d["scenes"].([]any)
	d["scenes"] = []any{scenes[1], scenes[0]}
	again, e := dec.CompilePrivatePlaytest(marshal(t, d))
	if e != nil || !bytes.Equal(p.JSON, again.JSON) {
		t.Fatal("source array order replaced explicit entry identity", e)
	}
	owner, _, m, _, _ := playtestValueFixture(t)
	v, e := dec.SealPlaytestVersion(owner, m.Version.WorldVersionID, m.Version.ContentRevision, p)
	if e != nil || v.CompilerPolicy != "dreamecho.private_playtest.public_projection.v4" {
		t.Fatal("V4 source cannot seal", e)
	}
}
func TestContentTwoPublicScenesRejectForeignOrIncompleteTransitionBeforeSave(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	for name, mutate := range map[string]func(map[string]any){
		"foreign_target": func(d map[string]any) {
			d["scenes"].([]any)[0].(map[string]any)["authoredSceneTransitions"].([]any)[0].(map[string]any)["optionTargets"].([]any)[0].(map[string]any)["targetSceneId"] = "de_scene_22222222222222222222222222"
		},
		"wrong_entry": func(d map[string]any) { d["entrySceneId"] = "de_scene_22222222222222222222222222" },
		"missing_option": func(d map[string]any) {
			c := d["scenes"].([]any)[0].(map[string]any)["authoredSceneTransitions"].([]any)[0].(map[string]any)
			c["optionTargets"] = c["optionTargets"].([]any)[:1]
		},
		"reordered": func(d map[string]any) {
			c := d["scenes"].([]any)[0].(map[string]any)["authoredSceneTransitions"].([]any)[0].(map[string]any)
			o := c["optionTargets"].([]any)
			c["optionTargets"] = []any{o[1], o[0]}
		},
		"different_cast": func(d map[string]any) {
			d["scenes"].([]any)[1].(map[string]any)["characterIds"] = []any{"de_character_22222222222222222222222222"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := twoSceneDefinition()
			mutate(d)
			if got, e := dec.DecodeCreate(marshal(t, map[string]any{"definition": d, "locale": "en-US"})); e == nil || len(got.DefinitionJSON) != 0 {
				t.Fatal("invalid scene binding admitted or partially returned")
			}
			if got, e := dec.CompilePrivatePlaytest(marshal(t, d)); e == nil || len(got.JSON) != 0 {
				t.Fatal("invalid source compiled")
			}
		})
	}
}
