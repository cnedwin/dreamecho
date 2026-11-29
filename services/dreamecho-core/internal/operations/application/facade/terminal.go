package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

type TerminalMetadata = domain.TerminalMetadata

func (s *Service) TerminalMetadata(ctx context.Context, v Scope, id Identity) (TerminalMetadata, error) {
	store, ok := s.config.Store.(ports.TerminalStore)
	if !s.ready() || !ok {
		return TerminalMetadata{}, ErrInvalid
	}
	var out TerminalMetadata
	_, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if _, e := s.authority(tx, v, false); e != nil {
			return e
		}
		snapshot, e := s.config.Interaction.Inspect(tx, interactionScope(v), id)
		if e != nil {
			return e
		}
		if !terminal(snapshot) {
			return ErrNotFound
		}
		out, e = store.TerminalMetadata(tx, v, ownIdentity(id))
		return e
	})
	return out, e
}
