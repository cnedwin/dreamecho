package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"

	"time"
)

// This is a narrow callback for the separate retail service. It retains the
// genuine subject proof installed by actual current HTTP authentication and performs no
// principal/role construction from signed merchant or customer JSON.
func (p *PublicCore) RetailPurchaseAuthority(ctx context.Context, a commerce.RetailActor, permission string) error {
	if p == nil || p.config.Identity == nil || p.config.Coordinator == nil || !routingDependencyPresent(p.config.RetailPurchaseAuthority) {
		return commerce.ErrRetailUnavailable
	}
	subject, role, ok := SubjectFromContext(ctx)
	if !ok || role != a.Role || subject.TenantID != a.TenantID || subject.PrincipalID != a.PrincipalID || subject.Region != a.Region || subject.SessionEpoch != a.SessionEpoch || subject.AuthorizationVersion != a.AuthorizationVersion {
		return commerce.ErrRetailUnavailable
	}
	if e := p.config.Identity.AuthorizeInTransaction(ctx, subject, role, time.Now()); e != nil {
		return e
	}
	if e := p.contentAuthority(ctx, PublicRequest{Subject: subject}, true); e != nil {
		return e
	}
	if a.OwnerPrincipalID != a.PrincipalID {
		if role != "OPERATOR" || permission != "read" && permission != "reconcile" && permission != "refund" {
			return commerce.ErrRetailUnavailable
		}
		allowed, e := p.config.RetailPurchaseAuthority.FinanceAllowed(ctx, a.TenantID, a.OwnerPrincipalID, a.Region, permission)
		if e != nil || !allowed {
			return commerce.ErrRetailUnavailable
		}
	}
	return nil
}
