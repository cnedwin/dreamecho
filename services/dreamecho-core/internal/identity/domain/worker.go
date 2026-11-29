package domain

// AcceptedJobAuthorization is the original account authorization metadata,
// never a player token or a substitute Subject. The job service separately
// proves its own narrowly scoped claim before using this membership check.
type AcceptedJobAuthorization struct {
	TenantID, PrincipalID, Region      string
	SessionEpoch, AuthorizationVersion uint64
}

func (a AcceptedJobAuthorization) Validate() error {
	if !tenantPattern.MatchString(a.TenantID) || !principalPattern.MatchString(a.PrincipalID) || !regionPattern.MatchString(a.Region) || a.SessionEpoch > 9007199254740991 || a.AuthorizationVersion == 0 || a.AuthorizationVersion > 9007199254740991 {
		return ErrUnauthorized
	}
	return nil
}
