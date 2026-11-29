package facade

import (
	"context"
	"dreamecho.local/core/internal/world/ports"
	"regexp"
)

type ExperienceSource = ports.ExperienceSource

var experienceDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type CommittedExperienceObservation = ports.CommittedExperienceObservation
type CommittedPublicExperienceCommand struct {
	Commit                      CommitCommand
	InputSource, DeliverySource ExperienceSource
}

// CaptureCommittedPublicExperience runs after CommitApproved in the same TxB.
// The adapter independently binds the sealed before-roster to the actual World
// snapshot and committed source originals. Private/unknown output yields no
// certificates, and never widens the historical audience to the catalog.
func (s *Service) CaptureCommittedPublicExperience(ctx context.Context, scope Scope, c CommittedPublicExperienceCommand) ([]CommittedExperienceObservation, error) {
	a := c.Commit.Approved
	if !s.ready(scope) || a.owner != s || a.scope != scope || a.before != c.Commit.ExpectedRevision || a.result.State.Revision != a.before+1 || !typedID(c.Commit.TurnID, "turn") || !typedID(c.Commit.RunID, "run") || !typedID(c.Commit.EventID, "event") || !typedID(a.beforeScene, "scene") || len(a.beforePresent) < 1 || len(a.beforePresent) > 32 {
		return nil, ErrInvalid
	}
	for _, ref := range []ExperienceSource{c.InputSource, c.DeliverySource} {
		if !typedID(ref.SourceID, "source") || ref.SourceRevision == 0 || !experienceDigest.MatchString(ref.ContentHash) {
			return nil, ErrInvalid
		}
	}
	r, ok := s.repository.(ports.CommittedExperienceRepository)
	if !ok {
		return nil, ErrUnavailable
	}
	return r.CaptureCommittedPublicExperience(ctx, scope.port(), ports.CaptureCommittedExperience{TurnID: c.Commit.TurnID, RunID: c.Commit.RunID, EventID: c.Commit.EventID, BeforeScene: a.beforeScene, BeforePresent: append([]string(nil), a.beforePresent...), BeforeRevision: a.before, InputSource: c.InputSource, DeliverySource: c.DeliverySource})
}
