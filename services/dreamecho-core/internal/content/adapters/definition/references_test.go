package definition_test

import (
	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
	"errors"
	"testing"
)

func TestDraftCharacterReferencesRequireUniqueIncludedSlots(t *testing.T) {
	decoder := definition.NewDecoder(contractValidator(t))
	reference := func() map[string]any {
		return map[string]any{"characterId": id("character"), "characterAssetId": id("characterasset"), "revision": 1, "contentHash": sampleHash}
	}
	for name, mutate := range map[string]func(map[string]any){
		"unknown world slot": func(d map[string]any) { d["characters"] = []any{} },
		"duplicate slot":     func(d map[string]any) { d["characterReferences"] = []any{reference(), reference()} },
	} {
		t.Run(name, func(t *testing.T) {
			r := draftRequest()
			d := content(r)
			d["characters"] = []any{character()}
			d["characterReferences"] = []any{reference()}
			mutate(d)
			got, err := decoder.DecodeCreate(marshal(t, r))
			if !errors.Is(err, domain.ErrInvalid) || len(got.DefinitionJSON) != 0 {
				t.Fatalf("invalid library reference admitted: %+v %v", got, err)
			}
		})
	}
	r := draftRequest()
	content(r)["characters"] = []any{character()}
	content(r)["characterReferences"] = []any{reference()}
	if _, err := decoder.DecodeCreate(marshal(t, r)); err != nil {
		t.Fatal("valid structural reference rejected", err)
	}
}
