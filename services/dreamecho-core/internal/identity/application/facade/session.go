package facade

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/identity/ports"
	"errors"
	"time"
)

var ErrUnauthorized = domain.ErrUnauthorized
var ErrForbidden = domain.ErrForbidden

type Subject struct {
	TenantID, PrincipalID, Region      string
	SessionEpoch, AuthorizationVersion uint64
	Roles                              []string
	ExpiresAt                          time.Time
	proof                              *subjectProof
}
type subjectProof struct {
	owner   *Service
	session domain.Session
}
type Service struct {
	verifier    ports.TokenVerifier
	memberships ports.MembershipReader
}

func NewService(v ports.TokenVerifier, m ports.MembershipReader) *Service { return &Service{v, m} }

// Decode supplies only a verified subject for constructing the Core transaction
// scope. It does not replace the current membership check in RequireRole.
func (s *Service) Decode(token string, now time.Time) (Subject, error) {
	if s.verifier == nil {
		return Subject{}, ErrUnauthorized
	}
	session, err := s.verifier.Verify(token, now)
	if err != nil {
		return Subject{}, ErrUnauthorized
	}
	if session.Validate(now) != nil {
		return Subject{}, ErrUnauthorized
	}
	roles := make([]string, len(session.Roles))
	for n, r := range session.Roles {
		roles[n] = string(r)
	}
	return Subject{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region, SessionEpoch: session.SessionEpoch, AuthorizationVersion: session.AuthorizationVersion, Roles: roles, ExpiresAt: session.ExpiresAt, proof: &subjectProof{s, session.Clone()}}, nil
}

// AuthorizeInTransaction rechecks current epochs and membership inside the same
// UoW as the protected write. A transport cannot synthesize or alter a Subject.
func (s *Service) AuthorizeInTransaction(ctx context.Context, subject Subject, role string, now time.Time) error {
	if s == nil || s.memberships == nil || subject.proof == nil || subject.proof.owner != s {
		return ErrUnauthorized
	}
	v := subject.proof.session
	if v.Validate(now) != nil || subject.TenantID != v.TenantID || subject.PrincipalID != v.PrincipalID || subject.Region != v.Region || subject.SessionEpoch != v.SessionEpoch || subject.AuthorizationVersion != v.AuthorizationVersion || !subject.ExpiresAt.Equal(v.ExpiresAt) || len(subject.Roles) != len(v.Roles) {
		return ErrUnauthorized
	}
	for n, r := range v.Roles {
		if subject.Roles[n] != string(r) {
			return ErrUnauthorized
		}
	}
	if err := s.authorizeRole(ctx, v, domain.Role(role), now); err != nil {
		return err
	}
	return nil
}
func (s *Service) RequireRole(ctx context.Context, token, role string, now time.Time) (Subject, error) {
	if s.verifier == nil || s.memberships == nil {
		return Subject{}, ErrUnauthorized
	}
	v, err := s.verifier.Verify(token, now)
	if err != nil || v.Validate(now) != nil {
		return Subject{}, ErrUnauthorized
	}
	if err = s.authorizeRole(ctx, v, domain.Role(role), now); err != nil {
		return Subject{}, err
	}
	return s.Decode(token, now)
}

// AuthorizedUntilInTransaction includes current membership expiry, which may be
// earlier than the signed token. Unknown expiry never becomes a display lease.
func (s *Service) AuthorizedUntilInTransaction(ctx context.Context, subject Subject, role string, now time.Time) (time.Time, error) {
	if err := s.AuthorizeInTransaction(ctx, subject, role, now); err != nil {
		return time.Time{}, err
	}
	reader, ok := s.memberships.(ports.AuthorizationExpiryReader)
	if !ok {
		return time.Time{}, ErrUnauthorized
	}
	until, err := reader.ReadAuthorizedUntil(ctx, subject.proof.session.Clone(), domain.Role(role), now)
	if err != nil {
		return time.Time{}, err
	}
	if subject.ExpiresAt.Before(until) {
		until = subject.ExpiresAt
	}
	if !until.After(now) {
		return time.Time{}, ErrUnauthorized
	}
	return until, nil
}

// A missing target role is forbidden only after a real current membership has
// authenticated the signed subject. Stale/revoked sessions remain unauthorized;
// storage failures remain unavailable. At most three token roles are inspected.
func (s *Service) authorizeRole(ctx context.Context, v domain.Session, role domain.Role, now time.Time) error {
	if v.HasRole(role) {
		return s.memberships.Authorize(ctx, v, role, now)
	}
	for _, currentRole := range v.Roles {
		err := s.memberships.Authorize(ctx, v, currentRole, now)
		if err == nil {
			return ErrForbidden
		}
		if !errors.Is(err, ErrUnauthorized) {
			return err
		}
	}
	return ErrUnauthorized
}
