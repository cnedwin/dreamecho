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
	"dreamecho.local/core/platform/wire/generated"
)

func TestDecodeCreatePreservesDeclaredFallbackWithoutIssuingApproval(t *testing.T) {
	r := draftRequest()
	content(r)["compatibilityRequirements"].(map[string]any)["approvedFallbackSemanticIdentity"] = sampleHash
	got, err := definition.NewDecoder(contractValidator(t)).DecodeCreate(marshal(t, r))
	if err != nil || !bytes.Contains(got.DefinitionJSON, []byte(sampleHash)) {
		t.Fatal("valid author declaration was treated as runtime approval", err)
	}
}

func TestDecodeCreateCanonicalDefinitionHasIndependentBudget(t *testing.T) {
	decoder := definition.NewDecoder(contractValidator(t))
	for _, count := range []int{59, 61} {
		r := draftRequest()
		cast := []any{}
		for n := 0; n < count; n++ {
			c := character()
			c["characterId"] = fmt.Sprintf("de_character_%026x", n)
			c["publicDescription"] = strings.Repeat("😀", 4096)
			cast = append(cast, c)
		}
		content(r)["characters"] = cast
		raw := marshal(t, r)
		if len(raw) > 1048576 {
			t.Fatal("canonical budget fixture exceeded request budget")
		}
		got, err := decoder.DecodeCreate(raw)
		if count == 59 {
			if err != nil {
				t.Fatal("under canonical budget rejected", err)
			}
		} else if !errors.Is(err, domain.ErrInvalid) || len(got.DefinitionJSON) != 0 {
			t.Fatal("over960KiB definition admitted despite independent budget", len(got.DefinitionJSON), err)
		}
	}
}

const emptySourceSeal = "sha256:871716d8c8b68f01a05193a4350e58c72d284036dc35b2d707e40213e7235a72"
const emptyAssetSeal = "sha256:a7a31fa654e2c36d49fd8830ed7f7e15f2a4c41c9b99a0e8236124635dbd455f"
const sampleHash = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func contractValidator(t *testing.T) *wire.Validator {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := wire.NewValidator(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func zeroGovernance() map[string]any {
	return map[string]any{"scopeRevision": 0, "sourceEpoch": 0, "deletionEpoch": 0, "suppressionEpoch": 0, "purposeControlRevision": 0, "permissionRevision": 0}
}

func draftRequest() map[string]any {
	return map[string]any{
		"locale": "en-US",
		"definition": map[string]any{
			"schemaVersion": "1", "title": "First DreamEcho draft", "synopsis": "Original private narrative.",
			"characters": []any{}, "scenes": []any{},
			"assetManifest":             map[string]any{"manifestVersion": emptyAssetSeal, "assets": []any{}, "governanceRevision": zeroGovernance()},
			"sourceManifest":            map[string]any{"manifestHash": emptySourceSeal, "sources": []any{}, "governanceRevision": zeroGovernance()},
			"compatibilityRequirements": map[string]any{"minReaderProtocol": "1", "presentationSchemaVersion": "1", "requiredCueKinds": []any{"scene", "dialogue"}, "decisionSemantics": "core_validated_idempotent_v1", "approvedFallbackSemanticIdentity": generated.Static2DSemanticIdentity},
		},
	}
}

func marshal(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func content(request map[string]any) map[string]any { return request["definition"].(map[string]any) }
func id(kind string) string                         { return "de_" + kind + "_" + strings.Repeat("0", 26) }
func character() map[string]any {
	return map[string]any{"characterId": id("character"), "displayName": "Original character", "publicDescription": "An original fictional character.", "initialKnowledgeSources": []any{}}
}
func scene() map[string]any {
	return map[string]any{"sceneId": id("scene"), "title": "Opening", "characterIds": []any{id("character")}, "decisionPoints": []any{}}
}

func TestDecodeCreateBindsCanonicalDefinitionAndOriginalRequest(t *testing.T) {
	decoder := definition.NewDecoder(contractValidator(t))
	raw := marshal(t, draftRequest())
	got, err := decoder.DecodeCreate(raw)
	if err != nil {
		t.Fatal(err)
	}
	// These hashes were independently calculated with Python RFC8785, rather than
	// derived using the decoder or its Go canonicalization dependency.
	if got.ContentHash != "sha256:9e7e1838d327003a59062947b2de6c360c691b7955af0bf1c85e1d19565ec75f" || got.RequestFingerprint != "sha256:a8405aeafb3ab1371f33469e58b8563c3c90aec1cbd12022f9423f87d7aa9c96" || got.Locale != "en-US" {
		t.Fatalf("original definition/request binding changed: %+v", got)
	}
	want := `{"assetManifest":{"assets":[],"governanceRevision":{"deletionEpoch":0,"permissionRevision":0,"purposeControlRevision":0,"scopeRevision":0,"sourceEpoch":0,"suppressionEpoch":0},"manifestVersion":"sha256:a7a31fa654e2c36d49fd8830ed7f7e15f2a4c41c9b99a0e8236124635dbd455f"},"characters":[],"compatibilityRequirements":{"approvedFallbackSemanticIdentity":"` + generated.Static2DSemanticIdentity + `","decisionSemantics":"core_validated_idempotent_v1","minReaderProtocol":"1","presentationSchemaVersion":"1","requiredCueKinds":["scene","dialogue"]},"scenes":[],"schemaVersion":"1","sourceManifest":{"governanceRevision":{"deletionEpoch":0,"permissionRevision":0,"purposeControlRevision":0,"scopeRevision":0,"sourceEpoch":0,"suppressionEpoch":0},"manifestHash":"sha256:871716d8c8b68f01a05193a4350e58c72d284036dc35b2d707e40213e7235a72","sources":[]},"synopsis":"Original private narrative.","title":"First DreamEcho draft"}`
	if string(got.DefinitionJSON) != want {
		t.Fatal("definition bytes are not the independently specified JCS form")
	}
	for n := range raw {
		raw[n] = 'x'
	}
	if string(got.DefinitionJSON) != want {
		t.Fatal("caller mutation altered decoded definition")
	}
}

func TestDecodeCreateNormalizesEquivalentWireAndBindsLocale(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	r := draftRequest()
	first, err := d.DecodeCreate(marshal(t, r))
	if err != nil {
		t.Fatal(err)
	}
	var pretty bytes.Buffer
	if err = json.Indent(&pretty, marshal(t, r), "", "  "); err != nil {
		t.Fatal(err)
	}
	// JSON Schema integer constraints accept equivalent zero notation; JCS must
	// give the same persisted content and business fingerprint.
	alternate := bytes.ReplaceAll(pretty.Bytes(), []byte(": 0"), []byte(": 0.0"))
	second, err := d.DecodeCreate(alternate)
	if err != nil || first.ContentHash != second.ContentHash || first.RequestFingerprint != second.RequestFingerprint || !bytes.Equal(first.DefinitionJSON, second.DefinitionJSON) {
		t.Fatalf("equivalent request split original identity: %+v %v", second, err)
	}
	r["locale"] = "ja-JP"
	third, err := d.DecodeCreate(marshal(t, r))
	if err != nil || third.ContentHash != first.ContentHash || third.RequestFingerprint == first.RequestFingerprint {
		t.Fatalf("locale failed to bind request independently of definition: %+v %v", third, err)
	}
}

func TestDecodeCreateRejectsAmbiguousAndNoncanonicalRequestShape(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	raw := marshal(t, draftRequest())
	unknown := draftRequest()
	unknown["tenantId"] = id("tenant")
	for name, value := range map[string][]byte{
		"empty": nil, "trailing document": append(bytes.Clone(raw), raw...),
		"duplicate locale": bytes.Replace(raw, []byte(`"locale":"en-US"`), []byte(`"locale":"en-US","locale":"ja-JP"`), 1),
		"unknown identity": marshal(t, unknown), "missing definition": []byte(`{"locale":"en-US"}`),
		"invalid UTF8": bytes.Replace(raw, []byte("First DreamEcho draft"), []byte{0xff}, 1),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := d.DecodeCreate(value)
			if !errors.Is(err, domain.ErrInvalid) || got.ContentHash != "" || len(got.DefinitionJSON) != 0 {
				t.Fatalf("invalid request returned usable content: %+v %v", got, err)
			}
		})
	}
}

func TestDecodeCreateAcceptsLocalCharacterAndSceneReferences(t *testing.T) {
	r := draftRequest()
	content(r)["characters"] = []any{character()}
	content(r)["scenes"] = []any{scene()}
	if _, err := definition.NewDecoder(contractValidator(t)).DecodeCreate(marshal(t, r)); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeCreateRejectsDuplicateAndForeignContentIdentifiers(t *testing.T) {
	d := definition.NewDecoder(contractValidator(t))
	for name, mutate := range map[string]func(map[string]any){
		"duplicate character":     func(r map[string]any) { content(r)["characters"] = []any{character(), character()} },
		"duplicate scene":         func(r map[string]any) { content(r)["scenes"] = []any{scene(), scene()} },
		"unknown scene character": func(r map[string]any) { content(r)["characters"] = []any{} },
		"duplicate scene character": func(r map[string]any) {
			content(r)["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{id("character"), id("character")}
		},
		"duplicate required cue": func(r map[string]any) {
			content(r)["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []any{"scene", "scene"}
		},
		"wrong ID kind": func(r map[string]any) {
			content(r)["characters"].([]any)[0].(map[string]any)["characterId"] = id("scene")
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := draftRequest()
			content(r)["characters"] = []any{character()}
			content(r)["scenes"] = []any{scene()}
			mutate(r)
			got, err := d.DecodeCreate(marshal(t, r))
			if !errors.Is(err, domain.ErrInvalid) || got.ContentHash != "" {
				t.Fatalf("invalid local identifier graph returned content: %+v %v", got, err)
			}
		})
	}
}

func TestDecodeCreateRejectsUntrustedSemanticSealsAndGovernance(t *testing.T) {
	v := contractValidator(t)
	d := definition.NewDecoder(v)
	cases := map[string]func(map[string]any){
		"source seal": func(r map[string]any) { content(r)["sourceManifest"].(map[string]any)["manifestHash"] = sampleHash },
		"asset seal":  func(r map[string]any) { content(r)["assetManifest"].(map[string]any)["manifestVersion"] = sampleHash },
	}
	for _, manifest := range []string{"sourceManifest", "assetManifest"} {
		for field := range zeroGovernance() {
			manifest, field := manifest, field
			cases[manifest+"/"+field] = func(r map[string]any) {
				content(r)[manifest].(map[string]any)["governanceRevision"].(map[string]any)[field] = 1
			}
		}
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			r := draftRequest()
			mutate(r)
			raw := marshal(t, r)
			if err := v.Validate("#/$defs/CreateContentPackageRequest", raw); err != nil {
				t.Fatal("semantic rejection fixture failed the actual schema", err)
			}
			got, err := d.DecodeCreate(raw)
			if !errors.Is(err, domain.ErrUnsupportedDraft) || got.ContentHash != "" {
				t.Fatalf("untrusted semantic claim returned content: %+v %v", got, err)
			}
		})
	}
}

func TestDecodeCreateCannotAdoptSourcesAssetsOrRuntimeDecisions(t *testing.T) {
	v := contractValidator(t)
	d := definition.NewDecoder(v)
	source := map[string]any{"sourceId": id("source"), "sourceRevision": 1, "contentHash": sampleHash, "governanceRevision": zeroGovernance()}
	audience := map[string]any{"kind": "public_scene", "scope": map[string]any{"tenantId": id("tenant"), "instanceId": id("instance"), "branchId": id("branch")}, "sceneId": id("scene"), "participantCharacterIds": []any{id("character")}, "audienceRevision": 0}
	asset := map[string]any{"assetId": id("asset"), "assetVersion": 1, "objectVersionId": "original-object", "contentHash": sampleHash, "governanceRevision": zeroGovernance(), "licenseVersion": sampleHash, "audience": audience, "sourceManifest": map[string]any{"manifestHash": emptySourceSeal, "sources": []any{}, "governanceRevision": zeroGovernance()}}
	decision := map[string]any{"decisionPointId": id("decisionpoint"), "expectedWorldRevision": 0, "state": "available", "validUntil": "2030-01-01T00:00:00Z", "options": []any{map[string]any{"optionId": id("option"), "label": "Continue", "intent": map[string]any{"type": "say", "text": "Continue"}}}, "submissionRule": "core_validated_idempotent"}
	for name, mutate := range map[string]func(map[string]any){
		"source claim": func(r map[string]any) { content(r)["sourceManifest"].(map[string]any)["sources"] = []any{source} },
		"asset claim":  func(r map[string]any) { content(r)["assetManifest"].(map[string]any)["assets"] = []any{asset} },
		"initial knowledge": func(r map[string]any) {
			content(r)["characters"].([]any)[0].(map[string]any)["initialKnowledgeSources"] = []any{source}
		},
		"avatar asset":     func(r map[string]any) { content(r)["characters"].([]any)[0].(map[string]any)["avatarAsset"] = asset },
		"background asset": func(r map[string]any) { content(r)["scenes"].([]any)[0].(map[string]any)["background"] = asset },
		"runtime decision": func(r map[string]any) {
			content(r)["scenes"].([]any)[0].(map[string]any)["decisionPoints"] = []any{decision}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := draftRequest()
			content(r)["characters"] = []any{character()}
			content(r)["scenes"] = []any{scene()}
			mutate(r)
			raw := marshal(t, r)
			if err := v.Validate("#/$defs/CreateContentPackageRequest", raw); err != nil {
				t.Fatal("semantic boundary fixture failed the actual schema", err)
			}
			got, err := d.DecodeCreate(raw)
			if !errors.Is(err, domain.ErrUnsupportedDraft) || len(got.DefinitionJSON) != 0 || got.RequestFingerprint != "" {
				t.Fatalf("untrusted dependency or execution authority admitted: %+v %v", got, err)
			}
		})
	}
}

func TestDecodeCreateUsesBoundedRequestAndRequiresValidator(t *testing.T) {
	raw := marshal(t, draftRequest())
	const limit = 1048576
	padded := append(bytes.Clone(raw), bytes.Repeat([]byte(" "), limit-len(raw))...)
	d := definition.NewDecoder(contractValidator(t))
	if _, err := d.DecodeCreate(padded); err != nil {
		t.Fatal("exact allowed request byte budget rejected", err)
	}
	if got, err := d.DecodeCreate(append(padded, ' ')); !errors.Is(err, domain.ErrInvalid) || len(got.DefinitionJSON) != 0 {
		t.Fatal("oversized request returned content", err)
	}
	for _, decoder := range []*definition.Decoder{nil, definition.NewDecoder(nil)} {
		if got, err := decoder.DecodeCreate(raw); !errors.Is(err, domain.ErrInvalid) || len(got.DefinitionJSON) != 0 {
			t.Fatal("missing validator did not fail closed", err)
		}
	}
}
