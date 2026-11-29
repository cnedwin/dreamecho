package postgres

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"dreamecho.local/core/internal/memory/domain"
)

func storyProfilesFixture() (domain.Scope, domain.StoryProfilesQuery, domain.Governance, []map[string]any, domain.SourceManifest) {
	s := domain.Scope{TenantID: "de_tenant_00000000000000000000000001", PrincipalID: "de_principal_00000000000000000000000001", Region: "local", InstanceID: "de_instance_00000000000000000000000001", BranchID: "de_branch_00000000000000000000000002"}
	q := domain.StoryProfilesQuery{ObserverID: "de_character_00000000000000000000000001", SceneID: "de_scene_00000000000000000000000001", WorldRevision: 17}
	g := domain.Governance{SourceSequence: 91, ProfileRevision: 7, CutoffAt: time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)}
	ref := domain.SourceRef{SourceID: "de_source_00000000000000000000000001", SourceRevision: 3, ContentHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	m, _ := makeManifest([]domain.SourceRef{ref}, g.Revision)
	fact := map[string]any{"factId": "de_fact_00000000000000000000000001", "subjectKind": "player_persona", "subjectId": s.PrincipalID, "evidenceStatus": "inferred", "value": map[string]any{"kind": "text", "text": "Prefers exploring this story"}, "lifecycle": "active", "validPeriod": map[string]any{"startsAt": "2026-11-02T23:00:00Z", "endsAt": "2026-11-03T00:00:05Z"}}
	body := map[string]any{"memoryId": "de_memory_00000000000000000000000001", "observerCharacterId": q.ObserverID, "scope": map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": "de_branch_00000000000000000000000001"}, "fact": fact, "sourceManifest": m, "lifecycle": "active", "recordedAt": "2026-11-02T23:30:00Z", "validPeriod": map[string]any{"startsAt": "2026-11-02T23:00:00Z", "endsAt": "2026-11-03T00:00:10Z"}}
	evidence := []map[string]any{{"kind": "inherited_cognition", "memory": body, "originalRecordHash": "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "primarySourceId": ref.SourceID, "originScope": body["scope"], "inheritedVia": []any{map[string]any{"fromBranchId": "de_branch_00000000000000000000000001", "toBranchId": s.BranchID}}, "evidenceStatus": "inferred"}}
	return s, q, g, evidence, m
}

func TestStoryProfilesPreserveOriginalInheritedIdentityAndActualWatermark(t *testing.T) {
	s, q, g, evidence, m := storyProfilesFixture()
	raw, err := buildStoryProfileSnapshot(s, q, g, evidence, m)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if json.Unmarshal(raw, &v) != nil {
		t.Fatal("invalid JSON")
	}
	w := v["watermark"].(map[string]any)
	if w["sourceSequence"] != float64(91) || w["profileRevision"] != float64(7) {
		t.Fatal("synthetic watermark", w)
	}
	view := v["playerPersona"].(map[string]any)
	if len(view["facts"].([]any)) != 1 || len(v["characterPerspective"].(map[string]any)["facts"].([]any)) != 0 {
		t.Fatal("views were merged")
	}
	kept := v["evidence"].([]any)[0].(map[string]any)
	body := kept["memory"].(map[string]any)
	if body["scope"].(map[string]any)["branchId"] == s.BranchID || body["recordedAt"] != "2026-11-02T23:30:00Z" || kept["originalRecordHash"] != evidence[0]["originalRecordHash"] {
		t.Fatal("parent record identity changed")
	}
	if view["facts"].([]any)[0].(map[string]any)["evidenceStatus"] != "inferred" {
		t.Fatal("inference promoted")
	}
}

func TestStoryProfilesRefuseCrossObserverAccountFactsAndRepeatedFactIdentity(t *testing.T) {
	s, q, g, evidence, m := storyProfilesFixture()
	body := evidence[0]["memory"].(map[string]any)
	body["observerCharacterId"] = "de_character_00000000000000000000000002"
	if _, err := buildStoryProfileSnapshot(s, q, g, evidence, m); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("cross-observer read accepted", err)
	}
	body["observerCharacterId"] = q.ObserverID
	body["fact"].(map[string]any)["subjectKind"] = "real_user"
	if _, err := buildStoryProfileSnapshot(s, q, g, evidence, m); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("real account fact accepted", err)
	}
	body["fact"].(map[string]any)["subjectKind"] = "player_persona"
	if _, err := buildStoryProfileSnapshot(s, q, g, append(evidence, evidence[0]), m); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("repeated fact silently merged", err)
	}
}

func TestStoryProfilesCompleteViewBoundsAndObserverScopedProfileIdentity(t *testing.T) {
	s, q, g, evidence, m := storyProfilesFixture()
	tooMany := make([]map[string]any, 65)
	if _, err := buildStoryProfileSnapshot(s, q, g, tooMany, m); !errors.Is(err, domain.ErrBudget) {
		t.Fatal("truncated 65 facts", err)
	}
	big := m
	big.Sources = make([]domain.SourceRef, 257)
	if _, err := buildStoryProfileSnapshot(s, q, g, evidence, big); !errors.Is(err, domain.ErrBudget) {
		t.Fatal("truncated 257 sources", err)
	}
	if storyProfileID(s, q.ObserverID, "player_persona") == storyProfileID(s, "de_character_00000000000000000000000002", "player_persona") {
		t.Fatal("persona identity crosses observer")
	}
}

func TestStoryProfilesDisplayLeaseIntersectsOriginalFactValidity(t *testing.T) {
	_, _, g, evidence, _ := storyProfilesFixture()
	body := evidence[0]["memory"].(map[string]any)
	until, active := storyProfileValidUntil(body, g.CutoffAt)
	if !active || !until.Equal(g.CutoffAt.Add(5*time.Second)) {
		t.Fatal("fact validity omitted", until, active)
	}
	if _, active = storyProfileValidUntil(body, g.CutoffAt.Add(5*time.Second)); active {
		t.Fatal("expired fact remains visible")
	}
}
