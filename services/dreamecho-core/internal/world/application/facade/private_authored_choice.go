package facade

import (
	"context"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
)

type PrivatePlaytestChoiceBinding = domain.PrivatePlaytestChoiceBinding

func (s *Service) ReadPrivatePlaytestChoiceBindings(ctx context.Context, scope Scope) ([]PrivatePlaytestChoiceBinding, error) {
	if !s.ready(scope) {
		return nil, ErrInvalid
	}
	r, ok := s.repository.(ports.PrivatePlaytestChoiceRepository)
	if !ok {
		return nil, ErrUnavailable
	}
	return r.ReadPrivatePlaytestChoiceBindings(ctx, scope.port())
}
