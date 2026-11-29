package definition_test

import (
	"encoding/json"
	"strings"
	"testing"

	adapter "dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/platform/wire"
)

func bindGameplayFixture(t *testing.T) (*adapter.Decoder, map[string]any, domain.GameplayComponentCatalog) {
	t.Helper()
	d := adapter.NewDecoder(contractValidator(t))
	raw, err := d.ReadGameplayComponentCatalog()
	if err != nil {
		t.Fatal(err)
	}
	var c domain.GameplayComponentCatalog
	if json.Unmarshal(raw, &c) != nil {
		t.Fatal("installed catalog")
	}
	r := draftRequest()
	definition := content(r)
	definition["characters"] = []any{character()}
	definition["scenes"] = []any{scene()}
	projections, err := adapter.GameplayComponentProjection(marshal(t, definition))
	if err != nil {
		t.Fatal(err)
	}
	a := domain.GameplayComponentAssembly{SchemaVersion: "1", Protocol: c.Protocol, RegistryVersion: c.RegistryVersion, RegistryHash: c.RegistryHash, TemplateID: "builtin.narrative_story", TemplateVersion: "1.0.0", Components: []domain.GameplayComponentReference{}, RequiredCapabilities: []string{}}
	for _, component := range c.Components {
		if configuration, ok := projections[component.ComponentID]; ok {
			h, e := wire.CanonicalHash(configuration)
			if e != nil {
				t.Fatal(e)
			}
			a.Components = append(a.Components, domain.GameplayComponentReference{ComponentID: component.ComponentID, Version: component.Version, ImplementationHash: component.ImplementationHash, ConfigurationHash: h})
			a.RequiredCapabilities = append(a.RequiredCapabilities, component.RequiredCapabilities...)
		}
	}
	var assembly map[string]any
	json.Unmarshal(marshal(t, a), &assembly)
	definition["componentAssembly"] = assembly
	return d, r, c
}

func TestGameplayAssemblyUsesInstalledVersionsAndExistingRuleProjection(t *testing.T) {
	d, r, c := bindGameplayFixture(t)
	if _, err := d.DecodeCreate(marshal(t, r)); err != nil {
		t.Fatal("installed narrative template rejected", err)
	}
	if c.ExternalCodePolicy.RemoteScripts || c.ExternalCodePolicy.PublicInstallation || c.ExternalCodePolicy.Authority != "core_rules_only" {
		t.Fatal("registry supplied business or code authority")
	}
	definition := content(r)
	definition["title"] = "A changed public title"
	if _, err := d.DecodeCreate(marshal(t, r)); err != nil {
		t.Fatal("unrelated prose should not rewrite rule component hashes", err)
	}
	scene := definition["scenes"].([]any)[0].(map[string]any)
	scene["sceneId"] = "de_scene_00000000000000000000000099"
	if _, err := d.DecodeCreate(marshal(t, r)); err == nil {
		t.Fatal("changed rule configuration reused stale bound hash")
	}
}

func TestGameplayAssemblyRejectsUnknownCodeVersionsCapabilitiesAndTemplateComposition(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"unknown_component": func(a map[string]any) {
			a["components"].([]any)[0].(map[string]any)["componentId"] = "vendor.remote_script"
		},
		"remote_script": func(a map[string]any) {
			a["components"].([]any)[0].(map[string]any)["remoteUrl"] = "https://example.invalid/plugin.js"
		},
		"version":       func(a map[string]any) { a["registryVersion"] = "2.0.0" },
		"registry_hash": func(a map[string]any) { a["registryHash"] = "sha256:" + strings.Repeat("f", 64) },
		"implementation_hash": func(a map[string]any) {
			a["components"].([]any)[0].(map[string]any)["implementationHash"] = "sha256:" + strings.Repeat("f", 64)
		},
		"config_hash": func(a map[string]any) {
			a["components"].([]any)[0].(map[string]any)["configurationHash"] = "sha256:" + strings.Repeat("f", 64)
		},
		"capability":                 func(a map[string]any) { a["requiredCapabilities"] = []string{"world.wallet.write"} },
		"missing_required_component": func(a map[string]any) { a["templateId"] = "builtin.branching_story" },
	} {
		t.Run(name, func(t *testing.T) {
			d, r, _ := bindGameplayFixture(t)
			mutate(content(r)["componentAssembly"].(map[string]any))
			if _, err := d.DecodeCreate(marshal(t, r)); err == nil {
				t.Fatal("uninstalled/inconsistent assembly admitted")
			}
		})
	}
}

func TestGameplayProjectionIgnoresPrivateAuthorDirections(t *testing.T) {
	d, r, _ := bindGameplayFixture(t)
	_ = d
	definition := content(r)
	definition["worldAuthoring"] = map[string]any{"opening": map[string]any{"speechDirection": "PRIVATE_DIRECTION", "hiddenMotives": "PRIVATE_MOTIVE"}}
	projections, err := adapter.GameplayComponentProjection(marshal(t, definition))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range projections {
		if strings.Contains(string(raw), "PRIVATE_") {
			t.Fatal("private author behavior entered registered rule configuration")
		}
	}
}
