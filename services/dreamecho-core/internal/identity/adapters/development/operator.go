package development

import (
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/identity/domain"
	"time"
)

func (i *Issuer) IssueOperator(c identity.DevelopmentAccount, now time.Time) (string, error) {
	if i == nil || !c.ExpiresAt.After(now) || c.ExpiresAt.Sub(now) > time.Hour {
		return "", domain.ErrUnauthorized
	}
	ttl := c.ExpiresAt.Sub(now)
	if i.ttl < ttl {
		ttl = i.ttl
	}
	bounded := &Issuer{key: i.key, ttl: ttl}
	return bounded.Issue(domain.Session{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Region: c.Region, SessionEpoch: c.SessionEpoch, AuthorizationVersion: c.AuthorizationVersion, Roles: []domain.Role{domain.Operator}}, now)
}
