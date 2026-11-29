package facade

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"strings"
	"testing"
	"time"
)

type operatorFixtureAdapter struct {
	initialized, verified int
	session               domain.Session
}

func (*operatorFixtureAdapter) Authorize(context.Context, domain.Session, domain.Role, time.Time) error {
	return nil
}
func (a *operatorFixtureAdapter) InitializeDevelopmentOperatorSession(_ context.Context, s domain.Session, _ string) error {
	a.initialized++
	a.session = s
	return nil
}
func (a *operatorFixtureAdapter) VerifyDevelopmentOperatorSession(_ context.Context, s domain.Session, _ string) error {
	a.verified++
	a.session = s
	return nil
}

func TestDevelopmentOperatorFacadeIsExplicitAndRoleSpecific(t *testing.T) {
	now := time.Now().UTC()
	adapter := &operatorFixtureAdapter{}
	service := NewService(nil, adapter)
	c := DevelopmentAccount{TenantID: "de_tenant_" + strings.Repeat("a", 26), PrincipalID: "de_principal_" + strings.Repeat("b", 26), MembershipID: "de_membership_" + strings.Repeat("c", 26), Region: "local", SessionEpoch: 3, AuthorizationVersion: 4, ExpiresAt: now.Add(time.Minute)}
	if service.InitializeDevelopmentOperatorAccount(context.Background(), c, false, now) == nil || service.VerifyDevelopmentOperatorAccount(context.Background(), c, false) == nil || adapter.initialized != 0 || adapter.verified != 0 {
		t.Fatal("implicit fixture reached adapter")
	}
	if e := service.InitializeDevelopmentOperatorAccount(context.Background(), c, true, now); e != nil {
		t.Fatal(e)
	}
	if e := service.VerifyDevelopmentOperatorAccount(context.Background(), c, true); e != nil {
		t.Fatal(e)
	}
	if adapter.initialized != 1 || adapter.verified != 1 || len(adapter.session.Roles) != 1 || adapter.session.Roles[0] != domain.Operator || !adapter.session.ExpiresAt.Equal(c.ExpiresAt) || adapter.session.SessionEpoch != 3 || adapter.session.AuthorizationVersion != 4 {
		t.Fatal("operator authority changed")
	}
	c.MembershipID = "invalid"
	if service.InitializeDevelopmentOperatorAccount(context.Background(), c, true, now) == nil || service.VerifyDevelopmentOperatorAccount(context.Background(), c, true) == nil {
		t.Fatal("invalid membership reached adapter")
	}
	var absent *Service
	if absent.InitializeDevelopmentOperatorAccount(context.Background(), c, true, now) == nil || absent.VerifyDevelopmentOperatorAccount(context.Background(), c, true) == nil {
		t.Fatal("nil service accepted")
	}
}
