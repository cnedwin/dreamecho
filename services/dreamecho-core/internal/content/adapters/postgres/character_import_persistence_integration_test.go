//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	content "dreamecho.local/core/internal/content/application/facade"
)

// This fixture is a frozen actual Studio preview candidate for a JTGO source
// whose image.videoDurationSeconds is 0. It tests Core persistence, not the
// browser/HTTP import flow; the frontend regression independently tests mapping.
const jtgoZeroDurationStudioCandidate = "{\"displayName\":\"Mira\",\"publicDescription\":\"Guide\",\"tags\":[],\"extensions\":[],\"schemaVersion\":\"4\",\"profile\":{\"gender\":\"\",\"age\":null,\"occupation\":\"\",\"city\":\"\",\"headline\":\"\",\"genreTags\":[],\"personalityTags\":[],\"apparentAge\":null,\"isHuman\":null,\"occupationEnglish\":null},\"portrayal\":{\"backgroundStory\":\"\",\"openingBackground\":\"\",\"speakingStyle\":\"\",\"boundaries\":\"\",\"relationshipSetting\":\"\",\"characterNotes\":\"\",\"openings\":[],\"defaultOpeningKey\":null,\"dialogueExamples\":[],\"expressionPreferences\":{\"enabled\":false,\"tone\":{\"kind\":\"unspecified\"},\"verbosity\":{\"kind\":\"unspecified\"},\"helpStyle\":{\"kind\":\"unspecified\"},\"expressionNotes\":\"\",\"languagePolicy\":{\"kind\":\"inherit_story\"}},\"intimacyLevel\":null,\"relationshipMode\":null,\"narrativeMode\":null},\"knowledge\":{\"entries\":[]},\"media\":{\"materials\":[],\"portraitMaterialKey\":null,\"motionMaterialKey\":null,\"voice\":{\"binding\":null,\"characteristics\":\"\",\"ttsStyle\":\"\",\"speed\":null,\"dynamicSpeed\":null,\"performance\":null,\"samples\":[],\"defaultSampleKey\":null,\"auditionLanguageKey\":null}},\"creation\":{\"image\":{\"model\":null,\"styleLabel\":\"\",\"prompt\":\"\",\"inputMaterialKey\":null,\"referenceMaterialKeys\":[],\"desiredCount\":1,\"candidateMaterialKeys\":[],\"stylePromptVariants\":[]},\"motion\":{\"model\":null,\"prompt\":\"\",\"firstFrameMaterialKey\":null,\"referenceMaterialKeys\":[],\"durationSeconds\":null,\"candidateMaterialKeys\":[]},\"voiceClone\":{\"sourceMaterialKeys\":[],\"model\":null,\"candidates\":[]},\"auditions\":[]},\"distribution\":{\"usageScope\":\"interactive_story\",\"plannedVisibility\":\"private\"}}"

func TestImportedCharacterZeroDurationAndLegacyExtensionsDatabaseReopen(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	cases := []struct {
		name    string
		request []byte
	}{
		{"jtgo_zero", []byte(`{"definition":` + jtgoZeroDurationStudioCandidate + `}`)},
		{"legacy_extensions", []byte(`{"definition":{"displayName":"Legacy","publicDescription":"Original","tags":["old"],"extensions":[{"namespace":"vendor.unknown","key":"count","schemaVersion":"1","value":{"kind":"integer","integer":0}},{"namespace":"vendor.unknown","key":"flag","schemaVersion":"1","value":{"kind":"boolean","boolean":false}}]}}`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			command := characterCommand(f, tc.name)
			command.RequestJSON = tc.request
			var created content.CharacterWrite
			f.tx(func(ctx context.Context) error {
				var err error
				created, err = svc.Create(ctx, f.scope, command)
				return err
			})
			var opened content.CharacterHead
			f.tx(func(ctx context.Context) error {
				var err error
				opened, err = svc.GetHead(ctx, f.scope, command.CharacterAssetID)
				return err
			})
			if !bytes.Equal(opened.Snapshot.DefinitionJSON, created.Snapshot.DefinitionJSON) {
				t.Fatal("first reopen changed saved definition")
			}
			update := characterEdit(f, command, tc.name, created.Receipt.Metadata.ETag, "Edited and saved")
			var saved content.CharacterWrite
			f.tx(func(ctx context.Context) error {
				var err error
				saved, err = svc.Update(ctx, f.scope, update)
				return err
			})
			f.tx(func(ctx context.Context) error {
				head, err := svc.GetHead(ctx, f.scope, command.CharacterAssetID)
				if err != nil {
					return err
				}
				if !bytes.Equal(head.Snapshot.DefinitionJSON, saved.Snapshot.DefinitionJSON) {
					t.Fatal("reopened head differs from saved revision")
				}
				old, err := svc.GetVersion(ctx, f.scope, command.CharacterAssetID, 1)
				if err != nil {
					return err
				}
				if !bytes.Equal(old.DefinitionJSON, created.Snapshot.DefinitionJSON) {
					t.Fatal("original revision changed")
				}
				var original, edited map[string]any
				if err = json.Unmarshal(created.Snapshot.DefinitionJSON, &original); err != nil {
					return err
				}
				if err = json.Unmarshal(head.Snapshot.DefinitionJSON, &edited); err != nil {
					return err
				}
				original["displayName"] = "Edited and saved"
				a, _ := json.Marshal(original)
				b, _ := json.Marshal(edited)
				if !bytes.Equal(a, b) {
					t.Fatal("editing display name changed other author fields")
				}
				if tc.name == "jtgo_zero" {
					motion := edited["creation"].(map[string]any)["motion"].(map[string]any)
					if value, ok := motion["durationSeconds"]; !ok || value != nil {
						t.Fatal("unset duration was not retained as null")
					}
				}
				if tc.name == "legacy_extensions" {
					if _, ok := edited["schemaVersion"]; ok {
						t.Fatal("legacy card was implicitly upgraded")
					}
					ext := edited["extensions"].([]any)
					if len(ext) != 2 || ext[0].(map[string]any)["namespace"] != "vendor.unknown" || ext[1].(map[string]any)["value"].(map[string]any)["boolean"] != false {
						t.Fatal("legacy extensions changed")
					}
				}
				return nil
			})
		})
	}
}
