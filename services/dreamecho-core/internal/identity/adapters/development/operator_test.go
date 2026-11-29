package development

import (
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/identity/domain"
	"strings"
	"testing"
	"time"
)

func TestOperatorFixtureTokenHasOnlyOperatorRoleAndCannotExtendOriginalExpiry(t *testing.T) {
	now := time.Now().UTC()
	issuer, err := NewIssuer([]byte(strings.Repeat("a", 32)), true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	account := identity.DevelopmentAccount{TenantID: "de_tenant_" + strings.Repeat("8", 26), PrincipalID: "de_principal_" + strings.Repeat("8", 26), Region: "operator-development", MembershipID: "de_membership_" + strings.Repeat("8", 26), SessionEpoch: 2, AuthorizationVersion: 3, ExpiresAt: now.Add(20 * time.Minute)}
	token, err := issuer.IssueOperator(account, now)
	if err != nil {
		t.Fatal(err)
	}
	session, err := issuer.Verify(token, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(session.Roles) != 1 || session.Roles[0] != domain.Operator || session.HasRole(domain.Player) || session.ExpiresAt.After(account.ExpiresAt) || session.SessionEpoch != account.SessionEpoch || session.AuthorizationVersion != account.AuthorizationVersion {
		t.Fatal("OPERATOR fixture became a PLAYER or renewed original authority")
	}
	account.ExpiresAt = now.Add(-time.Second)
	if _, err = issuer.IssueOperator(account, now); err == nil {
		t.Fatal("expired OPERATOR fixture received a token")
	}
}
