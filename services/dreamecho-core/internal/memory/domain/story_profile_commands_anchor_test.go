package domain

import (
	"strings"
	"testing"
	"time"
)

func TestStoryCommandToldCannotBecomeAutomaticWorldAnchor(t *testing.T) {
	for _, layer := range []string{"L3", "L4", "L5"} {
		t.Run(layer, func(t *testing.T) {
			s, c := learningPolicyFixture()
			c.Layer = layer
			s.Evidence[0].ObservationID = "de_observation_00000000000000000000000010"
			s.Evidence[0].EventSequence = 4
			s.Evidence[1].ObservationID = "de_observation_00000000000000000000000011"
			command := LearningEvidence{CommandOperationID: "de_operation_00000000000000000000000001", Source: SourceRef{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}, EvidenceGroupID: "de_evidencegroup_00000000000000000000000001", ObservationID: "de_observation_00000000000000000000000001", AcquisitionID: "de_acquisition_00000000000000000000000001", Kind: "memory", ObservedAt: s.Now.Add(-time.Second), Complete: true, Acquired: true, GenerationAllowed: true}
			s.Evidence = append(s.Evidence, command)
			c.SourceIDs = append(c.SourceIDs, command.Source.SourceID)
			c.EvidenceGroupIDs = append(c.EvidenceGroupIDs, command.EvidenceGroupID)
			d, err := PlanLearning(DefaultLearningPolicy(), s, c)
			if err != nil || d.Disposition != "accepted" || d.AnchorObservationID != s.Evidence[0].ObservationID || d.AnchorAcquisitionID != s.Evidence[0].AcquisitionID || d.EventSequence != 4 {
				t.Fatalf("command TOLD replaced the real World anchor: %#v %v", d, err)
			}
			contains := func(values []string, target string) bool {
				for _, v := range values {
					if v == target {
						return true
					}
				}
				return false
			}
			if d.IndependentSources != 2 || len(d.Sources) != 3 || !contains(d.ObservationIDs, command.ObservationID) || !contains(d.AcquisitionIDs, command.AcquisitionID) || !contains(d.EvidenceGroupIDs, command.EvidenceGroupID) {
				t.Fatalf("command evidence was dropped or counted as an independent World interaction: %#v", d)
			}
		})
	}
}
