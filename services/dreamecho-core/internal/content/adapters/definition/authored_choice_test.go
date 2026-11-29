package definition_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

const authoredPolicyV2 = "dreamecho.private_playtest.public_projection.v2"

func authoredChoice() map[string]any {
	return map[string]any{"schemaVersion": "1", "decisionPointId": id("decisionpoint"), "options": []any{
		map[string]any{"optionId": "de_option_00000000000000000000000001", "label": "  海边 e\u0301 🌌 <>&\n"},
		map[string]any{"optionId": id("option"), "label": "向山上走 é"},
	}}
}

func authoredDefinition() map[string]any {
	d := playtestDefinition()
	d["scenes"].([]any)[0].(map[string]any)["authoredChoices"] = []any{authoredChoice()}
	d["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []any{"scene", "dialogue", "interaction"}
	return d
}

func expectedAuthoredProjection(d map[string]any) map[string]any {
	p := expectedPlaytestProjection(d)
	p["schemaVersion"], p["compilerPolicy"] = "2", authoredPolicyV2
	p["scene"].(map[string]any)["authoredChoices"] = d["scenes"].([]any)[0].(map[string]any)["authoredChoices"]
	p["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []any{"scene", "dialogue", "expression", "gesture", "interaction"}
	return p
}

func canonicalChoiceBytes(t *testing.T, value any) []byte {
	t.Helper()
	b, err := jsoncanonicalizer.Transform(marshal(t, value))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestContentAuthoredChoiceSavePreservesOptionalBytesAndAuthorOrder(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	var previousHash string
	for _, kind := range []string{"omitted", "empty", "populated"} {
		t.Run(kind, func(t *testing.T) {
			d := playtestDefinition()
			if kind == "empty" {
				d["scenes"].([]any)[0].(map[string]any)["authoredChoices"] = []any{}
			}
			if kind == "populated" {
				d = authoredDefinition()
			}
			request := map[string]any{"definition": d, "locale": "zh-CN"}
			got, err := dec.DecodeCreate(marshal(t, request))
			if err != nil || !bytes.Equal(got.DefinitionJSON, canonicalChoiceBytes(t, d)) {
				t.Fatalf("saved bytes changed for %s: %v", kind, err)
			}
			if previousHash == got.ContentHash {
				t.Fatal("omission/empty/populated lost source identity")
			}
			previousHash = got.ContentHash
			if kind == "populated" {
				var body map[string]any
				if json.Unmarshal(got.DefinitionJSON, &body) != nil {
					t.Fatal("bad saved JSON")
				}
				options := body["scenes"].([]any)[0].(map[string]any)["authoredChoices"].([]any)[0].(map[string]any)["options"].([]any)
				if options[0].(map[string]any)["label"] != "  海边 e\u0301 🌌 <>&\n" || options[0].(map[string]any)["optionId"] != "de_option_00000000000000000000000001" {
					t.Fatal("label/order normalized")
				}
			}
		})
	}
}

func TestContentAuthoredChoiceSaveRejectsSemanticIDsAndBlankLabelsWhole(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	for name, mutate := range map[string]func(map[string]any){
		"blank": func(c map[string]any) { c["options"].([]any)[0].(map[string]any)["label"] = " \t\n\u2003" },
		"duplicate_option": func(c map[string]any) {
			c["options"].([]any)[1].(map[string]any)["optionId"] = c["options"].([]any)[0].(map[string]any)["optionId"]
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := authoredDefinition()
			mutate(d["scenes"].([]any)[0].(map[string]any)["authoredChoices"].([]any)[0].(map[string]any))
			got, err := dec.DecodeCreate(marshal(t, map[string]any{"definition": d, "locale": "en-US"}))
			if !errors.Is(err, domain.ErrInvalid) || len(got.DefinitionJSON) != 0 {
				t.Fatal("semantic invalid accepted or partial", err)
			}
		})
	}
	for _, duplicate := range []string{"decision", "option"} {
		t.Run("cross_scene_"+duplicate, func(t *testing.T) {
			d := authoredDefinition()
			s := scene()
			s["sceneId"] = "de_scene_00000000000000000000000001"
			choice := authoredChoice()
			if duplicate == "decision" {
				choice["options"].([]any)[0].(map[string]any)["optionId"] = "de_option_00000000000000000000000002"
				choice["options"].([]any)[1].(map[string]any)["optionId"] = "de_option_00000000000000000000000003"
			} else {
				choice["decisionPointId"] = "de_decisionpoint_00000000000000000000000001"
			}
			s["authoredChoices"] = []any{choice}
			d["scenes"] = append(d["scenes"].([]any), s)
			got, err := dec.DecodeCreate(marshal(t, map[string]any{"definition": d, "locale": "en-US"}))
			if !errors.Is(err, domain.ErrInvalid) || len(got.DefinitionJSON) != 0 {
				t.Fatal("cross-scene duplicate accepted", err)
			}
		})
	}
}

func TestContentAuthoredChoiceSaveDoesNotImposePrivateCompilerTopology(t *testing.T) {
	d := authoredDefinition()
	s := scene()
	s["sceneId"] = "de_scene_00000000000000000000000001"
	c := authoredChoice()
	c["decisionPointId"] = "de_decisionpoint_00000000000000000000000001"
	for n, o := range c["options"].([]any) {
		o.(map[string]any)["optionId"] = fmt.Sprintf("de_option_%026d", n+2)
	}
	s["authoredChoices"] = []any{c}
	d["scenes"] = append(d["scenes"].([]any), s)
	dec := definition.NewDecoder(contractValidator(t))
	if _, err := dec.DecodeCreate(marshal(t, map[string]any{"definition": d, "locale": "en-US"})); err != nil {
		t.Fatal("save wrongly restricted to private one-scene lane", err)
	}
	p, err := dec.CompilePrivatePlaytest(marshal(t, d))
	if !errors.Is(err, domain.ErrUnsupportedDraft) {
		t.Fatal("private compiler accepted multiscene choice", err)
	}
	assertNoPlaytestProjection(t, p)
}

func TestPrivateAuthoredChoiceProjectionMatchesIndependentContractGolden(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/policies/PrivateAuthoredChoiceGoldenCorpus.json"))
	if err != nil {
		t.Fatal(err)
	}
	var gold struct {
		AuthorCreateRequest                                                                 struct{ Definition json.RawMessage }
		ExpectedProjectionV2                                                                json.RawMessage
		ExpectedProjectionHash, ExpectedCastHash, ExpectedCapabilityHash, SourceContentHash string
	}
	if json.Unmarshal(raw, &gold) != nil {
		t.Fatal("bad golden")
	}
	dec := definition.NewDecoder(contractValidator(t))
	p, err := dec.CompilePrivatePlaytest(gold.AuthorCreateRequest.Definition)
	if err != nil {
		t.Fatal("supported authored choice rejected", err)
	}
	want, err := jsoncanonicalizer.Transform(gold.ExpectedProjectionV2)
	if err != nil || !bytes.Equal(p.JSON, want) || p.ProjectionHash != gold.ExpectedProjectionHash {
		t.Fatal("projection differs from independent golden", err)
	}
	owner, viewer, m, _, _ := playtestValueFixture(t)
	v, err := dec.SealPlaytestVersion(owner, m.Version.WorldVersionID, m.Version.ContentRevision, p)
	if err != nil || v.CompilerPolicy != authoredPolicyV2 || v.CastHash != gold.ExpectedCastHash || v.CapabilityHash != gold.ExpectedCapabilityHash {
		t.Fatal("V2 version seal differs", v, err)
	}
	m.Version = v
	if tag, err := dec.PlaytestGrantETag(owner, viewer, m, 1); err != nil || tag == "" {
		t.Fatal("V2 grant metadata not sealable", err)
	}
}

func TestPrivateAuthoredChoiceProjectionRequiresExactSupportedCapabilities(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	for name, cues := range map[string][]any{"no_interaction": {"scene", "dialogue"}, "no_scene": {"dialogue", "interaction"}, "no_dialogue": {"scene", "interaction"}, "voice": {"scene", "dialogue", "interaction", "voice"}} {
		t.Run(name, func(t *testing.T) {
			d := authoredDefinition()
			d["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = cues
			p, err := dec.CompilePrivatePlaytest(marshal(t, d))
			if err == nil {
				t.Fatal("unsupported capabilities accepted")
			}
			assertNoPlaytestProjection(t, p)
		})
	}
	d := authoredDefinition()
	d["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []any{"gesture", "interaction", "scene", "expression", "dialogue"}
	p, err := dec.CompilePrivatePlaytest(marshal(t, d))
	if err != nil || !bytes.Equal(p.JSON, canonicalChoiceBytes(t, expectedAuthoredProjection(d))) {
		t.Fatal("legal source capability order changed compiled policy", err)
	}
}

func TestPrivateAuthoredChoiceProjectionPreservesOptionsAndChangesIdentity(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	d := authoredDefinition()
	p, err := dec.CompilePrivatePlaytest(marshal(t, d))
	if err != nil {
		t.Fatal(err)
	}
	choice := d["scenes"].([]any)[0].(map[string]any)["authoredChoices"].([]any)[0].(map[string]any)
	opts := choice["options"].([]any)
	choice["options"] = []any{opts[1], opts[0]}
	q, err := dec.CompilePrivatePlaytest(marshal(t, d))
	if err != nil || q.ProjectionHash == p.ProjectionHash || !bytes.Equal(q.JSON, canonicalChoiceBytes(t, expectedAuthoredProjection(d))) {
		t.Fatal("author option order lost", err)
	}
	opts[0].(map[string]any)["label"] = "  海边 é 🌌 <>&\n"
	r, err := dec.CompilePrivatePlaytest(marshal(t, d))
	if err != nil || r.ProjectionHash == q.ProjectionHash {
		t.Fatal("distinct composed label lost", err)
	}
}

func TestPrivateAuthoredChoiceProjectionKeepsExistingWholeByteBudget(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	for _, limit := range []int{65536, 65537} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			d := authoredDefinition()
			d["synopsis"] = strings.Repeat("😀", 8192)
			d["characters"].([]any)[1].(map[string]any)["publicDescription"] = strings.Repeat("😀", 4096)
			c := d["characters"].([]any)[0].(map[string]any)
			c["publicDescription"] = ""
			n := limit - len(canonicalChoiceBytes(t, expectedAuthoredProjection(d)))
			c["publicDescription"] = strings.Repeat("😀", n/4) + strings.Repeat("a", n%4)
			if len(canonicalChoiceBytes(t, expectedAuthoredProjection(d))) != limit {
				t.Fatal("wrong boundary fixture")
			}
			p, err := dec.CompilePrivatePlaytest(marshal(t, d))
			if limit == 65536 {
				if err != nil || len(p.JSON) != limit {
					t.Fatal("inclusive V2 budget rejected", err)
				}
			} else {
				if err == nil {
					t.Fatal("oversize V2 accepted")
				}
				assertNoPlaytestProjection(t, p)
			}
		})
	}
}

func TestPrivateAuthoredChoiceSealRejectsCoherentSemanticForgery(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	owner, _, m, _, _ := playtestValueFixture(t)
	for name, mutate := range map[string]func(map[string]any){"blank": func(c map[string]any) { c["options"].([]any)[0].(map[string]any)["label"] = " \u2003" }, "duplicate": func(c map[string]any) {
		c["options"].([]any)[1].(map[string]any)["optionId"] = c["options"].([]any)[0].(map[string]any)["optionId"]
	}} {
		t.Run(name, func(t *testing.T) {
			d := authoredDefinition()
			p := expectedAuthoredProjection(d)
			mutate(p["scene"].(map[string]any)["authoredChoices"].([]any)[0].(map[string]any))
			b := canonicalChoiceBytes(t, p)
			h, _ := wire.CanonicalHash(b)
			candidate := domain.PlaytestProjection{JSON: b, ProjectionHash: h, SceneID: id("scene"), CharacterIDs: []string{id("character"), "de_character_00000000000000000000000001"}, CompatibilityJSON: canonicalChoiceBytes(t, p["compatibilityRequirements"])}
			if got, err := dec.SealPlaytestVersion(owner, m.Version.WorldVersionID, m.Version.ContentRevision, candidate); err == nil || got != (domain.PlaytestVersionMetadata{}) {
				t.Fatal("coherent invalid template became sealed version", err)
			}
		})
	}
}

func TestContentAuthoredChoiceMalformedScalarAndLifecycleAreNotFiltered(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	for _, field := range []string{"prompt", "intent", "state", "validUntil", "effects", "nextSceneId"} {
		t.Run(field, func(t *testing.T) {
			d := authoredDefinition()
			c := d["scenes"].([]any)[0].(map[string]any)["authoredChoices"].([]any)[0].(map[string]any)
			c[field] = "forbidden"
			if got, err := dec.DecodeCreate(marshal(t, map[string]any{"definition": d, "locale": "en-US"})); err == nil || len(got.DefinitionJSON) > 0 {
				t.Fatal("forbidden member filtered/accepted")
			}
		})
	}
	d := authoredDefinition()
	raw := marshal(t, map[string]any{"definition": d, "locale": "en-US"})
	for _, bad := range [][]byte{bytes.Replace(raw, []byte("向山上走 é"), []byte(`\ud800`), 1), bytes.Replace(raw, []byte("向山上走 é"), []byte{0xff}, 1)} {
		if got, err := dec.DecodeCreate(bad); err == nil || len(got.DefinitionJSON) > 0 {
			t.Fatal("invalid Unicode scalar admitted")
		}
	}
}

func TestPrivateAuthoredChoiceOmittedAndEmptyStayExactV1(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	d := playtestDefinition()
	p, err := dec.CompilePrivatePlaytest(marshal(t, d))
	if err != nil {
		t.Fatal(err)
	}
	d["scenes"].([]any)[0].(map[string]any)["authoredChoices"] = []any{}
	q, err := dec.CompilePrivatePlaytest(marshal(t, d))
	if err != nil || !bytes.Equal(p.JSON, q.JSON) || p.ProjectionHash != q.ProjectionHash || !bytes.Equal(p.CompatibilityJSON, q.CompatibilityJSON) {
		t.Fatal("no-choice V1 bytes changed", err)
	}
}
