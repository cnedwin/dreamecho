package facade

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	community "dreamecho.local/core/internal/community/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/operations/ports"
)

type nilCommunityAuthority struct{}

func (*nilCommunityAuthority) CheckOriginal(context.Context, ports.CommunityAuthoritySubject, string) (bool, error) {
	panic("store called before identity verification")
}
func (*nilCommunityAuthority) CheckPurpose(context.Context, ports.CommunityAuthoritySubject, string) (bool, error) {
	panic("store called before identity verification")
}

type communityTestVerifier struct{ session identityDomain.Session }

func (v communityTestVerifier) Verify(string, time.Time) (identityDomain.Session, error) {
	return v.session.Clone(), nil
}

type communityTestMembership struct {
	calls int
	err   error
}

func (m *communityTestMembership) Authorize(context.Context, identityDomain.Session, identityDomain.Role, time.Time) error {
	m.calls++
	return m.err
}

func TestCommunityAuthorityMissingStoreFailsClosed(t *testing.T) {
	now := time.Now()
	session := identityDomain.Session{TenantID: "de_tenant_" + strings.Repeat("5", 26), PrincipalID: "de_principal_" + strings.Repeat("5", 26), Region: "identity-test", SessionEpoch: 1, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Operator}, IssuedAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Minute)}
	marker := errors.New("membership boundary reached")
	membership := &communityTestMembership{err: marker}
	ids := identity.NewService(communityTestVerifier{session}, membership)
	subject, err := ids.Decode("synthetic", now)
	if err != nil {
		t.Fatal(err)
	}
	actor := community.Actor{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region, Role: "OPERATOR", SessionEpoch: subject.SessionEpoch, AuthorizationVersion: subject.AuthorizationVersion, SubjectUntil: subject.ExpiresAt}
	ctx := WithSubject(context.Background(), subject, actor.Role)
	p := NewPublicCore(PublicCoreConfig{Identity: ids, Coordinator: &Service{}, CommunityAuthority: &nilCommunityAuthority{}})
	if err = p.CommunityAuthority(ctx, actor, "community_text_review"); !errors.Is(err, marker) || membership.calls != 1 {
		t.Fatalf("configured store did not reach membership boundary: err=%v calls=%d", err, membership.calls)
	}
	var typedNil *nilCommunityAuthority
	for _, store := range []ports.CommunityAuthorityStore{nil, typedNil} {
		p.config.CommunityAuthority = store
		membership.calls = 0
		if err = p.CommunityAuthority(ctx, actor, "community_text_review"); !errors.Is(err, community.ErrUnavailable) || membership.calls != 0 {
			t.Fatalf("missing store did not reject before membership: err=%v calls=%d", err, membership.calls)
		}
	}
}

func TestCommunityAuthorityRejectsUnverifiedIdentityBeforeStore(t *testing.T) {
	subject := identity.Subject{TenantID: "tenant", PrincipalID: "principal", Region: "region", SessionEpoch: 1, AuthorizationVersion: 2, ExpiresAt: time.Now().Add(time.Hour)}
	actor := community.Actor{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region, Role: "OPERATOR", SessionEpoch: subject.SessionEpoch, AuthorizationVersion: subject.AuthorizationVersion, SubjectUntil: subject.ExpiresAt}
	ctx := WithSubject(context.Background(), subject, actor.Role)
	p := NewPublicCore(PublicCoreConfig{Identity: &identity.Service{}, Coordinator: &Service{}, CommunityAuthority: &nilCommunityAuthority{}})
	if err := p.CommunityAuthority(ctx, actor, "community_text_review"); !errors.Is(err, identity.ErrUnauthorized) {
		t.Fatalf("unverified identity did not fail before store: %v", err)
	}
}
