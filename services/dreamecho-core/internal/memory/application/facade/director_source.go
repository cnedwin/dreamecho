package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type DirectorSourceCommand = domain.DirectorSourceCommand
type DirectorPublicSource = domain.DirectorPublicSource

func (s *Service) ReadDirectorPublicSource(ctx context.Context, v Scope, c DirectorSourceCommand) (DirectorPublicSource, error) {
	if !s.ready(v) || !typedID(c.SceneID, "scene") || c.WorldRevision > 9007199254740991 || len(c.CharacterIDs) < 1 || len(c.CharacterIDs) > 32 {
		return DirectorPublicSource{}, ErrInvalid
	}
	r, ok := s.repository.(ports.DirectorPublicSourceReader)
	if !ok {
		return DirectorPublicSource{}, ErrNotFound
	}
	return r.ReadDirectorPublicSource(ctx, v, c)
}
