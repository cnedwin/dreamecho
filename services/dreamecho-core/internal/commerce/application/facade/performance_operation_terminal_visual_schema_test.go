package facade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/platform/wire"
)

func TestTerminalResultSchemaUsesAdmittedVisualTask(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := wire.NewValidator(raw)
	if err != nil {
		t.Fatal(err)
	}
	service := NewPerformanceOperationService(nil, validator, PerformanceOperationOptions{})
	mode := "story"
	tests := []struct {
		capability, purpose string
		mode                *string
		want                string
		ok                  bool
	}{
		{"ugc_image", "account_generation", nil, "ImageVideoAuthorPerformanceAuthorResultPayloadV1V2", true},
		{"ugc_video", "account_generation", nil, "ImageVideoAuthorPerformanceAuthorResultPayloadV1V2", true},
		{"story_image", "world_derivative", &mode, "ImageVideoPlayerPerformanceAuthorResultPayloadV1V2", true},
		{"story_video", "world_derivative", &mode, "ImageVideoPlayerPerformanceAuthorResultPayloadV1V2", true},
		{"ugc_image", "world_derivative", nil, "", false},
		{"story_image", "account_generation", &mode, "", false},
		{"story_image", "world_derivative", nil, "", false},
		{"ugc_image", "account_generation", &mode, "", false},
		{"ugc_text", "account_generation", nil, "PerformanceAuthorResultPayloadV1", true},
		{"chat_tts", "world_derivative", &mode, "PerformanceAuthorResultPayloadV1", true},
	}
	text := []byte(`{"kind":"text","text":"hello"}`)
	for _, tc := range tests {
		t.Run(tc.capability+"_"+tc.purpose+"_"+tc.want, func(t *testing.T) {
			purpose, _ := json.Marshal(map[string]string{"kind": tc.purpose})
			task := domain.PerformanceQuoteTask{Purpose: purpose, Selection: domain.PerformanceOfferSelection{Capability: tc.capability, ModeKey: tc.mode}}
			got, ok := terminalResultSchema(task, "PerformanceAuthorResultPayloadV1")
			if got != tc.want || ok != tc.ok {
				t.Fatalf("schema %q %v", got, ok)
			}
			if service.terminalResultValid(task, "PerformanceAuthorResultPayloadV1", []byte(`{"kind":"media"}`), 1048576) {
				t.Fatal("incomplete media accepted")
			}
			if tc.capability == "ugc_text" && !service.terminalResultValid(task, "PerformanceAuthorResultPayloadV1", text, 1048576) {
				t.Fatal("valid existing text rejected")
			}
			if (tc.capability == "ugc_image" || tc.capability == "story_image") && service.terminalResultValid(task, "PerformanceAuthorResultPayloadV1", text, 1048576) {
				t.Fatal("visual task accepted text payload")
			}
		})
	}
}
