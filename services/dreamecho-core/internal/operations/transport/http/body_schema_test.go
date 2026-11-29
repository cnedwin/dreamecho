package httptransport

import (
	"encoding/json"
	"testing"

	operations "dreamecho.local/core/internal/operations/application/facade"
)

func bodySchemaFixture(t *testing.T, requestSchema, responseSchema map[string]any, body string) (*Handler, *appFixture, error) {
	t.Helper()
	a := &authFixture{}
	config := declaredRoleConfig(t, "AUTHOR", true, a)
	config.SchemaJSON = []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"urn:dreamecho:schema:root:v1","$defs":{"ProblemDetails":{"type":"object"},"First":{"type":"object","properties":{"version":{"const":"1"}},"required":["version"],"additionalProperties":false},"Second":{"type":"object","properties":{"version":{"const":"2"}},"required":["version"],"additionalProperties":false}}}`)
	var api map[string]any
	if err := json.Unmarshal(config.OpenAPIJSON, &api); err != nil {
		t.Fatal(err)
	}
	path := api["paths"].(map[string]any)["/api/dreamecho/v1/probe"].(map[string]any)
	op := path["get"].(map[string]any)
	delete(path, "get")
	path["post"] = op
	op["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": requestSchema}}}
	op["responses"] = map[string]any{"200": map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": responseSchema}}}}
	config.OpenAPIJSON, _ = json.Marshal(api)
	app := &appFixture{response: operations.PublicResponse{Status: 200, Body: []byte(body)}}
	config.Application = app
	h, err := New(config)
	return h, app, err
}

func bodyOneOf(refs ...string) map[string]any {
	alternatives := make([]any, 0, len(refs))
	for _, ref := range refs {
		alternatives = append(alternatives, map[string]any{"$ref": "#/$defs/" + ref})
	}
	return map[string]any{"oneOf": alternatives}
}
func bodyRef(ref string) map[string]any { return map[string]any{"$ref": "#/$defs/" + ref} }

func TestBodySchemaOneOfRequestExclusive(t *testing.T) {
	for _, tc := range []struct {
		name, body    string
		schema        map[string]any
		status, calls int
	}{
		{"first", `{"version":"1"}`, bodyOneOf("First", "Second"), 200, 1},
		{"second", `{"version":"2"}`, bodyOneOf("First", "Second"), 200, 1},
		{"no match", `{"version":"3"}`, bodyOneOf("First", "Second"), 400, 0},
		{"ambiguous", `{"version":"1"}`, bodyOneOf("First", "First"), 400, 0},
		{"unknown authority", `{"version":"1","authority":"forged"}`, bodyOneOf("First", "Second"), 400, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, app, err := bodySchemaFixture(t, tc.schema, bodyRef("First"), `{"version":"1"}`)
			if err != nil {
				t.Fatal(err)
			}
			w := request(h, "POST", "/api/dreamecho/v1/probe", tc.body, nil)
			if w.Code != tc.status || app.calls != tc.calls {
				t.Fatalf("status=%d calls=%d, want %d/%d", w.Code, app.calls, tc.status, tc.calls)
			}
		})
	}
}

func TestBodySchemaOneOfResponseExclusive(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		schema     map[string]any
		status     int
	}{
		{"first", `{"version":"1"}`, bodyOneOf("First", "Second"), 200},
		{"second", `{"version":"2"}`, bodyOneOf("First", "Second"), 200},
		{"invalid", `{"version":"3"}`, bodyOneOf("First", "Second"), 503},
		{"ambiguous", `{"version":"1"}`, bodyOneOf("First", "First"), 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, app, err := bodySchemaFixture(t, bodyRef("First"), tc.schema, tc.body)
			if err != nil {
				t.Fatal(err)
			}
			w := request(h, "POST", "/api/dreamecho/v1/probe", `{"version":"1"}`, nil)
			if w.Code != tc.status || app.calls != 1 {
				t.Fatalf("status=%d calls=%d, want %d/1", w.Code, app.calls, tc.status)
			}
		})
	}
}

func TestBodySchemaRefAndOneOfFailClosed(t *testing.T) {
	for _, response := range []bool{false, true} {
		t.Run(map[bool]string{false: "request", true: "response"}[response], func(t *testing.T) {
			both := bodyOneOf("First", "Second")
			both["$ref"] = "#/$defs/First"
			req, resp := bodyRef("First"), bodyRef("First")
			if response {
				resp = both
			} else {
				req = both
			}
			h, app, err := bodySchemaFixture(t, req, resp, `{"version":"1"}`)
			if err != nil {
				return
			} // Rejecting the invalid contract at construction also fails closed.
			w := request(h, "POST", "/api/dreamecho/v1/probe", `{"version":"1"}`, nil)
			if (!response && (w.Code != 400 || app.calls != 0)) || (response && (w.Code != 503 || app.calls != 1)) {
				t.Fatalf("mixed declaration admitted: status=%d calls=%d", w.Code, app.calls)
			}
		})
	}
}

func bodyAnyOf(refs ...string) map[string]any {
	alternatives := bodyOneOf(refs...)["oneOf"]
	return map[string]any{"anyOf": alternatives}
}

func TestBodySchemaAnyOfAllowsMultipleMatches(t *testing.T) {
	for _, tc := range []struct {
		name, body    string
		schema        map[string]any
		status, calls int
	}{
		{"one match", `{"version":"2"}`, bodyAnyOf("First", "Second"), 200, 1},
		{"two matches", `{"version":"1"}`, bodyAnyOf("First", "First"), 200, 1},
		{"zero matches", `{"version":"3"}`, bodyAnyOf("First", "Second"), 400, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, app, err := bodySchemaFixture(t, tc.schema, bodyRef("First"), `{"version":"1"}`)
			if err != nil {
				t.Fatal(err)
			}
			w := request(h, "POST", "/api/dreamecho/v1/probe", tc.body, nil)
			if w.Code != tc.status || app.calls != tc.calls {
				t.Fatalf("status=%d calls=%d, want %d/%d", w.Code, app.calls, tc.status, tc.calls)
			}
		})
	}
	for _, tc := range []struct {
		name, body string
		schema     map[string]any
		status     int
	}{
		{"one match", `{"version":"2"}`, bodyAnyOf("First", "Second"), 200},
		{"two matches", `{"version":"1"}`, bodyAnyOf("First", "First"), 200},
		{"zero matches", `{"version":"3"}`, bodyAnyOf("First", "Second"), 503},
	} {
		t.Run("response "+tc.name, func(t *testing.T) {
			h, app, err := bodySchemaFixture(t, bodyRef("First"), tc.schema, tc.body)
			if err != nil {
				t.Fatal(err)
			}
			w := request(h, "POST", "/api/dreamecho/v1/probe", `{"version":"1"}`, nil)
			if w.Code != tc.status || app.calls != 1 {
				t.Fatalf("status=%d calls=%d, want %d/1", w.Code, app.calls, tc.status)
			}
		})
	}
}

func TestBodySchemaMixedDeclarationsFailClosed(t *testing.T) {
	for _, combination := range []string{"ref-anyOf", "oneOf-anyOf", "all"} {
		for _, response := range []bool{false, true} {
			t.Run(combination+map[bool]string{false: "-request", true: "-response"}[response], func(t *testing.T) {
				mixed := bodyAnyOf("First", "Second")
				if combination != "oneOf-anyOf" {
					mixed["$ref"] = "#/$defs/First"
				}
				if combination != "ref-anyOf" {
					mixed["oneOf"] = bodyOneOf("First", "Second")["oneOf"]
				}
				req, resp := bodyRef("First"), bodyRef("First")
				if response {
					resp = mixed
				} else {
					req = mixed
				}
				h, app, err := bodySchemaFixture(t, req, resp, `{"version":"1"}`)
				if err != nil {
					return
				}
				w := request(h, "POST", "/api/dreamecho/v1/probe", `{"version":"1"}`, nil)
				if (!response && (w.Code != 400 || app.calls != 0)) || (response && (w.Code != 503 || app.calls != 1)) {
					t.Fatalf("mixed declaration admitted: status=%d calls=%d", w.Code, app.calls)
				}
			})
		}
	}
}
