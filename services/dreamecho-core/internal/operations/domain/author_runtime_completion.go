package domain

// Private caller-UOW metadata, never provider/funding authority by construction.
type AuthorRuntimeCompletionStage struct {
	Lease         AuthorExecutionLease
	RequestHash   string
	CandidateHash string
}
type AuthorRuntimeCompletionWrite struct {
	Stage          AuthorRuntimeCompletionStage
	ResultSourceID string
	TerminalHash   string
}
type AuthorRuntimeCompletionOriginal struct {
	Located        bool
	OperationID    string
	RequestHash    string
	CandidateHash  string
	ResultSourceID string
	TerminalHash   string
}

func (c AuthorRuntimeCompletionStage) Validate() error {
	if ValidateAuthorExecutionLocator(c.Lease.AuthorExecutionLocator) != nil || !authorExecutionHash.MatchString(c.RequestHash) || !authorExecutionHash.MatchString(c.CandidateHash) || !authorExecutionCounter(c.Lease.TaskVersion) || !authorExecutionCounter(c.Lease.LeaseEpoch) || c.Lease.LeaseUntil.IsZero() || !authorExecutionKey.MatchString(c.Lease.ServiceKey) || !authorExecutionCounter(c.Lease.ServiceVersion) || !authorExecutionCounter(c.Lease.ServiceAuthorizationVersion) || !authorExecutionID(c.Lease.RunnerID, "worker") || !authorExecutionID(c.Lease.ClaimID, "claim") || !authorExecutionCounter(c.Lease.AuthorityGeneration) || !authorExecutionHash.MatchString(c.Lease.AuthorityIdentityHash) {
		return ErrAuthorExecutionInvalid
	}
	return nil
}
func (c AuthorRuntimeCompletionWrite) Validate() error {
	if c.Stage.Validate() != nil || !ValidPerformancePolicyID(c.ResultSourceID, "gensource") || !authorExecutionHash.MatchString(c.TerminalHash) {
		return ErrAuthorExecutionInvalid
	}
	return nil
}
