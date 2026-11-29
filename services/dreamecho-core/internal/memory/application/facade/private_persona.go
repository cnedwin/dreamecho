package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	"encoding/json"
)

type PrivatePersonaBinding = domain.PrivatePersonaBinding
type PrivatePersonaStage = domain.PrivatePersonaStage
type PrivatePersonaRecord = domain.PrivatePersonaRecord

func validPrivateBinding(b PrivatePersonaBinding) bool {
	return typedID(b.TurnID, "turn") && typedID(b.RunID, "run") && typedID(b.CommitKey, "commit") && typedID(b.PublicCandidateSourceID, "source") && b.Fence > 0 && b.Fence <= 9007199254740991 && b.AuthorityGeneration > 0 && b.AuthorityGeneration <= 9007199254740991 && b.PlanRevision == 1
}
func (s *Service) StagePrivatePersona(ctx context.Context, v Scope, c PrivatePersonaStage) error {
	if !s.ready(v) || !validPrivateBinding(c.Binding) || !typedID(c.ObserverID, "character") || !typedID(c.SourceID, "source") || len(c.ContextJSON) > 262144 || len(c.ResultJSON) > 262144 || !json.Valid(c.ContextJSON) || !json.Valid(c.ResultJSON) || len(c.Parents) == 0 || len(c.Parents) > 256 {
		return ErrInvalid
	}
	r, ok := s.repository.(ports.PrivatePersonaRepository)
	if !ok {
		return ErrNotFound
	}
	return r.StagePrivatePersona(ctx, v, c)
}
func (s *Service) CommitPrivatePersonas(ctx context.Context, v Scope, b PrivatePersonaBinding) error {
	if !s.ready(v) || !validPrivateBinding(b) {
		return ErrInvalid
	}
	r, ok := s.repository.(ports.PrivatePersonaRepository)
	if !ok {
		return nil
	}
	return r.CommitPrivatePersonas(ctx, v, b)
}
func (s *Service) ReadCommittedPrivatePersonas(ctx context.Context, v Scope, b PrivatePersonaBinding) ([]PrivatePersonaRecord, error) {
	if !s.ready(v) || !validPrivateBinding(b) {
		return nil, ErrInvalid
	}
	r, ok := s.repository.(ports.PrivatePersonaRepository)
	if !ok {
		return []PrivatePersonaRecord{}, nil
	}
	return r.ReadCommittedPrivatePersonas(ctx, v, b)
}
