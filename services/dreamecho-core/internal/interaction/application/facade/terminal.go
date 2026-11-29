package facade

import (
	"context"
	"dreamecho.local/core/internal/interaction/ports"
	"time"
)

func (s *Service) TerminalTime(ctx context.Context, scope Scope, id Identity) (time.Time, error) {
	reader, ok := s.repository.(ports.TerminalTimeReader)
	if !ok {
		return time.Time{}, ErrInvalid
	}
	return reader.TerminalTime(ctx, ports.Scope(scope), ports.Identity(id))
}
