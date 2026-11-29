package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"errors"
	"strings"
	"testing"
	"time"
)

type retailTestStore struct{}

func (*retailTestStore) FinanceAllowed(context.Context, string, string, string, string) (bool, error) {
	panic("store reached before identity authorization")
}

func TestRetailAuthorityMissingStoreFailsClosedBeforeIdentity(t *testing.T) {
	now := time.Now()
	session := identityDomain.Session{TenantID: "de_tenant_" + strings.Repeat("5", 26), PrincipalID: "de_principal_" + strings.Repeat("5", 26), Region: "identity-test", SessionEpoch: 1, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Operator}, IssuedAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Minute)}
	marker := errors.New("membership boundary reached")
	membership := &communityTestMembership{err: marker}
	ids := identity.NewService(communityTestVerifier{session}, membership)
	subject, err := ids.Decode("synthetic", now)
	if err != nil {
		t.Fatal(err)
	}
	actor := commerce.RetailActor{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, OwnerPrincipalID: subject.PrincipalID, Region: subject.Region, Role: "OPERATOR", SessionEpoch: subject.SessionEpoch, AuthorizationVersion: subject.AuthorizationVersion}
	ctx := WithSubject(context.Background(), subject, actor.Role)
	p := NewPublicCore(PublicCoreConfig{Identity: ids, Coordinator: &Service{}, RetailPurchaseAuthority: &retailTestStore{}})
	if err = p.RetailPurchaseAuthority(ctx, actor, "read"); !errors.Is(err, marker) || membership.calls != 1 {
		t.Fatalf("configured store failed positive control: err=%v calls=%d", err, membership.calls)
	}
	var typedNil *retailTestStore
	for _, store := range []ports.RetailPurchaseAuthorityStore{nil, typedNil} {
		p.config.RetailPurchaseAuthority = store
		membership.calls = 0
		if err = p.RetailPurchaseAuthority(ctx, actor, "read"); !errors.Is(err, commerce.ErrRetailUnavailable) || membership.calls != 0 {
			t.Fatalf("missing store accepted: err=%v calls=%d", err, membership.calls)
		}
	}
}

type retailProofStore struct{ ports.Store }

func (retailProofStore) Authority(context.Context, domain.Scope, bool) (domain.Authority, error) {
	return domain.Authority{Ready: true, Generation: 1, ProofExpiresAt: time.Now().Add(time.Hour)}, nil
}

type retailProofVerifier struct{}

func (retailProofVerifier) Verify(context.Context, domain.Scope, domain.Authority) (domain.AuthorityEvidence, error) {
	return domain.AuthorityEvidence{Generation: 1, HistoryVerified: true, EvidenceHash: "proof"}, nil
}

type retailRecordingStore struct {
	calls      int
	args       [4]string
	allowed    bool
	err        error
	contextKey any
}

func (s *retailRecordingStore) FinanceAllowed(ctx context.Context, tenant, owner, region, permission string) (bool, error) {
	s.calls++
	s.args = [4]string{tenant, owner, region, permission}
	s.contextKey = ctx.Value(retailContextKey{})
	return s.allowed, s.err
}

type retailContextKey struct{}

func TestRetailCrossOwnerPermissionAndContext(t *testing.T) {
	now := time.Now()
	session := identityDomain.Session{TenantID: "de_tenant_" + strings.Repeat("5", 26), PrincipalID: "de_principal_" + strings.Repeat("5", 26), Region: "identity-test", SessionEpoch: 1, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Operator, identityDomain.Player}, IssuedAt: now.Add(-time.Second), ExpiresAt: now.Add(30 * time.Minute)}
	membership := &communityTestMembership{}
	ids := identity.NewService(communityTestVerifier{session}, membership)
	subject, err := ids.Decode("synthetic", now)
	if err != nil {
		t.Fatal(err)
	}
	store := &retailRecordingStore{allowed: true}
	p := NewPublicCore(PublicCoreConfig{Identity: ids, Coordinator: New(Config{Store: retailProofStore{}, Authority: retailProofVerifier{}}), RetailPurchaseAuthority: store})
	actor := commerce.RetailActor{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, OwnerPrincipalID: "other-owner", Region: subject.Region, Role: "OPERATOR", SessionEpoch: subject.SessionEpoch, AuthorizationVersion: subject.AuthorizationVersion}
	ctx := WithSubject(context.WithValue(context.Background(), retailContextKey{}, "original-context"), subject, actor.Role)
	for _, permission := range []string{"read", "reconcile", "refund"} {
		store.calls = 0
		if err := p.RetailPurchaseAuthority(ctx, actor, permission); err != nil {
			t.Fatalf("%s rejected: %v", permission, err)
		}
		if store.calls != 1 || store.args != [4]string{actor.TenantID, actor.OwnerPrincipalID, actor.Region, permission} || store.contextKey != "original-context" {
			t.Fatalf("%s wrong authority call: %+v", permission, store)
		}
	}
	store.calls = 0
	if err := p.RetailPurchaseAuthority(ctx, actor, "purchase"); !errors.Is(err, commerce.ErrRetailUnavailable) || store.calls != 0 {
		t.Fatalf("unapproved permission accepted: %v calls=%d", err, store.calls)
	}
	store.allowed = false
	if err := p.RetailPurchaseAuthority(ctx, actor, "read"); !errors.Is(err, commerce.ErrRetailUnavailable) {
		t.Fatalf("denial accepted: %v", err)
	}
	marker := errors.New("transaction unavailable")
	store.err = marker
	if err := p.RetailPurchaseAuthority(ctx, actor, "read"); !errors.Is(err, commerce.ErrRetailUnavailable) || errors.Is(err, marker) {
		t.Fatalf("transaction failure lost: %v", err)
	}
	store.err = nil
	store.calls = 0
	actor.OwnerPrincipalID = actor.PrincipalID
	if err := p.RetailPurchaseAuthority(ctx, actor, "purchase"); err != nil || store.calls != 0 {
		t.Fatalf("same-owner access changed: %v calls=%d", err, store.calls)
	}
	actor.OwnerPrincipalID = "other-owner"
	actor.Role = "PLAYER"
	ctx = WithSubject(context.WithValue(context.Background(), retailContextKey{}, "original-context"), subject, actor.Role)
	store.calls = 0
	if err := p.RetailPurchaseAuthority(ctx, actor, "read"); !errors.Is(err, commerce.ErrRetailUnavailable) || store.calls != 0 {
		t.Fatalf("player cross-owner access accepted: %v calls=%d", err, store.calls)
	}
}
