package facade

import (
	"context"
	"dreamecho.local/core/internal/interaction/ports"
)

func (s *Service) FindByClientMessage(ctx context.Context, scope Scope, id, fingerprint string) (*Accepted, error) {
	if !s.ready(scope) || !typed(id, "clientmsg") || !hash.MatchString(fingerprint) {
		return nil, ErrInvalid
	}
	reader, ok := s.repository.(ports.ClientMessageReader)
	if !ok {
		return nil, ErrInvalid
	}
	return reader.FindByClientMessage(ctx, scope, id, fingerprint)
}
