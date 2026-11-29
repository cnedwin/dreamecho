package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type CommittedExperienceSource = domain.CommittedExperienceSource
type CommittedExperienceCertificate = domain.CommittedExperienceCertificate
type CommittedExperienceResult = domain.CommittedExperienceResult

const CommittedExperiencePolicy = domain.CommittedExperiencePolicy

// StoreCommittedExperience records an observation of approved story content,
// never confirmation of its claims, a semantic fact or a real-account profile.
// The worker passes metadata only; the governed source body is read here.
func (s *Service) StoreCommittedExperience(ctx context.Context, scope Scope, observer string, c CommittedExperienceCertificate) (CommittedExperienceResult, error) {
	if !s.ready(scope) || !domain.ValidCommittedExperience(c, observer) {
		return CommittedExperienceResult{}, ErrInvalid
	}
	r, ok := s.repository.(ports.CommittedExperienceRepository)
	if !ok {
		return CommittedExperienceResult{}, ErrBlocked
	}
	return r.StoreCommittedExperience(ctx, scope, observer, c)
}
