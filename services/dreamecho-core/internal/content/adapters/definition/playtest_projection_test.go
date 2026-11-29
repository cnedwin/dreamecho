package definition_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/platform/wire/generated"
)

func playtestDefinition() map[string]any {
	r := draftRequest()
	first, second := character(), character()
	second["characterId"] = "de_character_00000000000000000000000001"
	second["displayName"] = "岚星"
	second["publicDescription"] = "公开设定：观测站的向导。"
	sc := scene()
	sc["characterIds"] = []any{second["characterId"], first["characterId"]}
	content(r)["characters"] = []any{second, first}
	content(r)["scenes"] = []any{sc}
	return content(r)
}

// An independent allowlist oracle. With these string-only values and no HTML
// escapes, sorted-map encoding/json bytes are already JCS-compatible.
func expectedPlaytestProjection(d map[string]any) map[string]any {
	var first, second map[string]any
	for _, v := range d["characters"].([]any) {
		c := v.(map[string]any)
		out := map[string]any{"characterId": c["characterId"], "displayName": c["displayName"], "publicDescription": c["publicDescription"]}
		if c["characterId"] == id("character") {
			first = out
		} else {
			second = out
		}
	}
	sc := d["scenes"].([]any)[0].(map[string]any)
	return map[string]any{
		"schemaVersion": "1", "compilerPolicy": "dreamecho.private_playtest.public_projection.v1",
		"title": d["title"], "synopsis": d["synopsis"],
		"scene":      map[string]any{"sceneId": sc["sceneId"], "title": sc["title"]},
		"characters": []any{first, second},
		"compatibilityRequirements": map[string]any{
			"minReaderProtocol": "1", "presentationSchemaVersion": "1",
			"requiredCueKinds":                 []any{"scene", "dialogue", "expression", "gesture"},
			"decisionSemantics":                "core_validated_idempotent_v1",
			"approvedFallbackSemanticIdentity": generated.Static2DSemanticIdentity,
		},
	}
}

func TestPrivatePlaytestProjectionIsCanonicalPublicAndDeterministic(t *testing.T) {
	d := playtestDefinition()
	dec := definition.NewDecoder(contractValidator(t))
	raw := marshal(t, d)
	result, err := dec.CompilePrivatePlaytest(raw)
	if err != nil {
		t.Fatal(err)
	}
	expected := marshal(t, expectedPlaytestProjection(d))
	if !bytes.Equal(result.JSON, expected) {
		t.Fatalf("projection differs from exact public allowlist: %s", result.JSON)
	}
	h := sha256.Sum256(expected)
	if result.ProjectionHash != "sha256:"+hex.EncodeToString(h[:]) || result.SceneID != id("scene") || len(result.CharacterIDs) != 2 || result.CharacterIDs[0] != id("character") || result.CharacterIDs[1] != "de_character_00000000000000000000000001" {
		t.Fatal("wrong bytes/hash/scene/cast binding", result)
	}
	if !bytes.Equal(result.CompatibilityJSON, marshal(t, expectedPlaytestProjection(d)["compatibilityRequirements"])) {
		t.Fatal("compiled capabilities differ")
	}
	var pretty bytes.Buffer
	if err = json.Indent(&pretty, raw, "", "  "); err != nil {
		t.Fatal(err)
	}
	equivalent, e := dec.CompilePrivatePlaytest(pretty.Bytes())
	if e != nil || !bytes.Equal(equivalent.JSON, result.JSON) || equivalent.ProjectionHash != result.ProjectionHash {
		t.Fatal("formatting changed identity", e)
	}
	cast := d["characters"].([]any)
	d["characters"] = []any{cast[1], cast[0]}
	reordered, e := dec.CompilePrivatePlaytest(marshal(t, d))
	if e != nil || !bytes.Equal(reordered.JSON, result.JSON) {
		t.Fatal("source array order changed deterministic public cast", e)
	}
	for n := range raw {
		raw[n] = 'x'
	}
	if !bytes.Equal(result.JSON, expected) {
		t.Fatal("caller mutation changed compiled projection")
	}
}

func TestPrivatePlaytestProjectionRequiresBoundedSupportedTopology(t *testing.T) {
	cases := map[string]func(map[string]any){
		"one actor": func(d map[string]any) { d["characters"] = d["characters"].([]any)[:1] },
		"third actor": func(d map[string]any) {
			c := character()
			c["characterId"] = "de_character_00000000000000000000000002"
			d["characters"] = append(d["characters"].([]any), c)
		},
		"no scene": func(d map[string]any) { d["scenes"] = []any{} },
		"two scenes": func(d map[string]any) {
			s := scene()
			s["sceneId"] = "de_scene_00000000000000000000000001"
			d["scenes"] = append(d["scenes"].([]any), s)
		},
		"missing participant": func(d map[string]any) {
			d["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{id("character")}
		},
		"duplicate participant": func(d map[string]any) {
			d["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{id("character"), id("character")}
		},
		"duplicate actor": func(d map[string]any) { d["characters"].([]any)[0].(map[string]any)["characterId"] = id("character") },
		"unknown fallback": func(d map[string]any) {
			d["compatibilityRequirements"].(map[string]any)["approvedFallbackSemanticIdentity"] = sampleHash
		},
		"missing dialogue capability": func(d map[string]any) {
			d["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []any{"scene"}
		},
		"media cue": func(d map[string]any) {
			d["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []any{"scene", "dialogue", "voice"}
		},
		"nonzero source seal": func(d map[string]any) { d["sourceManifest"].(map[string]any)["manifestHash"] = sampleHash },
		"nonzero governance": func(d map[string]any) {
			d["assetManifest"].(map[string]any)["governanceRevision"].(map[string]any)["sourceEpoch"] = 1
		},
	}
	dec := definition.NewDecoder(contractValidator(t))
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			d := playtestDefinition()
			mutate(d)
			result, err := dec.CompilePrivatePlaytest(marshal(t, d))
			if err == nil || len(result.JSON) != 0 || result.ProjectionHash != "" || len(result.CharacterIDs) != 0 {
				t.Fatalf("unsupported source returned projection: %+v %v", result, err)
			}
		})
	}
}

func TestPrivatePlaytestProjectionRejectsKnowledgeInsteadOfDroppingIt(t *testing.T) {
	d := playtestDefinition()
	source := map[string]any{"sourceId": id("source"), "sourceRevision": 1, "contentHash": sampleHash, "governanceRevision": zeroGovernance()}
	d["characters"].([]any)[0].(map[string]any)["initialKnowledgeSources"] = []any{source}
	raw := marshal(t, d)
	if err := contractValidator(t).Validate("#/$defs/ContentDefinition", raw); err != nil {
		t.Fatal("fixture failed schema", err)
	}
	got, err := definition.NewDecoder(contractValidator(t)).CompilePrivatePlaytest(raw)
	if !errors.Is(err, domain.ErrUnsupportedDraft) || len(got.JSON) != 0 {
		t.Fatal("knowledge filtered instead of rejected", err)
	}
}

func TestPrivatePlaytestProjectionByteBudgetRejectsWholeBody(t *testing.T) {
	dec := definition.NewDecoder(contractValidator(t))
	for _, limit := range []int{65536, 65537} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			d := playtestDefinition()
			d["synopsis"] = strings.Repeat("😀", 8192)
			d["characters"].([]any)[1].(map[string]any)["publicDescription"] = strings.Repeat("😀", 4096)
			second := d["characters"].([]any)[0].(map[string]any)
			second["publicDescription"] = ""
			budget := limit - len(marshal(t, expectedPlaytestProjection(d)))
			second["publicDescription"] = strings.Repeat("😀", budget/4) + strings.Repeat("a", budget%4)
			if length := len(marshal(t, expectedPlaytestProjection(d))); length != limit {
				t.Fatalf("wrong byte boundary: %d", length)
			}
			raw := marshal(t, d)
			if err := contractValidator(t).Validate("#/$defs/ContentDefinition", raw); err != nil {
				t.Fatal("budget fixture not legal", err)
			}
			got, err := dec.CompilePrivatePlaytest(raw)
			if limit == 65536 {
				if err != nil || len(got.JSON) != limit {
					t.Fatal("exact boundary rejected", len(got.JSON), err)
				}
			} else if err == nil || len(got.JSON) != 0 || got.ProjectionHash != "" {
				t.Fatal("oversize truncated or returned", len(got.JSON), err)
			}
		})
	}
}

func TestPrivatePlaytestProjectionMalformedInputAndMissingValidatorFailClosed(t *testing.T) {
	raw := marshal(t, playtestDefinition())
	unknown := playtestDefinition()
	unknown["systemPrompt"] = "escape public scope"
	duplicate := bytes.Replace(raw, []byte("\"schemaVersion\":\"1\""), []byte("\"schemaVersion\":\"1\",\"schemaVersion\":\"1\""), 1)
	bad := [][]byte{nil, []byte("{}"), append(bytes.Clone(raw), raw...), marshal(t, unknown), bytes.Replace(raw, []byte("Original private narrative."), []byte{0xff}, 1), duplicate}
	dec := definition.NewDecoder(contractValidator(t))
	for n, value := range bad {
		got, err := dec.CompilePrivatePlaytest(value)
		if err == nil || len(got.JSON) != 0 || got.ProjectionHash != "" {
			t.Fatalf("malformed %d returned projection: %+v %v", n, got, err)
		}
	}
	for _, dec = range []*definition.Decoder{nil, definition.NewDecoder(nil)} {
		got, err := dec.CompilePrivatePlaytest(raw)
		if err == nil || len(got.JSON) != 0 {
			t.Fatal("missing validator returned projection", err)
		}
	}
}

func TestPrivatePlaytestProjectionEquivalentNumericZerosKeepIdentity(t *testing.T) {
	d := playtestDefinition()
	raw := marshal(t, d)
	alternate := bytes.ReplaceAll(raw, []byte(":0"), []byte(":0.0"))
	validator := contractValidator(t)
	if err := validator.Validate("#/$defs/ContentDefinition", alternate); err != nil {
		t.Fatal("equivalent numeric source is not schema legal", err)
	}
	compiler := definition.NewDecoder(validator)
	original, err := compiler.CompilePrivatePlaytest(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := compiler.CompilePrivatePlaytest(alternate)
	if err != nil || !bytes.Equal(got.JSON, original.JSON) || got.ProjectionHash != original.ProjectionHash {
		t.Fatal("equivalent numeric governance split public projection identity", err)
	}
}

func assertNoPlaytestProjection(t *testing.T, got domain.PlaytestProjection) {
	t.Helper()
	if len(got.JSON) != 0 || got.ProjectionHash != "" || got.SceneID != "" || len(got.CharacterIDs) != 0 || len(got.CompatibilityJSON) != 0 {
		t.Fatalf("rejected source returned a partial projection: %+v", got)
	}
}

func TestPrivatePlaytestProjectionRejectsEveryUnsupportedDependencyWhole(t *testing.T) {
	validator := contractValidator(t)
	compiler := definition.NewDecoder(validator)
	source := map[string]any{"sourceId": id("source"), "sourceRevision": 1, "contentHash": sampleHash, "governanceRevision": zeroGovernance()}
	audience := map[string]any{"kind": "public_scene", "scope": map[string]any{"tenantId": id("tenant"), "instanceId": id("instance"), "branchId": id("branch")}, "sceneId": id("scene"), "participantCharacterIds": []any{id("character")}, "audienceRevision": 0}
	asset := map[string]any{"assetId": id("asset"), "assetVersion": 1, "objectVersionId": "original-object", "contentHash": sampleHash, "governanceRevision": zeroGovernance(), "licenseVersion": sampleHash, "audience": audience, "sourceManifest": map[string]any{"manifestHash": emptySourceSeal, "sources": []any{}, "governanceRevision": zeroGovernance()}}
	decision := map[string]any{"decisionPointId": id("decisionpoint"), "expectedWorldRevision": 0, "state": "available", "validUntil": "2030-01-01T00:00:00Z", "options": []any{map[string]any{"optionId": id("option"), "label": "Continue", "intent": map[string]any{"type": "say", "text": "Continue"}}}, "submissionRule": "core_validated_idempotent"}
	cases := map[string]func(map[string]any){
		"source manifest": func(d map[string]any) { d["sourceManifest"].(map[string]any)["sources"] = []any{source} },
		"asset manifest":  func(d map[string]any) { d["assetManifest"].(map[string]any)["assets"] = []any{asset} },
		"initial knowledge": func(d map[string]any) {
			d["characters"].([]any)[0].(map[string]any)["initialKnowledgeSources"] = []any{source}
		},
		"avatar":           func(d map[string]any) { d["characters"].([]any)[0].(map[string]any)["avatarAsset"] = asset },
		"background":       func(d map[string]any) { d["scenes"].([]any)[0].(map[string]any)["background"] = asset },
		"runtime decision": func(d map[string]any) { d["scenes"].([]any)[0].(map[string]any)["decisionPoints"] = []any{decision} },
		"foreign participant": func(d map[string]any) {
			d["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{id("character"), "de_character_00000000000000000000000002"}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			d := playtestDefinition()
			mutate(d)
			raw := marshal(t, d)
			if err := validator.Validate("#/$defs/ContentDefinition", raw); err != nil {
				t.Fatal("semantic rejection fixture failed canonical schema", err)
			}
			got, err := compiler.CompilePrivatePlaytest(raw)
			if err == nil {
				t.Fatal("unsupported source dependency was accepted")
			}
			assertNoPlaytestProjection(t, got)
		})
	}
}

func TestPrivatePlaytestProjectionNeverTreatsDeclaredAssetReferenceAsAuthority(t *testing.T) {
	d := playtestDefinition()
	compiler := definition.NewDecoder(contractValidator(t))
	original, err := compiler.CompilePrivatePlaytest(marshal(t, d))
	if err != nil {
		t.Fatal(err)
	}
	d["characterReferences"] = []any{map[string]any{"characterId": id("character"), "characterAssetId": id("characterasset"), "revision": 1, "contentHash": sampleHash}}
	got, err := compiler.CompilePrivatePlaytest(marshal(t, d))
	if err != nil || !bytes.Equal(got.JSON, original.JSON) || got.ProjectionHash != original.ProjectionHash {
		t.Fatal("reference declaration changed the public candidate", err)
	}
	var projection map[string]any
	if err = json.Unmarshal(got.JSON, &projection); err != nil {
		t.Fatal(err)
	}
	if _, found := projection["characterReferences"]; found {
		t.Fatal("author declaration leaked into public authority projection")
	}
	// Equal public bytes do not imply equal Content version or permission. Grant
	// issuance must resolve the exact immutable owner/package/revision lineage.
}
