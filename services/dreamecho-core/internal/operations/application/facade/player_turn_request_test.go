package facade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPlayerRetailCapturedTurnPriceAcceptanceRemainsClosed(t *testing.T) {
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "policies", "PlayerPerformanceTurnGoldenCorpus.json"))
	if e != nil {
		t.Fatal(e)
	}
	var corpus struct {
		Turn json.RawMessage `json:"turn"`
	}
	if json.Unmarshal(raw, &corpus) != nil {
		t.Fatal("frozen D0 corpus")
	}
	for _, test := range []struct {
		name  string
		edit  func(map[string]any)
		valid bool
	}{
		{"retail-captured", func(map[string]any) {}, true},
		{"mixed-old-quote", func(v map[string]any) {
			v["priceAcceptance"].(map[string]any)["acceptedQuoteId"] = "de_quote_00000000000000000000000000"
		}, false},
		{"required-null", func(v map[string]any) { v["priceAcceptance"].(map[string]any)["taskHash"] = nil }, false},
		{"missing-review", func(v map[string]any) { delete(v["priceAcceptance"].(map[string]any), "quoteTag") }, false},
		{"legacy-rejects-null-new-field", func(v map[string]any) {
			v["priceAcceptance"] = map[string]any{"kind": "quote", "acceptedQuoteId": "de_quote_00000000000000000000000000", "quoteTag": nil}
		}, false},
		{"legacy-rejects-empty-new-field", func(v map[string]any) {
			v["priceAcceptance"] = map[string]any{"kind": "server_free_rule", "ruleVersion": "sha256:0000000000000000000000000000000000000000000000000000000000000000", "quoteId": ""}
		}, false},
		{"legacy-quote-unchanged", func(v map[string]any) {
			v["priceAcceptance"] = map[string]any{"kind": "quote", "acceptedQuoteId": "de_quote_00000000000000000000000000"}
		}, true},
		{"legacy-free-unchanged", func(v map[string]any) {
			v["priceAcceptance"] = map[string]any{"kind": "server_free_rule", "ruleVersion": "sha256:0000000000000000000000000000000000000000000000000000000000000000"}
		}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := routingCodecObject(t, corpus.Turn)
			test.edit(v)
			body := routingCodecJSON(t, v)
			var wire struct {
				ClientMessageID string          `json:"clientMessageId"`
				Revision        uint64          `json:"expectedWorldRevision"`
				Locale          string          `json:"locale"`
				Intent          json.RawMessage `json:"intent"`
				Price           struct {
					QuoteID string `json:"acceptedQuoteId"`
				} `json:"priceAcceptance"`
			}
			if json.Unmarshal(body, &wire) != nil {
				t.Fatal("test request")
			}
			command := AcceptCommand{ClientMessageID: wire.ClientMessageID, ExpectedRevision: wire.Revision, Locale: wire.Locale, QuoteID: wire.Price.QuoteID, IntentJSON: wire.Intent, RequestJSON: body}
			_, privateError := validateRequest(command)
			schemaError := routingCodecValidator(t).Validate("#/$defs/CreateTurnRequest", body)
			if (privateError == nil) != test.valid || (schemaError == nil) != test.valid {
				t.Fatalf("captured private/schema validity must agree with actual closed contract: private=%v schema=%v want=%v", privateError, schemaError, test.valid)
			}
		})
	}
}
