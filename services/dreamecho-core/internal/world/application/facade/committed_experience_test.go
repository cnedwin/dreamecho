package facade_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/internal/world/ports"
)

type experienceRepository struct {
	memoryRepository
	captured ports.CaptureCommittedExperience
}

func (r *experienceRepository) CaptureCommittedPublicExperience(_ context.Context, _ ports.Scope, c ports.CaptureCommittedExperience) ([]ports.CommittedExperienceObservation, error) {
	r.captured = c
	return nil, nil
}

func TestCommittedExperienceCaptureUsesSealedBeforeRosterNotMutableAfterState(t *testing.T) {
	ctx := context.Background()
	r := &experienceRepository{}
	s := facade.NewService(r)
	scope := testScope()
	if err := s.Setup(ctx, scope, fixture()); err != nil {
		t.Fatal(err)
	}
	before := append([]string(nil), r.state.PresentCharacterIDs...)
	a, err := s.ValidateAction(ctx, scope, facade.Intent{Kind: "say", Text: "Not unless they return."}, facade.Proposal{})
	if err != nil {
		t.Fatal(err)
	}
	// This mutates the repository's old slice after validation. The sealed
	// approval must already own a detached historical audience snapshot.
	r.state.PresentCharacterIDs[0] = "de_character_" + strings.Repeat("2", 26)
	ref := facade.ExperienceSource{SourceID: id("source"), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("0", 64)}
	_, err = s.CaptureCommittedPublicExperience(ctx, scope, facade.CommittedPublicExperienceCommand{Commit: facade.CommitCommand{ExpectedRevision: 0, TurnID: id("turn"), RunID: id("run"), EventID: id("event"), Approved: a}, InputSource: ref, DeliverySource: ref})
	if err != nil || !reflect.DeepEqual(r.captured.BeforePresent, before) || r.captured.BeforeScene != fixture().State.SceneID {
		t.Fatalf("historical before audience changed: %#v %v", r.captured, err)
	}
	if _, err = s.CaptureCommittedPublicExperience(ctx, scope, facade.CommittedPublicExperienceCommand{Commit: facade.CommitCommand{TurnID: id("turn"), RunID: id("run"), EventID: id("event")}, InputSource: ref, DeliverySource: ref}); err == nil {
		t.Fatal("unsealed caller-supplied world state authorized observation")
	}
}
