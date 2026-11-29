package development

import (
	"dreamecho.local/core/internal/identity/domain"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func fixture() domain.Session {
	return domain.Session{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "local-test", SessionEpoch: 1, AuthorizationVersion: 1, Roles: []domain.Role{domain.Player}}
}
func TestOpaqueDevelopmentTokenIsBoundAndFailsClosed(t *testing.T) {
	now := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	if _, err := NewIssuer([]byte(strings.Repeat("x", 32)), false, 30*time.Minute); err == nil {
		t.Fatal("development issuer enabled in production")
	}
	key := []byte(strings.Repeat("x", 32))
	issuer, err := NewIssuer(key, true, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issuer.Issue(fixture(), now)
	if err != nil {
		t.Fatal(err)
	}
	key[0] = 'z' // Caller cannot mutate an already configured issuer key.
	v, err := issuer.Verify(token, now.Add(time.Second))
	if err != nil || v.PrincipalID != fixture().PrincipalID {
		t.Fatal("issued token failed")
	}
	for _, bad := range []string{token + "\n", token + ".", strings.Replace(token, "de_local_", "other_", 1), "de_local_" + base64.RawURLEncoding.EncodeToString([]byte(`{"roles":["OPERATOR"]}`)) + ".bad"} {
		if _, err := issuer.Verify(bad, now); err == nil {
			t.Fatal("malformed token accepted")
		}
	}
	if _, err := issuer.Verify(token, now.Add(time.Hour)); err == nil {
		t.Fatal("expired token accepted")
	}
	if _, err := issuer.Verify(token, now.Add(-time.Second)); err == nil {
		t.Fatal("future token accepted")
	}
	other, _ := NewIssuer([]byte(strings.Repeat("y", 32)), true, 30*time.Minute)
	if _, err := other.Verify(token, now); err == nil {
		t.Fatal("wrong key accepted")
	}
	v.Roles[0] = domain.Operator
	if v2, err := issuer.Verify(token, now); err != nil || v2.HasRole(domain.Operator) {
		t.Fatal("returned roles mutated token authority")
	}
}
