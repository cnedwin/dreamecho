package domain

import (
	"strings"
	"testing"
	"time"
)

func TestCommittedExperienceCertificateHasExactObserverAndActualEventIdentity(t *testing.T) {
	id := func(kind string) string { return "de_" + kind + "_" + strings.Repeat("0", 26) }
	c := CommittedExperienceCertificate{ObservationID: id("observation"), ObserverID: id("character"), SceneID: id("scene"), TurnID: id("turn"), RunID: id("run"), EventID: id("event"), Kind: "player_input", Source: CommittedExperienceSource{SourceID: id("source"), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("0", 64)}, EventSequence: 1, WorldRevision: 1, OccurredAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)}
	if !ValidCommittedExperience(c, c.ObserverID) {
		t.Fatal("valid observation locator rejected")
	}
	if ValidCommittedExperience(c, "de_character_"+strings.Repeat("1", 26)) {
		t.Fatal("foreign observer adopted another acquisition")
	}
	c.Kind = "model_candidate"
	if ValidCommittedExperience(c, c.ObserverID) {
		t.Fatal("uncommitted candidate accepted")
	}
}
