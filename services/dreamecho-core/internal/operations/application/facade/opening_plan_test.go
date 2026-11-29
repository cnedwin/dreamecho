package facade

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
)

func openingFixture(t *testing.T) InitialOpeningCommand {
	t.Helper()
	s := Scope{TenantID: "de_tenant_00000000000000000000000001", PrincipalID: "de_principal_00000000000000000000000001", Region: "test", InstanceID: "de_instance_00000000000000000000000001", BranchID: "de_branch_00000000000000000000000001"}
	actor := "de_character_00000000000000000000000001"
	p := content.PublicWorldProjectionV5{SchemaVersion: "5", CompilerPolicy: content.PlaytestProjectionPolicyV5, Scene: content.PublicWorldSceneV5{SceneID: "de_scene_00000000000000000000000001", CharacterIDs: []string{actor}}, Characters: []content.PublicWorldCharacterV5{{CharacterID: actor, DisplayName: "Author actor"}}, WorldStory: content.PublicWorldStoryV5{Opening: content.PublicWorldOpeningV5{Narration: "The door is open.", Lines: []content.PublicWorldOpeningLineV5{{CharacterID: actor, Action: "wave", Dialogue: "Welcome."}}, Suggestions: []string{"Ask about the door"}}}}
	raw, _ := json.Marshal(p)
	raw, _ = canonical(raw)
	source := memory.SourceRef{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1, ContentHash: hash(raw)}
	witnesses := []memory.InitialOpeningWitness{}
	for index, purpose := range []string{"story_generation", "character_response"} {
		id := "de_acquisition_00000000000000000000000001"
		if index == 1 {
			id = "de_acquisition_00000000000000000000000002"
		}
		witnesses = append(witnesses, memory.InitialOpeningWitness{AcquisitionID: id, ObserverCharacterID: actor, Purpose: purpose, AcquisitionKind: "INITIAL", ObservationID: "de_observation_00000000000000000000000001", AcquiredAt: "2026-11-01T00:00:00Z"})
	}
	manifest := memory.SourceManifest{Sources: []memory.SourceRef{source}}
	manifest.ManifestHash = jsonHash(map[string]any{"sources": manifest.Sources, "governanceRevision": manifest.GovernanceRevision})
	return InitialOpeningCommand{Scope: s, ContentVersion: "sha256:" + strings.Repeat("a", 64), EntryBindingHash: "sha256:" + strings.Repeat("b", 64), Locale: "en-US", Evidence: memory.InitialOpeningEvidence{Ingress: memory.PlaytestIngress{Source: source, ProjectionJSON: raw, SceneID: p.Scene.SceneID, Manifest: manifest}, Witnesses: witnesses, ValidUntil: time.Date(2026, 11, 1, 0, 10, 0, 0, time.UTC)}}
}

func TestInitialOpeningUsesSavedSourceAndRealInitialObservations(t *testing.T) {
	c := openingFixture(t)
	a, err := BuildInitialOpeningPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	b, err := BuildInitialOpeningPlan(c)
	if err != nil || a.BodyHash != b.BodyHash || string(a.JSON) != string(b.JSON) {
		t.Fatal("repeat reads must keep the original score identity")
	}
	var p map[string]any
	if json.Unmarshal(a.JSON, &p) != nil {
		t.Fatal("plan")
	}
	for _, forbidden := range []string{"turnId", "runId", "committedEventId", "decisionPoints", "wallet", "reward"} {
		if _, exists := p[forbidden]; exists {
			t.Fatalf("opening fabricated %s", forbidden)
		}
	}
	if p["initialWorldRevision"] != float64(0) || p["knowledgeBasis"] != "existing_initial_entry" {
		t.Fatal("opening must stay an initial source presentation")
	}
	cues := p["orderedCues"].([]any)
	var text []string
	for _, item := range cues {
		cue := item.(map[string]any)
		if v, ok := cue["approvedText"].(string); ok {
			text = append(text, v)
		}
		if cue["type"] == "dialogue" && cue["observationId"] != c.Evidence.Witnesses[0].ObservationID {
			t.Fatal("fabricated observation")
		}
	}
	if strings.Join(text, "|") != "The door is open.|wave|Welcome." {
		t.Fatalf("authored order/text changed: %v", text)
	}
}

func TestInitialOpeningRejectsMissingPurposeAbsentSpeakerAndChangedSource(t *testing.T) {
	for _, mutate := range []func(*InitialOpeningCommand){
		func(c *InitialOpeningCommand) { c.Evidence.Witnesses = c.Evidence.Witnesses[:1] },
		func(c *InitialOpeningCommand) { c.Evidence.Witnesses[0].ObservationID = "" },
		func(c *InitialOpeningCommand) { c.Evidence.Witnesses[0].AcquisitionKind = "OBSERVED" },
		func(c *InitialOpeningCommand) { c.Evidence.Witnesses[0].EventSequence = 1 },
		func(c *InitialOpeningCommand) {
			c.Evidence.Ingress.Source.ContentHash = "sha256:" + strings.Repeat("c", 64)
		},
		func(c *InitialOpeningCommand) {
			c.Evidence.Ingress.ProjectionJSON = []byte(strings.ReplaceAll(string(c.Evidence.Ingress.ProjectionJSON), "\"wave\"", "\"Changed action\""))
		},
		func(c *InitialOpeningCommand) {
			var p content.PublicWorldProjectionV5
			json.Unmarshal(c.Evidence.Ingress.ProjectionJSON, &p)
			p.WorldStory.Opening.Lines[0].CharacterID = "de_character_00000000000000000000000002"
			raw, _ := json.Marshal(p)
			c.Evidence.Ingress.ProjectionJSON, _ = canonical(raw)
			c.Evidence.Ingress.Source.ContentHash = hash(c.Evidence.Ingress.ProjectionJSON)
			c.Evidence.Ingress.Manifest.Sources[0] = c.Evidence.Ingress.Source
			c.Evidence.Ingress.Manifest.ManifestHash = jsonHash(map[string]any{"sources": c.Evidence.Ingress.Manifest.Sources, "governanceRevision": c.Evidence.Ingress.Manifest.GovernanceRevision})
		},
	} {
		c := openingFixture(t)
		mutate(&c)
		if _, err := BuildInitialOpeningPlan(c); err == nil {
			t.Fatal("incomplete or mismatched initial evidence admitted")
		}
	}
}
