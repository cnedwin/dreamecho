package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func learningCommandFixture() LearningJobCommand {
	id := func(kind string) string { return "de_" + kind + "_00000000000000000000000001" }
	hash := "sha256:" + strings.Repeat("a", 64)
	c := LearningJobCommand{SchemaVersion: "1", PolicyVersion: DefaultLearningPolicy().Version,
		JobID: id("job"), OriginalJobID: id("job"), TurnID: id("turn"), RunID: id("run"), CommitKey: id("commit"), InputFingerprint: hash,
		ServiceLogin: "dreamecho_test_worker", SceneID: id("scene"), WorldEventID: id("event"), CandidateSourceID: id("source"),
		DeliverySourceID: "de_source_00000000000000000000000002", AcceptedSessionEpoch: 0, AcceptedAuthorizationVersion: 1,
		Binding:     LearningCandidateBinding{CandidateID: id("candidate"), CommitAttemptID: id("commitattempt"), ContextReceiptID: id("context"), ContextHash: hash, SourceManifestHash: hash, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1},
		Experiences: []CommittedExperienceCertificate{}}
	c.Binding.Identity = LearningOriginalIdentity{c.TurnID, c.RunID, c.CommitKey, c.InputFingerprint}
	return c
}

func TestLearningCommandExactWireAndOriginalIdentity(t *testing.T) {
	c := learningCommandFixture()
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeLearningJobCommand(raw)
	if err != nil || got.Binding.Identity != c.Binding.Identity || got.Experiences == nil {
		t.Fatalf("round trip: %#v %v", got, err)
	}
	c.Experiences = []CommittedExperienceCertificate{{ObservationID: "de_observation_00000000000000000000000001", ObserverID: "de_character_00000000000000000000000001", SceneID: c.SceneID, TurnID: c.TurnID, RunID: c.RunID, EventID: c.WorldEventID, Kind: "approved_delivery", Source: CommittedExperienceSource{c.DeliverySourceID, 1, c.InputFingerprint}, EventSequence: 1, WorldRevision: 1, OccurredAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)}}
	raw, _ = json.Marshal(c)
	if _, err := DecodeLearningJobCommand(raw); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*LearningJobCommand){
		"foreign identity":           func(v *LearningJobCommand) { v.Binding.Identity.TurnID = "de_turn_00000000000000000000000002" },
		"foreign observation":        func(v *LearningJobCommand) { v.Experiences[0].RunID = "de_run_00000000000000000000000002" },
		"candidate is not delivered": func(v *LearningJobCommand) { v.Experiences[0].Source.SourceID = v.CandidateSourceID },
		"duplicated observation":     func(v *LearningJobCommand) { v.Experiences = append(v.Experiences, v.Experiences[0]) },
		"counter overflow":           func(v *LearningJobCommand) { v.Binding.Fence = PreferenceMaxCounter + 1 },
		"unsupported version":        func(v *LearningJobCommand) { v.SchemaVersion = "2" },
		"unsupported policy":         func(v *LearningJobCommand) { v.PolicyVersion = "other" },
		"nil array":                  func(v *LearningJobCommand) { v.Experiences = nil },
	} {
		t.Run(name, func(t *testing.T) {
			var v LearningJobCommand
			if json.Unmarshal(raw, &v) != nil {
				t.Fatal("fixture")
			}
			change(&v)
			b, _ := json.Marshal(v)
			if _, err := DecodeLearningJobCommand(b); err == nil {
				t.Fatal("invalid command accepted")
			}
		})
	}
}

func TestLearningCommandRejectsAmbiguousOrIncompleteJSON(t *testing.T) {
	raw, _ := json.Marshal(learningCommandFixture())
	for name, b := range map[string][]byte{
		"unknown":                     []byte(strings.Replace(string(raw), `"schemaVersion":"1"`, `"schemaVersion":"1","unexpected":true`, 1)),
		"duplicate":                   []byte(strings.Replace(string(raw), `"schemaVersion":"1"`, `"schemaVersion":"1","schemaVersion":"1"`, 1)),
		"missing zero counter":        []byte(strings.Replace(string(raw), `"acceptedSessionEpoch":0,`, "", 1)),
		"missing nested zero counter": []byte(strings.Replace(string(raw), `"expectedRevision":0,`, "", 1)),
		"duplicate nested":            []byte(strings.Replace(string(raw), `"expectedRevision":0`, `"expectedRevision":0,"expectedRevision":0`, 1)),
		"trailing":                    append(append([]byte{}, raw...), []byte(` {}`)...),
		"too large":                   []byte(strings.Repeat(" ", 262145)),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeLearningJobCommand(b); err == nil {
				t.Fatal("ambiguous command accepted")
			}
		})
	}
}
