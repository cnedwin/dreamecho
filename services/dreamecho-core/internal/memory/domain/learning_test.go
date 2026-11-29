package domain

import (
	"strings"
	"testing"
	"time"
)

func learningPolicyFixture() (LearningSnapshot, LearningCandidate) {
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	id := func(kind, seed string) string { return learningIdentity(kind, seed) }
	s := LearningSnapshot{Scope: Scope{TenantID: id("tenant", "t"), PrincipalID: id("principal", "p"), Region: "local", InstanceID: id("instance", "i"), BranchID: id("branch", "b")}, ObserverID: id("character", "actor"), TurnID: id("turn", "current"), RunID: id("run", "current"), Now: now, RunDeadline: now.Add(time.Hour), Governance: Governance{LearningEnabled: true, CutoffAt: now}}
	c := LearningCandidate{CandidateID: id("candidate", "candidate"), Layer: "L4", ObserverID: s.ObserverID, ViewKind: "CHARACTER_PERSPECTIVE", Facet: "story_preference", Purpose: "character_response", Summary: "Prefers quiet scenes, except when explicitly choosing an action scene."}
	for _, seed := range []string{"first", "second"} {
		group, source := id("evidencegroup", seed), id("source", seed)
		c.EvidenceGroupIDs = append(c.EvidenceGroupIDs, group)
		c.SourceIDs = append(c.SourceIDs, source)
		s.Evidence = append(s.Evidence, LearningEvidence{Source: SourceRef{SourceID: source, SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("0", 64)}, EvidenceGroupID: group, ObservationID: id("observation", seed), AcquisitionID: id("acquisition", seed), OriginTurnID: id("turn", seed), OriginRunID: id("run", seed), Kind: "message", EventSequence: 1, ObservedAt: now.Add(-time.Minute), Acquired: true, GenerationAllowed: true, Complete: true})
	}
	return s, c
}

func TestWorkingLearningNeverOutlivesItsEarliestEvidence(t *testing.T) {
	s, c := learningPolicyFixture()
	c.Layer = "L1"
	deadline := s.Now.Add(time.Second)
	s.Evidence[0].ValidUntil = &deadline
	d, err := PlanLearning(DefaultLearningPolicy(), s, c)
	if err != nil || d.Disposition != "accepted" || d.ValidUntil == nil || !d.ValidUntil.Equal(deadline) {
		t.Fatalf("working memory exceeded source validity: %#v %v", d, err)
	}
}

func TestSemanticLearningCountsOriginalInteractionsRatherThanEchoes(t *testing.T) {
	s, c := learningPolicyFixture()
	s.Evidence[1].OriginTurnID = s.Evidence[0].OriginTurnID
	d, err := PlanLearning(DefaultLearningPolicy(), s, c)
	if err != nil || d.Disposition != "held" || d.IndependentSources != 1 {
		t.Fatalf("echo counted as independent confirmation: %#v %v", d, err)
	}
	s.Evidence[1].OriginTurnID = learningIdentity("turn", "independent")
	d, err = PlanLearning(DefaultLearningPolicy(), s, c)
	if err != nil || d.Disposition != "accepted" || d.IndependentSources != 2 {
		t.Fatalf("independent evidence not admitted: %#v %v", d, err)
	}
}

func TestStoryLearningCannotWriteAnAccountViewOrDropAnEvidenceQualifier(t *testing.T) {
	s, c := learningPolicyFixture()
	c.ViewKind = "ACCOUNT"
	d, err := PlanLearning(DefaultLearningPolicy(), s, c)
	if err != nil || d.Disposition != "rejected" || d.Reason != "account_learning_requires_explicit_account_command" {
		t.Fatalf("account profile inferred from roleplay: %#v %v", d, err)
	}
	c.ViewKind = "CHARACTER_PERSPECTIVE"
	c.SourceIDs = c.SourceIDs[:1]
	d, err = PlanLearning(DefaultLearningPolicy(), s, c)
	if err != nil || d.Disposition != "held" || d.Reason != "incomplete_evidence_group" {
		t.Fatalf("partial evidence admitted: %#v %v", d, err)
	}
}

func TestForgottenConclusionCannotReappearFromRetainedEvidence(t *testing.T) {
	s, c := learningPolicyFixture()
	s.Suppressions = []LearningSuppression{{Facet: c.Facet, Purpose: c.Purpose, SourceID: c.SourceIDs[0], ConclusionEvidenceOnly: true}}
	d, err := PlanLearning(DefaultLearningPolicy(), s, c)
	if err != nil || d.Disposition != "held" || d.Reason != "profile_suppressed" {
		t.Fatalf("forgotten conclusion resurrected: %#v %v", d, err)
	}
	c.Facet = "different_story_facet"
	d, err = PlanLearning(DefaultLearningPolicy(), s, c)
	if err != nil || d.Disposition != "accepted" {
		t.Fatalf("independent facet blocked: %#v %v", d, err)
	}
	c.Facet = s.Suppressions[0].Facet
	s.Suppressions[0].SourceID = learningIdentity("source", "other retained conversation")
	d, err = PlanLearning(DefaultLearningPolicy(), s, c)
	if err != nil || d.Disposition != "accepted" {
		t.Fatalf("new independent evidence blocked: %#v %v", d, err)
	}
	s.Suppressions[0].SourceID = c.SourceIDs[0]
	c.Layer = "L3"
	d, err = PlanLearning(DefaultLearningPolicy(), s, c)
	if err != nil || d.Disposition != "accepted" {
		t.Fatalf("retained observation blocked by conclusion control: %#v %v", d, err)
	}
}
