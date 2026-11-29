package definition

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

var _ ports.GameplayRegistryReader = (*Decoder)(nil)

// Component IDs identify compiled-in projection handlers, never a module URL.
// New implementations require a trusted code change and new implementation hash.
// The hash is a frozen semantic handler identity, not a source/build checksum.
func installedGameplayCatalog() domain.GameplayComponentCatalog {
	definitions := []struct{ id, projection, capability string }{
		{"builtin.story", "scene_catalog_v1", "content.scene_catalog.v1"},
		{"builtin.public_choices", "public_choices_v1", "world.public_choices.v1"},
		{"builtin.relationships", "relationship_effects_v1", "world.relationship_effects.v1"},
		{"builtin.scene_transitions", "scene_transitions_v1", "world.public_scene_transition.v1"},
		{"builtin.inventory", "inventory_v1", "world.inventory.v1"},
		{"builtin.exploration", "exploration_v1", "world.exploration.v1"},
	}
	c := domain.GameplayComponentCatalog{SchemaVersion: "1", Protocol: domain.GameplayRegistryProtocol, RegistryVersion: domain.GameplayRegistryVersion, Components: []domain.GameplayComponentDescriptor{}, Templates: []domain.GameplayTemplateDescriptor{}, ExternalCodePolicy: domain.GameplayExternalCodePolicy{Execution: "installed_deterministic_handlers", RemoteScripts: false, PublicInstallation: false, Authority: "core_rules_only"}}
	for _, d := range definitions {
		sum := sha256.Sum256([]byte(domain.GameplayRegistryProtocol + "\n" + d.id + "\n1.0.0\n" + d.projection + "\n" + d.capability))
		c.Components = append(c.Components, domain.GameplayComponentDescriptor{ComponentID: d.id, Version: "1.0.0", ImplementationHash: "sha256:" + hex.EncodeToString(sum[:]), ProviderKind: "builtin", ConfigurationProjection: d.projection, RequiredCapabilities: []string{d.capability}})
	}
	sort.Slice(c.Components, func(i, j int) bool { return c.Components[i].ComponentID < c.Components[j].ComponentID })
	all := []string{}
	for _, d := range c.Components {
		all = append(all, d.ComponentID)
	}
	c.Templates = []domain.GameplayTemplateDescriptor{
		{TemplateID: "builtin.branching_story", Version: "1.0.0", RequiredComponentIDs: []string{"builtin.public_choices", "builtin.scene_transitions", "builtin.story"}, AllowedComponentIDs: []string{"builtin.public_choices", "builtin.relationships", "builtin.scene_transitions", "builtin.story"}},
		{TemplateID: "builtin.exploration_story", Version: "1.0.0", RequiredComponentIDs: []string{"builtin.exploration", "builtin.story"}, AllowedComponentIDs: []string{"builtin.exploration", "builtin.inventory", "builtin.relationships", "builtin.story"}},
		{TemplateID: "builtin.narrative_story", Version: "1.0.0", RequiredComponentIDs: []string{"builtin.story"}, AllowedComponentIDs: []string{"builtin.public_choices", "builtin.relationships", "builtin.story"}},
		{TemplateID: "builtin.sandbox_story", Version: "1.0.0", RequiredComponentIDs: []string{"builtin.story"}, AllowedComponentIDs: all},
	}
	raw, _ := json.Marshal(c)
	var object map[string]any
	json.Unmarshal(raw, &object)
	delete(object, "registryHash")
	encoded, _ := json.Marshal(object)
	c.RegistryHash, _ = wire.CanonicalHash(encoded)
	return c
}

func (d *Decoder) ReadGameplayComponentCatalog() ([]byte, error) {
	if d == nil || d.validator == nil {
		return nil, domain.ErrInvalid
	}
	raw, err := json.Marshal(installedGameplayCatalog())
	if err != nil {
		return nil, domain.ErrInvalid
	}
	raw, err = jsoncanonicalizer.Transform(raw)
	if err != nil || d.validator.Validate("#/$defs/GameplayComponentCatalogV1", raw) != nil {
		return nil, domain.ErrInvalid
	}
	return raw, nil
}

// GameplayComponentProjection reads only the fixed author-rule fields for a
// registered handler. It cannot interpret an expression, script or remote URL.
func GameplayComponentProjection(raw []byte) (map[string]json.RawMessage, error) {
	var d struct {
		EntrySceneID string
		Scenes       []struct {
			SceneID                    string
			CharacterIDs               []string
			AuthoredChoices            []domain.AuthoredChoiceTemplate
			AuthoredChoiceConsequences []domain.AuthoredChoiceConsequences
			AuthoredSceneTransitions   []domain.AuthoredSceneTransitions
		}
		WorldAuthoring *struct{ Gameplay *domain.WorldGameplay }
	}
	if json.Unmarshal(raw, &d) != nil || len(d.Scenes) == 0 {
		return nil, domain.ErrInvalid
	}
	sort.Slice(d.Scenes, func(i, j int) bool { return d.Scenes[i].SceneID < d.Scenes[j].SceneID })
	var original struct{ Scenes []struct{ SceneID string } }
	json.Unmarshal(raw, &original)
	entry := d.EntrySceneID
	if entry == "" {
		entry = original.Scenes[0].SceneID
	}
	sceneCatalog, choices, consequences, transitions := []any{}, []any{}, []any{}, []any{}
	for _, s := range d.Scenes {
		cast := append([]string{}, s.CharacterIDs...)
		sort.Strings(cast)
		sceneCatalog = append(sceneCatalog, map[string]any{"sceneId": s.SceneID, "characterIds": cast})
		if len(s.AuthoredChoices) > 0 {
			choices = append(choices, map[string]any{"sceneId": s.SceneID, "authoredChoices": s.AuthoredChoices})
		}
		if len(s.AuthoredChoiceConsequences) > 0 {
			consequences = append(consequences, map[string]any{"sceneId": s.SceneID, "authoredChoiceConsequences": s.AuthoredChoiceConsequences})
		}
		if len(s.AuthoredSceneTransitions) > 0 {
			transitions = append(transitions, map[string]any{"sceneId": s.SceneID, "authoredSceneTransitions": s.AuthoredSceneTransitions})
		}
	}
	g := domain.WorldGameplay{Items: []domain.WorldItem{}, Hotspots: []domain.WorldHotspot{}, RelationshipRules: []domain.WorldRelationshipRule{}}
	if d.WorldAuthoring != nil && d.WorldAuthoring.Gameplay != nil {
		g = *d.WorldAuthoring.Gameplay
		g.Items = append([]domain.WorldItem{}, g.Items...)
		g.Hotspots = append([]domain.WorldHotspot{}, g.Hotspots...)
		g.RelationshipRules = append([]domain.WorldRelationshipRule{}, g.RelationshipRules...)
	}
	sort.Slice(g.Items, func(i, j int) bool { return g.Items[i].ItemID < g.Items[j].ItemID })
	sort.Slice(g.Hotspots, func(i, j int) bool { return g.Hotspots[i].HotspotID < g.Hotspots[j].HotspotID })
	sort.Slice(g.RelationshipRules, func(i, j int) bool { return g.RelationshipRules[i].RuleID < g.RelationshipRules[j].RuleID })
	values := map[string]any{"builtin.story": map[string]any{"entrySceneId": entry, "scenes": sceneCatalog}}
	if len(choices) > 0 {
		values["builtin.public_choices"] = choices
	}
	if len(consequences) > 0 || len(g.RelationshipRules) > 0 {
		values["builtin.relationships"] = map[string]any{"authoredChoiceConsequences": consequences, "relationshipRules": g.RelationshipRules}
	}
	if len(transitions) > 0 {
		values["builtin.scene_transitions"] = transitions
	}
	if len(g.Items) > 0 {
		values["builtin.inventory"] = g.Items
	}
	if len(g.Hotspots) > 0 {
		values["builtin.exploration"] = g.Hotspots
	}
	result := map[string]json.RawMessage{}
	for id, v := range values {
		encoded, e := json.Marshal(v)
		if e != nil {
			return nil, domain.ErrInvalid
		}
		encoded, e = jsoncanonicalizer.Transform(encoded)
		if e != nil {
			return nil, domain.ErrInvalid
		}
		result[id] = encoded
	}
	return result, nil
}

// ValidateGameplayComponents is called for every create/update and every exact
// saved-version playtest compile. It does not rewrite the user's request bytes.
func (d *Decoder) ValidateGameplayComponents(raw []byte) error {
	var header map[string]json.RawMessage
	if json.Unmarshal(raw, &header) != nil {
		return domain.ErrInvalid
	}
	assemblyRaw, present := header["componentAssembly"]
	if !present {
		return nil
	}
	if d == nil || d.validator == nil || d.validator.Validate("#/$defs/GameplayComponentAssemblyV1", assemblyRaw) != nil {
		return domain.ErrInvalid
	}
	var a domain.GameplayComponentAssembly
	if json.Unmarshal(assemblyRaw, &a) != nil {
		return domain.ErrInvalid
	}
	c := installedGameplayCatalog()
	if a.SchemaVersion != "1" || a.Protocol != c.Protocol || a.RegistryVersion != c.RegistryVersion || a.RegistryHash != c.RegistryHash {
		return domain.ErrUnsupportedDraft
	}
	var template *domain.GameplayTemplateDescriptor
	for i := range c.Templates {
		if c.Templates[i].TemplateID == a.TemplateID && c.Templates[i].Version == a.TemplateVersion {
			template = &c.Templates[i]
			break
		}
	}
	if template == nil {
		return domain.ErrUnsupportedDraft
	}
	projections, err := GameplayComponentProjection(raw)
	if err != nil {
		return err
	}
	if len(a.Components) != len(projections) {
		return domain.ErrInvalid
	}
	installed := map[string]domain.GameplayComponentDescriptor{}
	for _, d := range c.Components {
		installed[d.ComponentID] = d
	}
	allowed := map[string]bool{}
	for _, id := range template.AllowedComponentIDs {
		allowed[id] = true
	}
	seen, capabilities := map[string]bool{}, map[string]bool{}
	last := ""
	for _, r := range a.Components {
		d, exists := installed[r.ComponentID]
		projection, active := projections[r.ComponentID]
		if !exists || !active || !allowed[r.ComponentID] || seen[r.ComponentID] || r.ComponentID <= last || r.Version != d.Version || r.ImplementationHash != d.ImplementationHash {
			return domain.ErrUnsupportedDraft
		}
		actual, e := wire.CanonicalHash(projection)
		if e != nil || actual != r.ConfigurationHash {
			return domain.ErrInvalid
		}
		seen[r.ComponentID] = true
		last = r.ComponentID
		for _, cap := range d.RequiredCapabilities {
			capabilities[cap] = true
		}
	}
	for _, id := range template.RequiredComponentIDs {
		if !seen[id] {
			return domain.ErrInvalid
		}
	}
	expected := []string{}
	for cap := range capabilities {
		expected = append(expected, cap)
	}
	sort.Strings(expected)
	if strings.Join(expected, "\n") != strings.Join(a.RequiredCapabilities, "\n") {
		return domain.ErrUnsupportedDraft
	}
	return nil
}
