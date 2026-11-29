package definition_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/platform/wire"
)

func characterV3Fixture() map[string]any {
	v := characterV2Fixture()
	v["schemaVersion"] = "3"
	p := part(v, "profile")
	p["apparentAge"], p["isHuman"], p["occupationEnglish"] = -2147483648, false, " PRIVATE_OCCUPATION_EN\n星际领航员😀\t "
	p = part(v, "portrayal")
	p["intimacyLevel"], p["relationshipMode"], p["narrativeMode"] = "PRIVATE_INTIMACY\n声明", "", nil
	p = part(v, "media", "voice")
	p["binding"] = map[string]any{"kind": "clone_material", "materialKey": "clone", "label": "仅作者声明"}
	p["auditionLanguageKey"] = " PRIVATE_AUDITION_LANGUAGE/zh-Hans "
	part(v, "creation", "image")["stylePromptVariants"] = []any{
		map[string]any{"styleKey": "", "prompt": "PRIVATE_EMPTY_STYLE"},
		map[string]any{"styleKey": " ", "prompt": "PRIVATE_LITERAL_SPACE_STYLE"},
		map[string]any{"styleKey": "é", "prompt": "PRIVATE_COMPOSED_STYLE"},
		map[string]any{"styleKey": "e\u0301", "prompt": "PRIVATE_DECOMPOSED_STYLE"},
	}
	return v
}

func TestCharacterCardV3RetainsEightSourceDeclarationsAndOriginalIdentity(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	v := characterV3Fixture()
	got, e := d.DecodeCharacterCreate(characterV2Request(t, v))
	if e != nil || !bytes.Equal(got.DefinitionJSON, marshal(t, v)) {
		t.Fatal("complete V3 author declarations were rejected, dropped or normalized", e)
	}
	wantHash, _ := wire.CanonicalHash(marshal(t, v))
	if got.ContentHash != wantHash {
		t.Fatal("V3 identity did not bind the complete original body")
	}
	changes := map[string]func(map[string]any){
		"apparent age zero":              func(v map[string]any) { part(v, "profile")["apparentAge"] = 0 },
		"apparent age max":               func(v map[string]any) { part(v, "profile")["apparentAge"] = 2147483647 },
		"apparent age null":              func(v map[string]any) { part(v, "profile")["apparentAge"] = nil },
		"human true":                     func(v map[string]any) { part(v, "profile")["isHuman"] = true },
		"human null":                     func(v map[string]any) { part(v, "profile")["isHuman"] = nil },
		"occupation null":                func(v map[string]any) { part(v, "profile")["occupationEnglish"] = nil },
		"occupation empty":               func(v map[string]any) { part(v, "profile")["occupationEnglish"] = "" },
		"intimacy null":                  func(v map[string]any) { part(v, "portrayal")["intimacyLevel"] = nil },
		"relationship whitespace":        func(v map[string]any) { part(v, "portrayal")["relationshipMode"] = " \n\t " },
		"narrative empty":                func(v map[string]any) { part(v, "portrayal")["narrativeMode"] = "" },
		"language null":                  func(v map[string]any) { part(v, "media", "voice")["auditionLanguageKey"] = nil },
		"language without voice binding": func(v map[string]any) { part(v, "media", "voice")["binding"] = nil },
		"empty variants":                 func(v map[string]any) { part(v, "creation", "image")["stylePromptVariants"] = []any{} },
		"variant differs from main prompt": func(v map[string]any) {
			firstPart(part(v, "creation", "image"), "stylePromptVariants")["prompt"] = "PRIVATE_DIFFERENT_VARIANT\n😀"
		},
		"exact style key scalar bound": func(v map[string]any) {
			firstPart(part(v, "creation", "image"), "stylePromptVariants")["styleKey"] = strings.Repeat("😀", 256)
		},
		"exact occupation scalar bound": func(v map[string]any) { part(v, "profile")["occupationEnglish"] = strings.Repeat("😀", 20000) },
		"exact language scalar bound":   func(v map[string]any) { part(v, "media", "voice")["auditionLanguageKey"] = strings.Repeat("😀", 256) },
		"all 64 style variants": func(v map[string]any) {
			items := make([]any, 64)
			for n := range items {
				items[n] = map[string]any{"styleKey": fmt.Sprint(n), "prompt": " " + fmt.Sprint(n)}
			}
			part(v, "creation", "image")["stylePromptVariants"] = items
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			v := characterV3Fixture()
			change(v)
			next, e := d.DecodeCharacterCreate(characterV2Request(t, v))
			if e != nil || !bytes.Equal(next.DefinitionJSON, marshal(t, v)) || next.ContentHash == got.ContentHash || next.RequestFingerprint == got.RequestFingerprint {
				t.Fatal("distinct V3 value was coerced, defaulted, dropped or not hashed", e)
			}
		})
	}
}

func TestCharacterCardV3RejectsMixedMissingDuplicateAndInvalidSourceValuesWhole(t *testing.T) {
	cases := map[string]func(map[string]any){
		"V3 additions in V2":      func(v map[string]any) { v["schemaVersion"] = "2" },
		"human numeric zero":      func(v map[string]any) { part(v, "profile")["isHuman"] = 0 },
		"human string false":      func(v map[string]any) { part(v, "profile")["isHuman"] = "false" },
		"age string":              func(v map[string]any) { part(v, "profile")["apparentAge"] = "0" },
		"age above int32":         func(v map[string]any) { part(v, "profile")["apparentAge"] = int64(2147483648) },
		"age below int32":         func(v map[string]any) { part(v, "profile")["apparentAge"] = int64(-2147483649) },
		"age fractional":          func(v map[string]any) { part(v, "profile")["apparentAge"] = 1.5 },
		"occupation wrong type":   func(v map[string]any) { part(v, "profile")["occupationEnglish"] = false },
		"occupation max plus one": func(v map[string]any) { part(v, "profile")["occupationEnglish"] = strings.Repeat("界", 20001) },
		"narrative control":       func(v map[string]any) { part(v, "portrayal")["narrativeMode"] = "bad\u007f" },
		"intimacy control":        func(v map[string]any) { part(v, "portrayal")["intimacyLevel"] = "bad\u0001" },
		"relationship wrong type": func(v map[string]any) { part(v, "portrayal")["relationshipMode"] = 0 },
		"language newline":        func(v map[string]any) { part(v, "media", "voice")["auditionLanguageKey"] = "zh\nCN" },
		"language tab":            func(v map[string]any) { part(v, "media", "voice")["auditionLanguageKey"] = "zh\tCN" },
		"language max plus one":   func(v map[string]any) { part(v, "media", "voice")["auditionLanguageKey"] = strings.Repeat("界", 257) },
		"variants null":           func(v map[string]any) { part(v, "creation", "image")["stylePromptVariants"] = nil },
		"duplicate empty style key different prompts": func(v map[string]any) {
			part(v, "creation", "image")["stylePromptVariants"] = []any{map[string]any{"styleKey": "", "prompt": "first"}, map[string]any{"styleKey": "", "prompt": "different"}}
		},
		"duplicate nonempty style key": func(v map[string]any) {
			part(v, "creation", "image")["stylePromptVariants"] = []any{map[string]any{"styleKey": "水彩", "prompt": "first"}, map[string]any{"styleKey": "水彩", "prompt": "second"}}
		},
		"style key newline": func(v map[string]any) {
			firstPart(part(v, "creation", "image"), "stylePromptVariants")["styleKey"] = "a\nb"
		},
		"style key max plus one": func(v map[string]any) {
			firstPart(part(v, "creation", "image"), "stylePromptVariants")["styleKey"] = strings.Repeat("x", 257)
		},
		"variant extra system field": func(v map[string]any) {
			firstPart(part(v, "creation", "image"), "stylePromptVariants")["requestId"] = "forged"
		},
		"variant prompt null":    func(v map[string]any) { firstPart(part(v, "creation", "image"), "stylePromptVariants")["prompt"] = nil },
		"variant prompt numeric": func(v map[string]any) { firstPart(part(v, "creation", "image"), "stylePromptVariants")["prompt"] = 0 },
		"65 variants": func(v map[string]any) {
			items := make([]any, 65)
			for n := range items {
				items[n] = map[string]any{"styleKey": fmt.Sprint(n), "prompt": ""}
			}
			part(v, "creation", "image")["stylePromptVariants"] = items
		},
		"existing reference mismatch": func(v map[string]any) { part(v, "media")["portraitMaterialKey"] = "speech" },
	}
	for _, path := range [][]string{{"profile", "apparentAge"}, {"profile", "isHuman"}, {"profile", "occupationEnglish"}, {"portrayal", "intimacyLevel"}, {"portrayal", "relationshipMode"}, {"portrayal", "narrativeMode"}, {"media", "voice", "auditionLanguageKey"}, {"creation", "image", "stylePromptVariants"}} {
		path := path
		cases["missing "+strings.Join(path, ".")] = func(v map[string]any) { delete(part(v, path[:len(path)-1]...), path[len(path)-1]) }
	}
	d := definition.NewDecoder(contractValidator(t))
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := characterV3Fixture()
			change(v)
			got, e := d.DecodeCharacterCreate(characterV2Request(t, v))
			if !errors.Is(e, domain.ErrInvalid) || len(got.DefinitionJSON) > 0 || got.ContentHash != "" || got.RequestFingerprint != "" {
				t.Fatal("invalid V3 emitted partial body or original identity", e)
			}
		})
	}
}

func TestCharacterCardV3RawInt32AndUnicodeAdmissionPrecedeCanonicalization(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	raw := characterV2Request(t, characterV3Fixture())
	for _, number := range []string{"2147483647.0000000001", "-2147483648.0000000001", "0.0000000000000000001", "1e10000"} {
		t.Run(number, func(t *testing.T) {
			bad := bytes.Replace(raw, []byte(`"apparentAge":-2147483648`), []byte(`"apparentAge":`+number), 1)
			if bytes.Equal(raw, bad) {
				t.Fatal("raw number was not replaced")
			}
			if got, e := d.DecodeCharacterCreate(bad); e == nil || len(got.DefinitionJSON) > 0 {
				t.Fatal("original int32 number rounded into admission", e)
			}
		})
	}
	v := characterV3Fixture()
	part(v, "profile")["occupationEnglish"] = "REPLACE_BAD_SURROGATE"
	bad := bytes.Replace(characterV2Request(t, v), []byte("REPLACE_BAD_SURROGATE"), []byte(`\ud800`), 1)
	if got, e := d.DecodeCharacterCreate(bad); e == nil || len(got.DefinitionJSON) > 0 {
		t.Fatal("unpaired scalar entered V3", e)
	}
}

func TestCharacterCardV3WholeDefinitionBudgetRejectsWithoutDroppingVariants(t *testing.T) {
	v := characterV3Fixture()
	part(v, "profile")["occupationEnglish"] = strings.Repeat("x", 20000)
	for _, key := range []string{"intimacyLevel", "relationshipMode", "narrativeMode"} {
		part(v, "portrayal")[key] = strings.Repeat("x", 20000)
	}
	part(v, "creation", "image")["prompt"] = strings.Repeat("x", 20000)
	firstPart(part(v, "creation", "image"), "stylePromptVariants")["prompt"] = strings.Repeat("x", 20000)
	raw := characterV2Request(t, v)
	if len(raw) <= domain.MaxCharacterDefinitionBytes || len(raw) > domain.MaxCharacterRequestBytes {
		t.Fatal("not the independent definition limit", len(raw))
	}
	if got, e := definition.NewDecoder(contractValidator(t)).DecodeCharacterCreate(raw); e == nil || len(got.DefinitionJSON) > 0 {
		t.Fatal("oversize V3 body was truncated or partially admitted", e)
	}
	var request any
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("invalid fixture JSON")
	}
}
