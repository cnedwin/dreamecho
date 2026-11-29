package domain

import (
	"strings"
	"testing"
	"time"
)

func TestSessionRejectsAmbiguousAuthority(t *testing.T) {
	now := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	valid := Session{TenantID: "de_tenant_" + strings.Repeat("1", 26), PrincipalID: "de_principal_" + strings.Repeat("1", 26), Region: "local-test", AuthorizationVersion: 1, SessionEpoch: 1, Roles: []Role{Player}, IssuedAt: now, ExpiresAt: now.Add(time.Minute)}
	if valid.Validate(now) != nil {
		t.Fatal("valid session rejected")
	}
	cases := map[string]func(*Session){"owner": func(s *Session) { s.PrincipalID = s.TenantID }, "version": func(s *Session) { s.AuthorizationVersion = 0 }, "safe counter": func(s *Session) { s.SessionEpoch = 9007199254740992 }, "expiry": func(s *Session) { s.ExpiresAt = now }, "future": func(s *Session) { s.IssuedAt = now.Add(time.Second) }, "lifetime": func(s *Session) { s.ExpiresAt = now.Add(time.Hour + time.Second) }, "duplicate role": func(s *Session) { s.Roles = []Role{Player, Player} }, "service role": func(s *Session) { s.Roles = []Role{"SERVICE"} }, "region": func(s *Session) { s.Region = "x\nother" }}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s := valid.Clone()
			change(&s)
			if s.Validate(now) == nil {
				t.Fatal("invalid authority accepted")
			}
		})
	}
	clone := valid.Clone()
	clone.Roles[0] = Operator
	if valid.HasRole(Operator) {
		t.Fatal("role alias")
	}
}
