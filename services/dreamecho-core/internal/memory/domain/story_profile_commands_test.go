package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func storyCommandFixture() StoryProfileCommandRequest {
	return StoryProfileCommandRequest{StoryProfileTargetQuery: StoryProfileTargetQuery{SchemaVersion: "1", Protocol: StoryProfileCommandProtocol, ObserverID: "de_character_00000000000000000000000001", Purpose: "story_generation", WorldRevision: 7, Target: StoryProfileTarget{MemoryID: "de_memory_00000000000000000000000001", MemoryRevision: 2, OriginScope: json.RawMessage(`{"tenantId":"de_tenant_00000000000000000000000001","instanceId":"de_instance_00000000000000000000000001","branchId":"de_branch_00000000000000000000000001"}`), RecordHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", PrimarySource: SourceRef{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1, ContentHash: "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}, Layer: "l4_semantic", FactID: "de_fact_00000000000000000000000001", FactRevision: 1}}, Action: "confirm", Statement: "I explicitly say I prefer exploring this story."}
}

func TestStoryCommandLearningEvidenceKeepsWorldInteractionThresholdAndNoWireAuthority(t *testing.T) {
	s, c := learningPolicyFixture()
	source := "de_source_00000000000000000000000009"
	group := "de_evidencegroup_00000000000000000000000009"
	statement := LearningEvidence{CommandOperationID: "de_operation_00000000000000000000000009", Source: SourceRef{SourceID: source, SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}, EvidenceGroupID: group, ObservationID: "de_observation_00000000000000000000000009", AcquisitionID: "de_acquisition_00000000000000000000000009", Kind: "memory", ObservedAt: s.Now.Add(-time.Second), Complete: true, Acquired: true, GenerationAllowed: true}
	if !learningEvidenceOriginAdmitted(statement) {
		t.Fatal("real separately proved command origin rejected")
	}
	encoded, _ := json.Marshal(statement)
	if strings.Contains(string(encoded), "CommandOperationID") || strings.Contains(string(encoded), statement.CommandOperationID) {
		t.Fatal("internal proof leaked into typed wire/job JSON")
	}
	s.Evidence = append(s.Evidence, statement)
	c.SourceIDs = append(c.SourceIDs, source)
	c.EvidenceGroupIDs = append(c.EvidenceGroupIDs, group)
	d, e := PlanLearning(DefaultLearningPolicy(), s, c)
	if e != nil || d.Disposition != "accepted" || d.IndependentSources != 2 {
		t.Fatal("actual command was counted as another independent World turn or rejected", d, e)
	}
	s.Evidence = []LearningEvidence{statement}
	c.SourceIDs = []string{source}
	c.EvidenceGroupIDs = []string{group}
	c.CounterEvidenceGroupIDs = nil
	d, e = PlanLearning(DefaultLearningPolicy(), s, c)
	if e != nil || d.Disposition == "accepted" {
		t.Fatal("player declaration alone fabricated independent World support", d, e)
	}
	c.Layer = "L5"
	c.ViewKind = "CHARACTER_PERSPECTIVE"
	d, e = PlanLearning(DefaultLearningPolicy(), s, c)
	if e != nil || d.Disposition == "accepted" {
		t.Fatal("player chose a persistent character belief without real interactions", d, e)
	}
	statement.OriginTurnID = "de_turn_00000000000000000000000009"
	if learningEvidenceOriginAdmitted(statement) {
		t.Fatal("command provenance carried fake World origin")
	}
}
func TestStoryProfileCommandRequiresEntireSubmittedStatementAndClosedFields(t *testing.T) {
	c := storyCommandFixture()
	raw, _ := json.Marshal(c)
	if _, e := DecodeStoryProfileCommand(raw); e != nil {
		t.Fatal(e)
	}
	c.Statement = ""
	raw, _ = json.Marshal(c)
	if _, e := DecodeStoryProfileCommand(raw); e == nil {
		t.Fatal("confirm-only request copied old inference")
	}
	var v map[string]any
	raw, _ = json.Marshal(storyCommandFixture())
	json.Unmarshal(raw, &v)
	v["walletCredit"] = 1
	raw, _ = json.Marshal(v)
	if _, e := DecodeStoryProfileCommand(raw); e == nil {
		t.Fatal("unbounded side effect field accepted")
	}
}
func TestStoryProfileCommandSeparatesSemanticConfirmationFromRelationshipFeedback(t *testing.T) {
	c := storyCommandFixture()
	c.Action = "relationship_feedback"
	raw, _ := json.Marshal(c)
	if _, e := DecodeStoryProfileCommand(raw); e == nil {
		t.Fatal("L4 target treated as relationship authority")
	}
	c.Target.Layer = "l5_relationship"
	c.Target.FactID = ""
	c.Target.FactRevision = 0
	revision := uint64(4)
	c.Target.RelationshipRevision = &revision
	raw, _ = json.Marshal(c)
	if _, e := DecodeStoryProfileCommand(raw); e != nil {
		t.Fatal(e)
	}
	c.Action = "confirm"
	raw, _ = json.Marshal(c)
	if _, e := DecodeStoryProfileCommand(raw); e == nil {
		t.Fatal("player directly confirmed character belief")
	}
}
