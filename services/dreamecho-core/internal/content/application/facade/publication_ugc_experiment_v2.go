package facade

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

type ApprovedExperimentBehaviorV2 = domain.ApprovedExperimentBehaviorV2

func (s *PublicationUGCService) ReadApprovedExperimentBehaviorsV2(ctx context.Context, scope Scope, i, b, grant string) ([]ApprovedExperimentBehaviorV2, error) {
	if s == nil || scope.Validate() != nil || !domain.TypedID(i, "instance") || !domain.TypedID(b, "branch") || !domain.TypedID(grant, "contentgrant") {
		return nil, ErrInvalid
	}
	st, ok := s.store.(interface {
		ReadApprovedExperimentBehaviorsV2(context.Context, domain.Scope, string, string, string) ([]domain.ApprovedExperimentBehaviorV2, error)
	})
	if !ok {
		return nil, ErrPublicationUGCUnavailable
	}
	return st.ReadApprovedExperimentBehaviorsV2(ctx, scope, i, b, grant)
}
