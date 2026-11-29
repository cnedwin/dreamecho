package domain

// These are private caller-UOW metadata commands, not send/refund authority.
// The persistent JSON shape is solely AuthorRuntimeBusinessExclusionV1.
type AuthorRuntimeBusinessClosureStage struct {
	Locator            AuthorExecutionLocator
	ExclusionID        string
	CanonicalCauseJSON []byte
}
type AuthorRuntimeBusinessClosureOriginal struct {
	Located                                           bool
	AdmissionHash, AdmissionFingerprint, TerminalHash string
	CanonicalActorJSON, CanonicalExclusionJSON        []byte
}
type LockedAuthorRuntimeBusinessClosure struct {
	TerminalLocated        bool
	CanonicalExclusionJSON []byte
}
type AuthorRuntimeBusinessClosureFinish struct {
	Locator                     AuthorExecutionLocator
	ExclusionHash, TerminalHash string
}
