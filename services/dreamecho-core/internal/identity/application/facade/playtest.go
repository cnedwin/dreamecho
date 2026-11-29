package facade

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/identity/ports"
)

type PlaytestScope = domain.PlaytestScope
type PlaytestParticipantWitness = domain.PlaytestParticipantWitness
type PlaytestPairAssignment = domain.PlaytestPairAssignment
type PlaytestPairWitness = domain.PlaytestPairWitness

var ErrPlaytestUnavailable = domain.ErrPlaytestUnavailable
var ErrPlaytestConflict = domain.ErrPlaytestConflict

func (s *Service) playtestRepository() (ports.PlaytestRepository, error) {
	if s == nil || s.memberships == nil {
		return nil, ErrPlaytestUnavailable
	}
	r, ok := s.memberships.(ports.PlaytestRepository)
	if !ok {
		return nil, ErrPlaytestUnavailable
	}
	return r, nil
}
func (s *Service) playtestSession(v Subject) (domain.Session, error) {
	if s == nil || v.proof == nil || v.proof.owner != s {
		return domain.Session{}, ErrUnauthorized
	}
	original := v.proof.session
	if v.TenantID != original.TenantID || v.PrincipalID != original.PrincipalID || v.Region != original.Region || v.SessionEpoch != original.SessionEpoch || v.AuthorizationVersion != original.AuthorizationVersion || !v.ExpiresAt.Equal(original.ExpiresAt) || len(v.Roles) != len(original.Roles) {
		return domain.Session{}, ErrUnauthorized
	}
	for n, role := range original.Roles {
		if v.Roles[n] != string(role) {
			return domain.Session{}, ErrUnauthorized
		}
	}
	return original.Clone(), nil
}
func playtestScope(v domain.Session) PlaytestScope {
	return PlaytestScope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region}
}
func (s *Service) LockPlaytestReadBarrier(ctx context.Context, scope PlaytestScope) error {
	r, e := s.playtestRepository()
	if e != nil {
		return e
	}
	return r.LockPlaytestReadBarrier(ctx, scope)
}
func (s *Service) InitializePlaytestParticipant(ctx context.Context, subject Subject, configurationHash string) (PlaytestParticipantWitness, error) {
	v, e := s.playtestSession(subject)
	if e != nil {
		return PlaytestParticipantWitness{}, e
	}
	if !domain.ValidPlaytestHash(configurationHash) {
		return PlaytestParticipantWitness{}, ErrPlaytestUnavailable
	}
	r, e := s.playtestRepository()
	if e != nil {
		return PlaytestParticipantWitness{}, e
	}
	scope := playtestScope(v)
	a, now, e := r.LockPlaytestInitialization(ctx, scope)
	if e != nil {
		return PlaytestParticipantWitness{}, e
	}
	if a.ConfigurationHash != configurationHash {
		return PlaytestParticipantWitness{}, ErrPlaytestUnavailable
	}
	role, e := a.RoleFor(scope)
	if e != nil {
		return PlaytestParticipantWitness{}, e
	}
	if v.Validate(now) != nil {
		return PlaytestParticipantWitness{}, ErrUnauthorized
	}
	if e = s.authorizeRole(ctx, v, role, now); e != nil {
		return PlaytestParticipantWitness{}, e
	}
	w, now, e := r.InitializePlaytestWitness(ctx, scope, role)
	if e != nil {
		return PlaytestParticipantWitness{}, e
	}
	if v.Validate(now) != nil {
		return PlaytestParticipantWitness{}, ErrUnauthorized
	}
	if e = w.ValidateAt(now); e != nil {
		return PlaytestParticipantWitness{}, e
	}
	return w, nil
}
func (s *Service) VerifyPlaytestParticipant(ctx context.Context, subject Subject, configurationHash string) (PlaytestParticipantWitness, error) {
	v, e := s.playtestSession(subject)
	if e != nil {
		return PlaytestParticipantWitness{}, e
	}
	if !domain.ValidPlaytestHash(configurationHash) {
		return PlaytestParticipantWitness{}, ErrPlaytestUnavailable
	}
	r, e := s.playtestRepository()
	if e != nil {
		return PlaytestParticipantWitness{}, e
	}
	w, now, e := r.ReadPlaytestWitness(ctx, playtestScope(v))
	if e != nil {
		return PlaytestParticipantWitness{}, e
	}
	if w.ConfigurationHash != configurationHash {
		return PlaytestParticipantWitness{}, ErrPlaytestUnavailable
	}
	if v.Validate(now) != nil {
		return PlaytestParticipantWitness{}, ErrUnauthorized
	}
	if e = s.authorizeRole(ctx, v, w.Role, now); e != nil {
		return PlaytestParticipantWitness{}, e
	}
	w, now, e = r.ReadPlaytestWitness(ctx, playtestScope(v))
	if e != nil {
		return PlaytestParticipantWitness{}, e
	}
	if v.Validate(now) != nil {
		return PlaytestParticipantWitness{}, ErrUnauthorized
	}
	if e = w.ValidateAt(now); e != nil {
		return PlaytestParticipantWitness{}, e
	}
	return w, nil
}
func (s *Service) ReadPlaytestPair(ctx context.Context, scope PlaytestScope) (PlaytestPairWitness, error) {
	r, e := s.playtestRepository()
	if e != nil {
		return PlaytestPairWitness{}, e
	}
	return r.ReadPlaytestPair(ctx, scope)
}
