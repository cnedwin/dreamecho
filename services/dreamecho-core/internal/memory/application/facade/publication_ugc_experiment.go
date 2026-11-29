package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type ApprovedExperimentIngressCommand = domain.ApprovedExperimentIngressCommand
type ApprovedExperimentIngress = domain.ApprovedExperimentIngress

func (s *Service) CreateApprovedExperimentIngress(ctx context.Context, scope Scope, c ApprovedExperimentIngressCommand) (ApprovedExperimentIngress, error) {
	if !s.ready(scope) || !typedID(c.SourceID, "source") || !typedID(c.OperationID, "operation") || len(c.ProjectionJSON) == 0 || len(c.ProjectionJSON) > 262144 || c.ExpiresAt.IsZero() {
		return ApprovedExperimentIngress{}, ErrInvalid
	}
	r, ok := s.repository.(ports.ApprovedExperimentRepository)
	if !ok {
		return ApprovedExperimentIngress{}, ErrInvalid
	}
	return r.CreateApprovedExperimentIngress(ctx, scope, c)
}
func (s *Service) ReadApprovedExperimentIngress(ctx context.Context, scope Scope) (ApprovedExperimentIngress, error) {
	if !s.ready(scope) {
		return ApprovedExperimentIngress{}, ErrInvalid
	}
	r, ok := s.repository.(ports.ApprovedExperimentRepository)
	if !ok {
		return ApprovedExperimentIngress{}, ErrInvalid
	}
	return r.ReadApprovedExperimentIngress(ctx, scope)
}
