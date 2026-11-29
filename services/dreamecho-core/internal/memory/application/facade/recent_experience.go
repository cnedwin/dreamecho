package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type RecentExperienceResult = domain.RecentExperienceResult
type CommittedExperienceProjectionResult = domain.CommittedExperienceProjectionResult

const RecentSessionPolicy = domain.RecentSessionPolicy

func (s *Service) AdmitCommittedRecentExperience(ctx context.Context, scope Scope, observer string, c CommittedExperienceCertificate) (RecentExperienceResult, error) {
	if !s.ready(scope) || !domain.ValidCommittedExperience(c, observer) {
		return RecentExperienceResult{}, ErrInvalid
	}
	r, ok := s.repository.(ports.RecentExperienceRepository)
	if !ok {
		return RecentExperienceResult{}, ErrBlocked
	}
	return r.AdmitCommittedRecentExperience(ctx, scope, observer, c)
}

// Each certificate has its own atomic projection/disposition. A known budget or
// current-source hold never strands later certificates behind this one.
func (s *Service) ProjectCommittedExperience(ctx context.Context, scope Scope, observer string, c CommittedExperienceCertificate) (CommittedExperienceProjectionResult, error) {
	if !s.ready(scope) || !domain.ValidCommittedExperience(c, observer) {
		return CommittedExperienceProjectionResult{}, ErrInvalid
	}
	r, ok := s.repository.(ports.RecentExperienceRepository)
	if !ok {
		return CommittedExperienceProjectionResult{}, ErrBlocked
	}
	return r.ProjectCommittedExperience(ctx, scope, observer, c)
}

type CommittedExperienceProjectionSummary = domain.CommittedExperienceProjectionSummary
type CommittedExperienceBatchResult = domain.CommittedExperienceBatchResult

func (s *Service) ProjectCommittedExperienceBatch(ctx context.Context, scope Scope, certificates []CommittedExperienceCertificate, start, limit int) (CommittedExperienceBatchResult, error) {
	out := CommittedExperienceBatchResult{Next: start}
	if !s.ready(scope) || len(certificates) > 64 || start < 0 || start > len(certificates) || limit < 1 || limit > 4 {
		return out, ErrInvalid
	}
	seen := map[string]bool{}
	for _, c := range certificates {
		key := c.ObservationID + "\x00" + c.ObserverID
		if !domain.ValidCommittedExperience(c, c.ObserverID) || seen[key] {
			return out, ErrInvalid
		}
		seen[key] = true
	}
	end := start + limit
	if end > len(certificates) {
		end = len(certificates)
	}
	for _, c := range certificates[start:end] {
		if _, err := s.ProjectCommittedExperience(ctx, scope, c.ObserverID, c); err != nil {
			return out, err
		}
		out.Next++
	}
	repository, ok := s.repository.(ports.RecentExperienceRepository)
	if !ok {
		return out, ErrBlocked
	}
	var err error
	out.Summary, err = repository.SummarizeCommittedExperienceProjections(ctx, scope, certificates)
	if err != nil {
		return out, err
	}
	out.CursorComplete = out.Next == len(certificates) && out.Summary.Unprocessed == 0
	return out, nil
}
