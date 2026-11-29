package postgres

import (
	facade "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/memory/domain"
	"strings"
	"testing"
)

func TestStoryProfileCommandNamespaceBindsOriginalBranchSourceAndFactCAS(t *testing.T) {
	s, q, _, evidence, _ := storyProfilesFixture()
	body := evidence[0]["memory"].(map[string]any)
	q0 := domain.StoryProfileTargetQuery{SchemaVersion: "1", Protocol: domain.StoryProfileCommandProtocol, ObserverID: q.ObserverID, Purpose: "story_generation", Target: domain.StoryProfileTarget{MemoryID: stringValue(body["memoryId"]), MemoryRevision: 1, OriginScope: mustJSON(body["scope"]), Layer: "l4_semantic", FactID: "de_fact_00000000000000000000000001", FactRevision: 1, PrimarySource: domain.SourceRef{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}}}
	expected, e := storyProfileTargetBinding(s, q0)
	if e != nil {
		t.Fatal(e)
	}
	actual, e := facade.StoryProfileCommandTargetBinding(facade.Scope(s), q0)
	if e != nil || actual != expected {
		t.Fatal("public/repository target namespace diverged", e)
	}
	other := q0
	other.Target.FactRevision++
	changed, _ := storyProfileTargetBinding(s, other)
	if changed == expected {
		t.Fatal("fact CAS omitted")
	}
	other = q0
	other.Target.PrimarySource.ContentHash = "sha256:" + strings.Repeat("b", 64)
	changed, _ = storyProfileTargetBinding(s, other)
	if changed == expected {
		t.Fatal("original source omitted")
	}
	s.BranchID = "de_branch_00000000000000000000000003"
	changed, _ = storyProfileTargetBinding(s, q0)
	if changed == expected {
		t.Fatal("child namespace omitted")
	}
}
func TestStoryProfileExplicitValueQualifiesClaimAndDoesNotCopyOldBelief(t *testing.T) {
	request := domain.StoryProfileCommandRequest{Action: "relationship_feedback", Statement: "I disagree with that impression."}
	claim := storyStatementClaim(request)
	if !strings.Contains(claim, "not a character belief") || !strings.HasSuffix(claim, request.Statement) {
		t.Fatal("L5 feedback was promoted")
	}
	request.Action = "confirm"
	claim = storyStatementClaim(request)
	if !strings.Contains(claim, "not independent World or account truth") || len([]rune(claim)) > 512 {
		t.Fatal("explicit value lost statement boundary")
	}
}
