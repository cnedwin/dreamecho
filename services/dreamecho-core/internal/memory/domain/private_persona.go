package domain

type PrivatePersonaBinding struct {
	TurnID, RunID, CommitKey, PublicCandidateSourceID string
	Fence, AuthorityGeneration, PlanRevision          uint64
}
type PrivatePersonaStage struct {
	Binding                 PrivatePersonaBinding
	ObserverID, SourceID    string
	ContextJSON, ResultJSON []byte
	Parents                 []SourceRef
}
type PrivatePersonaRecord struct {
	ObserverID, SourceID    string
	ContextJSON, ResultJSON []byte
}
