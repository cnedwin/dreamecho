package httptransport

import (
	"encoding/json"
	"testing"
)

func TestBodySchemaUnsupportedSiblingsCannotBeDiscarded(t *testing.T) {
	for _, keyword := range []string{"not", "const", "oneOf-null"} {
		t.Run(keyword, func(t *testing.T) {
			schema := bodyRef("First")
			switch keyword {
			case "not":
				schema["not"] = bodyRef("First")
			case "const":
				schema["const"] = map[string]any{"version": "never"}
			case "oneOf-null":
				schema["oneOf"] = nil
			}
			h, app, err := bodySchemaFixture(t, schema, bodyRef("First"), `{"version":"1"}`)
			if err != nil {
				return
			}
			w := request(h, "POST", "/api/dreamecho/v1/probe", `{"version":"1"}`, nil)
			if w.Code != 400 || app.calls != 0 {
				t.Fatalf("unsupported contract constraint silently discarded: status=%d calls=%d", w.Code, app.calls)
			}
		})
	}
}

func TestBodySchemaDeclarationRejectsDuplicateAndNullMembers(t *testing.T) {
	for _, raw := range []string{`{"$ref":"#/$defs/First","$ref":"#/$defs/Second"}`, `{"oneOf":null}`, `{"anyOf":null}`} {
		var schema bodySchema
		if json.Unmarshal([]byte(raw), &schema) == nil {
			t.Fatal("malformed body declaration was parsed", raw)
		}
	}
}
