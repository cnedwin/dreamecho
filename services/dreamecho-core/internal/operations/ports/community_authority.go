package ports

import "context"

// CommunityAuthoritySubject carries the already-validated actor identity to the
// transaction-bound community checks. A positive result is not independent authority.
type CommunityAuthoritySubject struct {
	TenantID, PrincipalID, Region      string
	SessionEpoch, AuthorizationVersion uint64
}

type CommunityAuthorityStore interface {
	CheckOriginal(context.Context, CommunityAuthoritySubject, string) (bool, error)
	CheckPurpose(context.Context, CommunityAuthoritySubject, string) (bool, error)
}
