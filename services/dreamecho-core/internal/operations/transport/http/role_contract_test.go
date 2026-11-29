package httptransport

import (
	"encoding/json"
	"testing"

	operations "dreamecho.local/core/internal/operations/application/facade"
)

func declaredRoleConfig(t *testing.T, role any, include bool, a *authFixture) Config {
	t.Helper()
	op := map[string]any{"operationId": "metadataDrivenProbe", "responses": map[string]any{"200": map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/$defs/ProbePayload"}}}}}}
	if include {
		op["x-dreamecho-required-role"] = role
	}
	api, err := json.Marshal(map[string]any{"openapi": "3.1.1", "paths": map[string]any{"/api/dreamecho/v1/probe": map[string]any{"get": op}}})
	if err != nil {
		t.Fatal(err)
	}
	return Config{SchemaJSON: []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"urn:dreamecho:schema:root:v1","$defs":{"ProbePayload":{"type":"object","additionalProperties":false}}}`), OpenAPIJSON: api, Authorizer: a, Application: &appFixture{response: operations.PublicResponse{Status: 200, Body: []byte(`{}`)}}}
}

func TestCanonicalRoleDeclarationIsRequiredAndFinite(t *testing.T) {
	for _, c := range []struct {
		name    string
		role    any
		include bool
	}{
		{"missing", nil, false}, {"empty", "", true}, {"unknown", "OPS", true}, {"array", []any{"PLAYER"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := New(declaredRoleConfig(t, c.role, c.include, &authFixture{})); err == nil {
				t.Fatal("operation without one supported canonical role was admitted")
			}
		})
	}
}

func TestCanonicalRoleDeclarationDrivesAuthenticationForNewOperation(t *testing.T) {
	for _, role := range []string{"PLAYER", "AUTHOR", "OPERATOR"} {
		a := &authFixture{}
		h, err := New(declaredRoleConfig(t, role, true, a))
		if err != nil {
			t.Fatal(err)
		}
		w := request(h, "GET", "/api/dreamecho/v1/probe", "", nil)
		if w.Code != 200 || a.calls != 1 || a.role != role {
			t.Fatalf("canonical role %s ignored: status=%d calls=%d role=%s", role, w.Code, a.calls, a.role)
		}
	}
}

func TestTransportExplicitAllowedEmptyQueryIsPreservedForApplication(t *testing.T) {
	config := declaredRoleConfig(t, "PLAYER", true, &authFixture{})
	var api map[string]any
	if json.Unmarshal(config.OpenAPIJSON, &api) != nil {
		t.Fatal("invalid fixture API")
	}
	op := api["paths"].(map[string]any)["/api/dreamecho/v1/probe"].(map[string]any)["get"].(map[string]any)
	op["parameters"] = []any{map[string]any{"name": "allowedEmpty", "in": "query", "required": false, "schema": map[string]any{"$ref": "#/$defs/AllowedEmpty"}}}
	op["parameters"] = append(op["parameters"].([]any), map[string]any{"name": "X-Probe-Allowed-Empty", "in": "header", "required": false, "schema": map[string]any{"$ref": "#/$defs/AllowedEmpty"}})
	config.OpenAPIJSON, _ = json.Marshal(api)
	config.SchemaJSON = []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"urn:dreamecho:schema:root:v1","$defs":{"ProbePayload":{"type":"object","additionalProperties":false},"AllowedEmpty":{"type":"string","maxLength":20}}}`)
	app := config.Application.(*appFixture)
	h, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	w := request(h, "GET", "/api/dreamecho/v1/probe?allowedEmpty=", "", map[string]string{"X-Probe-Allowed-Empty": ""})
	value, present := app.request.Parameters["allowedEmpty"]
	header, headerPresent := app.request.Parameters["X-Probe-Allowed-Empty"]
	if w.Code != 200 || !present || value != "" || app.calls != 1 || !headerPresent || header != "" {
		t.Fatalf("schema-permitted empty query was rejected or silently omitted: HTTP %d present=%v value=%q calls=%d", w.Code, present, value, app.calls)
	}
}
