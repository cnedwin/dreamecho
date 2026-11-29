package development

import (
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/identity/domain"
	"time"
)

func (i *Issuer) IssuePlayer(c identity.DevelopmentAccount, now time.Time) (string, error) {
	return i.Issue(domain.Session{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Region: c.Region, SessionEpoch: c.SessionEpoch, AuthorizationVersion: c.AuthorizationVersion, Roles: []domain.Role{domain.Player}}, now)
}
