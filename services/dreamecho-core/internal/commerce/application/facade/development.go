package facade

import (
	"context"
	"strings"
)

// SeedDevelopmentWallet initializes explicit local fixture credits before any
// story exists. It is never exposed as a public wallet mutation API.
func (s *Service) SeedDevelopmentWallet(ctx context.Context, o OwnerScope, curr, key string, units CreditUnits, explicitDevelopment bool) (Wallet, error) {
	if s == nil || s.store == nil || !explicitDevelopment || !strings.HasPrefix(o.TenantID, "de_tenant_") || !typedID.MatchString(o.TenantID) || !strings.HasPrefix(o.PrincipalID, "de_principal_") || !typedID.MatchString(o.PrincipalID) || len(o.Region) < 1 || len(o.Region) > 64 || !currency.MatchString(curr) || len(key) < 1 || len(key) > 80 || units == 0 || units.Validate() != nil {
		return Wallet{}, ErrInvalid
	}
	return s.store.SeedDevelopmentCredits(ctx, Scope{TenantID: o.TenantID, PrincipalID: o.PrincipalID, Region: o.Region}, curr, key, units)
}
