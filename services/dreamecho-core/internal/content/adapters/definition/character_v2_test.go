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

func characterV2Fixture() map[string]any {
	binding := func() map[string]any {
		return map[string]any{"kind": "provider_declaration", "provider": "declared-provider", "catalogueKey": "voice-hint", "voiceKey": "unverified-voice", "label": "Author voice label", "language": "zh-CN"}
	}
	material := func(key, kind, name string) any {
		return map[string]any{"key": key, "kind": kind, "label": name, "locator": map[string]any{"kind": "https_url", "url": "https://materials.invalid/" + key}}
	}
	model := func() any {
		return map[string]any{"provider": "declared-provider", "catalogueKey": "model-hint", "model": "not-a-model-admission"}
	}
	return map[string]any{
		"schemaVersion": "2", "displayName": "澄月😀", "publicDescription": "A public observatory guide.", "tags": []any{"original", "星空"}, "extensions": []any{},
		"profile": map[string]any{"gender": "自述性别", "age": 32, "occupation": "观测员", "city": "月光港", "headline": "陪你看星星", "genreTags": []any{"科幻"}, "personalityTags": []any{"沉静"}},
		"portrayal": map[string]any{
			"backgroundStory": "PRIVATE_BACKGROUND\n过去的经历", "openingBackground": "开场前的公开候选背景", "speakingStyle": "轻声且具体", "boundaries": "PRIVATE_BOUNDARY：不要替玩家作决定", "relationshipSetting": "PRIVATE_RELATION：旧识", "characterNotes": "PRIVATE_NOTE",
			"openings": []any{map[string]any{"key": "welcome", "label": "观测站", "message": "欢迎回来。"}, map[string]any{"key": "alternate", "label": "另一开场", "message": "今天想看哪颗星？"}}, "defaultOpeningKey": "welcome",
			"dialogueExamples":      []any{map[string]any{"key": "example", "userText": "你在做什么？", "characterText": "我在记录星图。"}},
			"expressionPreferences": map[string]any{"enabled": true, "tone": map[string]any{"kind": "custom", "text": "PRIVATE_TONE：温暖但克制"}, "verbosity": map[string]any{"kind": "balanced"}, "helpStyle": map[string]any{"kind": "coaching"}, "expressionNotes": "PRIVATE_EXPRESSION", "languagePolicy": map[string]any{"kind": "fixed", "languageTag": "zh-CN"}},
		},
		"knowledge": map[string]any{"entries": []any{map[string]any{"key": "observatory", "keyword": "星图", "content": "PRIVATE_LORE：一条作者条件设定"}}},
		"media": map[string]any{
			"materials":           []any{material("portrait", "image", "立绘声明"), material("reference", "image", "参考声明"), material("motion", "video", "动态声明"), material("speech", "audio", "试听声明"), map[string]any{"key": "clone", "kind": "audio", "label": "克隆输入声明", "locator": map[string]any{"kind": "creator_upload_label", "label": "unregistered-upload-label"}}},
			"portraitMaterialKey": "portrait", "motionMaterialKey": "motion",
			"voice": map[string]any{"binding": binding(), "characteristics": "PRIVATE_VOICE：低沉音色", "ttsStyle": "PRIVATE_TTS：语气指令", "speed": 1.2,
				"dynamicSpeed": map[string]any{"enabled": true, "minimum": 0.95, "maximum": 1.2, "emotionOffsets": map[string]any{"angry": 0.1, "excited": 0.2, "teasing": 0.05, "daily": 0, "shy": -0.05, "gentle": -0.1, "storytelling": -0.15, "whisper": -0.2}},
				"performance":  map[string]any{"tone": "warm", "pace": "measured", "expressiveness": "subtle", "pauseStyle": "natural", "direction": map[string]any{"environment": "PRIVATE_ENV", "delivery": "PRIVATE_DELIVERY", "subtext": "PRIVATE_SUBTEXT"}},
				"samples":      []any{map[string]any{"key": "opening-sample", "scenario": "opening", "openingKey": "welcome", "label": "开场音频声明", "materialKey": "speech"}}, "defaultSampleKey": "opening-sample"},
		},
		"creation": map[string]any{
			"image":      map[string]any{"model": model(), "styleLabel": "私人画风", "prompt": "PRIVATE_IMAGE_PROMPT", "inputMaterialKey": "portrait", "referenceMaterialKeys": []any{"reference"}, "desiredCount": 2, "candidateMaterialKeys": []any{"portrait"}},
			"motion":     map[string]any{"model": model(), "prompt": "PRIVATE_MOTION_PROMPT", "firstFrameMaterialKey": "portrait", "referenceMaterialKeys": []any{"reference"}, "durationSeconds": 5, "candidateMaterialKeys": []any{"motion"}},
			"voiceClone": map[string]any{"sourceMaterialKeys": []any{"clone"}, "model": model(), "candidates": []any{map[string]any{"key": "clone-choice", "label": "作者候选", "binding": binding(), "sampleMaterialKey": "speech"}}},
			"auditions":  []any{map[string]any{"key": "audition", "scenario": "opening", "openingKey": "welcome", "binding": map[string]any{"kind": "clone_material", "materialKey": "clone", "label": "克隆素材声明"}, "text": "PRIVATE_AUDITION_TEXT", "language": "zh-CN", "style": "PRIVATE_AUDITION_STYLE", "speed": 1.2, "candidateMaterialKey": "speech"}},
		},
		"distribution": map[string]any{"usageScope": "both", "plannedVisibility": "private"},
	}
}

func characterV2Request(t *testing.T, body map[string]any) []byte {
	t.Helper()
	return marshal(t, map[string]any{"definition": body})
}
func part(v map[string]any, names ...string) map[string]any {
	for _, name := range names {
		v = v[name].(map[string]any)
	}
	return v
}
func firstPart(v map[string]any, name string) map[string]any {
	return v[name].([]any)[0].(map[string]any)
}

func TestCharacterCardV2RetainsCompleteDefinitionAndIdentity(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	card := characterV2Fixture()
	raw := characterV2Request(t, card)
	got, err := d.DecodeCharacterCreate(raw)
	if err != nil {
		t.Fatal("complete V2 author card rejected", err)
	}
	want := marshal(t, card)
	if !bytes.Equal(got.DefinitionJSON, want) {
		t.Fatal("private nested author data was filtered or rewritten")
	}
	hash, _ := wire.CanonicalHash(want)
	if got.ContentHash != hash {
		t.Fatal("hash did not bind the complete V2 body")
	}
	changed := characterV2Fixture()
	part(changed, "portrayal")["boundaries"] = "Changed PRIVATE_BOUNDARY"
	next, e := d.DecodeCharacterCreate(characterV2Request(t, changed))
	if e != nil || next.ContentHash == got.ContentHash || next.RequestFingerprint == got.RequestFingerprint {
		t.Fatal("private field did not bind original identity", e)
	}
	for n := range raw {
		raw[n] = 'x'
	}
	if !bytes.Equal(got.DefinitionJSON, want) {
		t.Fatal("caller bytes aliased saved canonical body")
	}
}

func TestCharacterCardV2RejectsSemanticSubstitutionsWhole(t *testing.T) {
	cases := map[string]func(map[string]any){
		"duplicate material key": func(v map[string]any) {
			m := part(v, "media")
			m["materials"] = append(m["materials"].([]any), m["materials"].([]any)[0])
		},
		"duplicate opening key": func(v map[string]any) {
			p := part(v, "portrayal")
			p["openings"].([]any)[1].(map[string]any)["key"] = "welcome"
		},
		"duplicate dialogue key": func(v map[string]any) {
			p := part(v, "portrayal")
			p["dialogueExamples"] = append(p["dialogueExamples"].([]any), p["dialogueExamples"].([]any)[0])
		},
		"duplicate knowledge key": func(v map[string]any) {
			p := part(v, "knowledge")
			p["entries"] = append(p["entries"].([]any), p["entries"].([]any)[0])
		},
		"duplicate sample key": func(v map[string]any) {
			p := part(v, "media", "voice")
			p["samples"] = append(p["samples"].([]any), p["samples"].([]any)[0])
		},
		"duplicate clone candidate key": func(v map[string]any) {
			p := part(v, "creation", "voiceClone")
			p["candidates"] = append(p["candidates"].([]any), p["candidates"].([]any)[0])
		},
		"duplicate audition key": func(v map[string]any) {
			p := part(v, "creation")
			p["auditions"] = append(p["auditions"].([]any), p["auditions"].([]any)[0])
		},
		"portrait missing":    func(v map[string]any) { part(v, "media")["portraitMaterialKey"] = "missing" },
		"portrait wrong kind": func(v map[string]any) { part(v, "media")["portraitMaterialKey"] = "speech" },
		"motion wrong kind":   func(v map[string]any) { part(v, "media")["motionMaterialKey"] = "portrait" },
		"voice clone binding wrong kind": func(v map[string]any) {
			part(v, "media", "voice")["binding"] = map[string]any{"kind": "clone_material", "materialKey": "portrait", "label": "wrong"}
		},
		"sample wrong kind":             func(v map[string]any) { firstPart(part(v, "media", "voice"), "samples")["materialKey"] = "portrait" },
		"image input wrong kind":        func(v map[string]any) { part(v, "creation", "image")["inputMaterialKey"] = "speech" },
		"image reference wrong kind":    func(v map[string]any) { part(v, "creation", "image")["referenceMaterialKeys"] = []any{"speech"} },
		"image candidate wrong kind":    func(v map[string]any) { part(v, "creation", "image")["candidateMaterialKeys"] = []any{"motion"} },
		"motion first frame wrong kind": func(v map[string]any) { part(v, "creation", "motion")["firstFrameMaterialKey"] = "motion" },
		"motion reference wrong kind":   func(v map[string]any) { part(v, "creation", "motion")["referenceMaterialKeys"] = []any{"speech"} },
		"motion candidate wrong kind":   func(v map[string]any) { part(v, "creation", "motion")["candidateMaterialKeys"] = []any{"portrait"} },
		"clone source wrong kind":       func(v map[string]any) { part(v, "creation", "voiceClone")["sourceMaterialKeys"] = []any{"portrait"} },
		"clone candidate binding wrong kind": func(v map[string]any) {
			firstPart(part(v, "creation", "voiceClone"), "candidates")["binding"] = map[string]any{"kind": "clone_material", "materialKey": "portrait", "label": "wrong"}
		},
		"clone candidate sample wrong kind": func(v map[string]any) {
			firstPart(part(v, "creation", "voiceClone"), "candidates")["sampleMaterialKey"] = "portrait"
		},
		"audition binding wrong kind": func(v map[string]any) {
			part(firstPart(part(v, "creation"), "auditions"), "binding")["materialKey"] = "portrait"
		},
		"audition candidate wrong kind": func(v map[string]any) {
			firstPart(part(v, "creation"), "auditions")["candidateMaterialKey"] = "portrait"
		},
		"missing opening default":           func(v map[string]any) { part(v, "portrayal")["defaultOpeningKey"] = nil },
		"unknown opening default":           func(v map[string]any) { part(v, "portrayal")["defaultOpeningKey"] = "missing" },
		"missing sample default":            func(v map[string]any) { part(v, "media", "voice")["defaultSampleKey"] = nil },
		"unknown sample default":            func(v map[string]any) { part(v, "media", "voice")["defaultSampleKey"] = "missing" },
		"sample nonopening binds opening":   func(v map[string]any) { firstPart(part(v, "media", "voice"), "samples")["scenario"] = "care" },
		"audition nonopening binds opening": func(v map[string]any) { firstPart(part(v, "creation"), "auditions")["scenario"] = "custom" },
		"unknown sample opening":            func(v map[string]any) { firstPart(part(v, "media", "voice"), "samples")["openingKey"] = "missing" },
		"unknown audition opening":          func(v map[string]any) { firstPart(part(v, "creation"), "auditions")["openingKey"] = "missing" },
		"speed inverted": func(v map[string]any) {
			p := part(v, "media", "voice", "dynamicSpeed")
			p["minimum"] = 1.2
			p["maximum"] = .95
		},
		"userinfo locator": func(v map[string]any) {
			firstPart(part(v, "media"), "materials")["locator"] = map[string]any{"kind": "https_url", "url": "https://user:pass@materials.invalid/image"}
		},
		"missing URL host": func(v map[string]any) {
			firstPart(part(v, "media"), "materials")["locator"] = map[string]any{"kind": "https_url", "url": "https:///no-host"}
		},
	}
	d := definition.NewDecoder(contractValidator(t))
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			card := characterV2Fixture()
			change(card)
			got, err := d.DecodeCharacterCreate(characterV2Request(t, card))
			if !errors.Is(err, domain.ErrInvalid) || len(got.DefinitionJSON) > 0 || got.ContentHash != "" || got.RequestFingerprint != "" {
				t.Fatal("invalid full V2 emitted partial authority", err)
			}
		})
	}
}

func TestCharacterCardV2RawNumbersAreValidatedBeforeCanonicalRounding(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	raw := characterV2Request(t, characterV2Fixture())
	for _, number := range []string{"2.0000000000000001", "0.49999999999999999", "1e10000"} {
		t.Run(number, func(t *testing.T) {
			bad := bytes.ReplaceAll(raw, []byte(`"speed":1.2`), []byte(`"speed":`+number))
			if bytes.Equal(raw, bad) {
				t.Fatal("fixture did not replace original speed")
			}
			if got, err := d.DecodeCharacterCreate(bad); err == nil || len(got.DefinitionJSON) > 0 {
				t.Fatal("out-of-range original number admitted after rounding", err)
			}
		})
	}
	t.Run("original minimum exceeds maximum before rounding", func(t *testing.T) {
		bad := bytes.ReplaceAll(raw, []byte(`"minimum":0.95`), []byte(`"minimum":1.0000000000000001`))
		bad = bytes.ReplaceAll(bad, []byte(`"maximum":1.2`), []byte(`"maximum":1`))
		if got, err := d.DecodeCharacterCreate(bad); err == nil || len(got.DefinitionJSON) > 0 {
			t.Fatal("original inverted speed interval was rounded into admission", err)
		}
	})
}

func TestCharacterCardV2WholeBodyBudgetCannotTruncatePrivateConstraints(t *testing.T) {
	card := characterV2Fixture()
	part(card, "portrayal")["backgroundStory"] = strings.Repeat("😀", 20000)
	part(card, "creation", "image")["prompt"] = strings.Repeat("x", 20000)
	part(card, "creation", "motion")["prompt"] = strings.Repeat("x", 20000)
	raw := characterV2Request(t, card)
	if len(raw) <= domain.MaxCharacterDefinitionBytes {
		t.Fatal("fixture did not exceed canonical budget")
	}
	if len(raw) > domain.MaxCharacterRequestBytes {
		t.Fatal("fixture crossed outer request budget instead of testing the independent definition limit")
	}
	if got, err := definition.NewDecoder(contractValidator(t)).DecodeCharacterCreate(raw); err == nil || len(got.DefinitionJSON) > 0 || got.RequestFingerprint != "" {
		t.Fatal("oversize private card was truncated/admitted", err)
	}
}

func TestCharacterCardV2CanonicalAndRawBudgetsHaveIndependentExactBoundaries(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	v := characterV2Fixture()
	part(v, "portrayal")["backgroundStory"] = strings.Repeat("x", 20000)
	part(v, "creation", "image")["prompt"] = strings.Repeat("x", 20000)
	part(v, "creation", "motion")["prompt"] = strings.Repeat("x", 20000)
	part(v, "media", "voice")["ttsStyle"] = strings.Repeat("x", 20000)
	audition := firstPart(part(v, "creation"), "auditions")
	audition["text"] = strings.Repeat("x", 20000)
	audition["style"] = ""
	room := domain.MaxCharacterDefinitionBytes - len(marshal(t, v))
	if room < 0 || room > 20000 {
		t.Fatal("invalid exact-definition boundary fixture", room)
	}
	audition["style"] = strings.Repeat("x", room)
	got, e := d.DecodeCharacterCreate(characterV2Request(t, v))
	if e != nil || len(got.DefinitionJSON) != domain.MaxCharacterDefinitionBytes {
		t.Fatal("exact canonical budget not admitted", len(got.DefinitionJSON), e)
	}
	audition["style"] = strings.Repeat("x", room+1)
	if got, e = d.DecodeCharacterCreate(characterV2Request(t, v)); e == nil || len(got.DefinitionJSON) > 0 {
		t.Fatal("canonical limit+1 emitted truncated body", e)
	}
	small := characterV2Request(t, characterV2Fixture())
	exact := append(append([]byte(nil), small...), bytes.Repeat([]byte(" "), domain.MaxCharacterRequestBytes-len(small))...)
	if got, e = d.DecodeCharacterCreate(exact); e != nil || len(got.DefinitionJSON) == 0 {
		t.Fatal("exact raw request limit incorrectly rejected", e)
	}
	if got, e = d.DecodeCharacterCreate(append(exact, ' ')); e == nil || len(got.DefinitionJSON) > 0 {
		t.Fatal("raw request limit+1 emitted body", e)
	}
}

func characterCastingFixture() map[string]any {
	return map[string]any{"schemaVersion": "1", "displayColor": "#aBc123", "identity": "PRIVATE_WORLD_IDENTITY", "motivation": "PRIVATE_WORLD_MOTIVE", "relationships": "PRIVATE_WORLD_RELATIONS", "secret": "PRIVATE_WORLD_SECRET", "knownFactsDeclaration": "PRIVATE_WORLD_KNOWLEDGE", "initialRelationship": map[string]any{"favorability": -15, "summary": "PRIVATE_WORLD_INITIAL_RELATION"}}
}
func TestCharacterWorldCastingSavesWholeButCannotEnterPublicPlaytest(t *testing.T) {
	request := draftRequest()
	cast := character()
	cast["casting"] = characterCastingFixture()
	content(request)["characters"] = []any{cast}
	content(request)["scenes"] = []any{scene()}
	d := definition.NewDecoder(contractValidator(t))
	got, err := d.DecodeCreate(marshal(t, request))
	if err != nil {
		t.Fatal("world-local author declaration must be storable", err)
	}
	var saved map[string]any
	if json.Unmarshal(got.DefinitionJSON, &saved) != nil || !bytes.Contains(got.DefinitionJSON, []byte("PRIVATE_WORLD_SECRET")) {
		t.Fatal("casting removed from author snapshot")
	}
	public := playtestDefinition()
	public["characters"].([]any)[0].(map[string]any)["casting"] = characterCastingFixture()
	projection, e := d.CompilePrivatePlaytest(marshal(t, public))
	if !errors.Is(e, domain.ErrUnsupportedDraft) || len(projection.JSON) > 0 || projection.ProjectionHash != "" {
		t.Fatal("world author private declarations were silently ignored or leaked", e)
	}
	without := playtestDefinition()
	if _, e = d.CompilePrivatePlaytest(marshal(t, without)); e != nil {
		t.Fatal("old public projection changed without casting", e)
	}
}

func TestCharacterCardV2ClosedFormatRejectsMixedVersionsAndFalseSystemProof(t *testing.T) {
	cases := map[string]func(map[string]any){"wrong version": func(v map[string]any) { v["schemaVersion"] = "1" }, "missing marker": func(v map[string]any) { delete(v, "schemaVersion") }, "fake output receipt": func(v map[string]any) { firstPart(part(v, "creation"), "auditions")["requestId"] = "fake" }, "fake license": func(v map[string]any) { firstPart(part(v, "media"), "materials")["license"] = "approved" }, "open emotion key": func(v map[string]any) { part(v, "media", "voice", "dynamicSpeed", "emotionOffsets")["invented"] = 0 }, "lone surrogate via escaped raw": func(v map[string]any) { part(v, "portrayal")["boundaries"] = "SURROGATE_REPLACEMENT" }}
	d := definition.NewDecoder(contractValidator(t))
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			card := characterV2Fixture()
			change(card)
			raw := characterV2Request(t, card)
			if strings.HasPrefix(name, "lone surrogate") {
				raw = bytes.ReplaceAll(raw, []byte(`SURROGATE_REPLACEMENT`), []byte(`\ud800`))
			}
			if got, err := d.DecodeCharacterCreate(raw); err == nil || len(got.DefinitionJSON) > 0 {
				t.Fatal("invalid typed character admitted", err)
			}
		})
	}
	for _, bad := range []byte{0, 0x7f, 0xff} {
		t.Run(fmt.Sprintf("raw_invalid_%d", bad), func(t *testing.T) {
			raw := bytes.ReplaceAll(characterV2Request(t, characterV2Fixture()), []byte("PRIVATE_NOTE"), []byte{bad})
			if _, err := d.DecodeCharacterCreate(raw); err == nil {
				t.Fatal("invalid raw bytes admitted")
			}
		})
	}
}

func TestCharacterCardV2MaterialURLUsesClosedCrossPlatformAdmission(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	for _, locator := range []string{`https://example.com/foo\bar`, `https://example.com:99999/image`, `https://example.com:65536/image`, `https://@example.com/image`, `https://[not-ip]/image`, "https://u＠example.com/image", "https://example.com/\u0080hidden", "https://example.com/\u009fhidden", "https://example.com/\u0085space", "https://example.com/\u202fspace"} {
		t.Run(fmt.Sprintf("reject_%x", []byte(locator)), func(t *testing.T) {
			card := characterV2Fixture()
			part(firstPart(part(card, "media"), "materials"), "locator")["url"] = locator
			if got, e := d.DecodeCharacterCreate(characterV2Request(t, card)); e == nil || len(got.DefinitionJSON) > 0 {
				t.Fatal("cross-platform invalid material URL admitted", e)
			}
		})
	}
	for _, locator := range []string{`https://example.com:0/image`, `https://example.com:/image`, `https://example.com:65535/image`, `https://example.com/image#@fragment`, "https://example.com/\ufeffliteral"} {
		t.Run(fmt.Sprintf("preserve_%x", []byte(locator)), func(t *testing.T) {
			card := characterV2Fixture()
			part(firstPart(part(card, "media"), "materials"), "locator")["url"] = locator
			got, e := d.DecodeCharacterCreate(characterV2Request(t, card))
			if e != nil {
				t.Fatal("legal original material locator rejected", e)
			}
			var saved map[string]any
			if json.Unmarshal(got.DefinitionJSON, &saved) != nil || part(firstPart(part(saved, "media"), "materials"), "locator")["url"] != locator {
				t.Fatal("legal material declaration was normalized")
			}
		})
	}
}

func TestCharacterCardV2MaterialHostIsTheExplicitASCIIURLSubset(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	invalid := []string{"https://u＠example.com/image", "https://xn--bcher-kva.example/image", "https://EXAMPLE.XN--BCHER-KVA/image", "https://foo_bar.example/image", "https://-foo.example/image", "https://foo-.example/image", "https://foo..example/image", "https://foo.example../image", "https://example.123/image", "https://127.1/image", "https://0x7f.0.0.1/image", "https://127.0.0.01/image", "https://256.0.0.1/image", "https://foo.0xFF/image", "https://[fe80::1%25en0]/image", "https://example.com/?q=%zz", "https://" + strings.Repeat("a", 64) + ".example/image", "https://" + strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 63) + "/image"}
	for n, locator := range invalid {
		t.Run(fmt.Sprintf("invalid_host_%d", n), func(t *testing.T) {
			v := characterV2Fixture()
			part(firstPart(part(v, "media"), "materials"), "locator")["url"] = locator
			if got, e := d.DecodeCharacterCreate(characterV2Request(t, v)); e == nil || len(got.DefinitionJSON) > 0 {
				t.Fatal("unsupported host or percent syntax admitted", locator, e)
			}
		})
	}
	for n, locator := range []string{"https://localhost/image", "https://example.com./image", "https://127.0.0.1/image", "https://[2001:db8::1]:65535/image", "https://[::ffff:192.0.2.1]/image", "https://example.com:001/a?q=%25#汉字"} {
		t.Run(fmt.Sprintf("valid_host_%d", n), func(t *testing.T) {
			v := characterV2Fixture()
			part(firstPart(part(v, "media"), "materials"), "locator")["url"] = locator
			got, e := d.DecodeCharacterCreate(characterV2Request(t, v))
			if e != nil {
				t.Fatal("explicit supported material URI rejected", locator, e)
			}
			var saved map[string]any
			json.Unmarshal(got.DefinitionJSON, &saved)
			if part(firstPart(part(saved, "media"), "materials"), "locator")["url"] != locator {
				t.Fatal("material URI raw value changed")
			}
		})
	}
}
