package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/ports"
)

type GovernanceStatus struct {
	Revision                   GovernanceRevision
	ReadReady, GenerationReady bool
}

func (s *Service) ReadGovernanceStatus(ctx context.Context, scope Scope) (GovernanceStatus, error) {
	reader, ok := s.repository.(ports.GovernanceStatusReader)
	if !s.ready(scope) || !ok {
		return GovernanceStatus{}, ErrInvalid
	}
	revision, read, generation, e := reader.GovernanceStatus(ctx, scope)
	return GovernanceStatus{revision, read, generation}, e
}
