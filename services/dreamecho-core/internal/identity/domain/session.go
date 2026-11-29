package domain

import (
	"errors"
	"regexp"
	"time"
)

var ErrUnauthorized = errors.New("session authorization denied")
var ErrForbidden = errors.New("current session lacks required role")

type Role string

const (
	Player   Role = "PLAYER"
	Author   Role = "AUTHOR"
	Operator Role = "OPERATOR"
)

type Session struct {
	TenantID             string    `json:"tenantId"`
	PrincipalID          string    `json:"principalId"`
	Region               string    `json:"region"`
	SessionEpoch         uint64    `json:"sessionEpoch"`
	AuthorizationVersion uint64    `json:"authorizationVersion"`
	Roles                []Role    `json:"roles"`
	IssuedAt             time.Time `json:"issuedAt"`
	ExpiresAt            time.Time `json:"expiresAt"`
}

var principalPattern = regexp.MustCompile(`^de_principal_[0-9a-hjkmnp-tv-z]{26}$`)
var tenantPattern = regexp.MustCompile(`^de_tenant_[0-9a-hjkmnp-tv-z]{26}$`)
var regionPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)

func (s Session) Validate(now time.Time) error {
	if !principalPattern.MatchString(s.PrincipalID) || !tenantPattern.MatchString(s.TenantID) || !regionPattern.MatchString(s.Region) || s.SessionEpoch > 9007199254740991 || s.AuthorizationVersion == 0 || s.AuthorizationVersion > 9007199254740991 || now.IsZero() || s.IssuedAt.IsZero() || s.ExpiresAt.IsZero() || s.IssuedAt.After(now) || !s.ExpiresAt.After(now) || s.ExpiresAt.Sub(s.IssuedAt) > time.Hour || len(s.Roles) < 1 || len(s.Roles) > 3 {
		return ErrUnauthorized
	}
	seen := map[Role]bool{}
	for _, role := range s.Roles {
		if seen[role] || (role != Player && role != Author && role != Operator) {
			return ErrUnauthorized
		}
		seen[role] = true
	}
	return nil
}
func (s Session) Clone() Session { s.Roles = append([]Role(nil), s.Roles...); return s }
func (s Session) HasRole(role Role) bool {
	for _, r := range s.Roles {
		if r == role {
			return true
		}
	}
	return false
}
