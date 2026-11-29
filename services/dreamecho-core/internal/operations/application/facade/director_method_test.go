package facade

import (
	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func directorFixture(t *testing.T) (DirectorPublicInput, content.DirectorConfiguration, time.Time) {
	t.Helper()
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	s := Scope{TenantID: "de_tenant_00000000000000000000000001", PrincipalID: "de_principal_00000000000000000000000001", Region: "local", InstanceID: "de_instance_00000000000000000000000001", BranchID: "de_branch_00000000000000000000000001"}
	a, b, scene := "de_character_00000000000000000000000001", "de_character_00000000000000000000000002", "de_scene_00000000000000000000000001"
	c := content.DirectorConfiguration{SchemaVersion: "1", Protocol: DirectorProtocol, Method: content.DirectorMethodDefinition{MethodID: "builtin.public_scene_guidance", Mode: "deterministic_local", Focus: "dialogue", MaxSuggestions: 3, MaxDepth: 1, DeadlineMS: 500, FailurePolicy: "controlled_fallback", Expression: "smile", Gesture: "nod", Intensity: 40}, Prompts: []content.DirectorPrompt{{PromptID: "de_record_00000000000000000000000001", Category: "event_prompt", SceneID: scene, Title: "A possible next chapter", Message: "Something could happen here."}}}
	p := content.PublicWorldProjectionV5{SchemaVersion: "5", CompilerPolicy: content.PlaytestProjectionPolicyV5, Scene: content.PublicWorldSceneV5{SceneID: scene, Title: "Public scene", Description: "Public setting", CharacterIDs: []string{a, b}}, Characters: []content.PublicWorldCharacterV5{{CharacterID: a, DisplayName: "First", PublicDescription: "Public role"}, {CharacterID: b, DisplayName: "Second", PublicDescription: "Public role"}}}
	p.Scenes = []content.PublicWorldSceneV5{p.Scene}
	raw, _ := json.Marshal(p)
	var source map[string]any
	json.Unmarshal(raw, &source)
	source["worldStory"].(map[string]any)["directorConfiguration"] = c
	raw, _ = json.Marshal(source)
	ref := memory.SourceRef{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1, ContentHash: hash(raw)}
	manifest := memory.SourceManifest{Sources: []memory.SourceRef{ref}}
	manifest.ManifestHash = jsonHash(map[string]any{"sources": manifest.Sources, "governanceRevision": manifest.GovernanceRevision})
	ingress := memory.PlaytestIngress{ProjectionJSON: raw, Source: ref, Manifest: manifest, SceneID: scene}
	w := world.WorldState{Revision: 7, SceneID: scene, PresentationSceneID: scene, PresentCharacterIDs: []string{a, b}, SceneCatalog: []world.StoryScene{{SceneID: scene, CharacterIDs: []string{a, b}}}}
	input, configuration, err := BuildDirectorPublicInput(s, ingress, w, now)
	if err != nil {
		t.Fatal(err)
	}
	return input, configuration, now
}

func TestDirectorPublicMethodProducesOnlyCurrentCatalogReferencesAndNoStateAuthority(t *testing.T) {
	input, c, now := directorFixture(t)
	proposal, err := ProposeLocalDirector(input, c, now)
	if err != nil {
		t.Fatal(err)
	}
	if ValidateDirectorProposal(input, c, proposal) != nil {
		t.Fatal("local structured proposal not admitted")
	}
	if len(proposal.Candidates) != 2 || proposal.Candidates[0].Kind != "public_stage" || proposal.Candidates[1].Kind != "configured_prompt" {
		t.Fatal("expected current public stage and hypothetical catalog prompt", proposal)
	}
	plan := directorGuidancePlan(input, c, proposal, "sha256:"+strings.Repeat("a", 64))
	raw, _ := json.Marshal(plan)
	for _, forbidden := range []string{"turnId", "runId", "committedEventId", "wallet", "acquisitionId", "private_body.read", "hiddenMotives", "speechDirection"} {
		if strings.Contains(string(raw), "\""+forbidden+"\"") {
			t.Fatalf("guidance fabricated or loaded %s", forbidden)
		}
	}
	if input.Budget.ProviderCalls != 0 || input.Budget.Kind != "unfunded_pre_turn_read" {
		t.Fatal("pre-turn read minted a funded model budget")
	}
}
func TestDirectorModelModeDeadlineAndAdditionalBudgetFailBeforeExecution(t *testing.T) {
	input, c, now := directorFixture(t)
	c.Method.Mode = "requires_model_dispatch"
	input.MethodVersion = jsonHash(c)
	if _, err := ProposeLocalDirector(input, c, now); !errors.Is(err, ErrDirectorModelDispatchRequired) {
		t.Fatal("model mode ran without independent durable procurement", err)
	}
	input, c, now = directorFixture(t)
	if _, err := ProposeLocalDirector(input, c, now.Add(time.Second)); err == nil {
		t.Fatal("elapsed method deadline extended")
	}
	input.Budget.ProviderCalls = 1
	if _, err := ProposeLocalDirector(input, c, now); err == nil {
		t.Fatal("method declaration bought a provider call")
	}
}
func TestDirectorProposalCannotCreateEventsGrantItemsOrNameAbsentActors(t *testing.T) {
	for _, mutate := range []func(*DirectorProposal){func(p *DirectorProposal) { p.Candidates[0].Kind = "grant_item" }, func(p *DirectorProposal) { p.Candidates[0].CharacterID = "de_character_00000000000000000000000099" }, func(p *DirectorProposal) { p.Candidates[1].PromptID = "de_record_00000000000000000000000099" }, func(p *DirectorProposal) { p.ExpectedWorldRevision++ }, func(p *DirectorProposal) { p.SourceManifest.ManifestHash = "sha256:" + strings.Repeat("f", 64) }} {
		input, c, now := directorFixture(t)
		p, err := ProposeLocalDirector(input, c, now)
		if err != nil {
			t.Fatal(err)
		}
		mutate(&p)
		if ValidateDirectorProposal(input, c, p) == nil {
			t.Fatal("unconfigured/foreign authoritative claim admitted")
		}
	}
}
