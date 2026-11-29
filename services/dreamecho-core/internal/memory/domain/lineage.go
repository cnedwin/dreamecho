package domain

import "errors"

var ErrLineageCapacity = errors.New("complete lineage exceeds reserved graph capacity")

type LineagePlanIdentity struct {
	TurnID, RunID, CommitKey                 string
	Fence, AuthorityGeneration, PlanRevision uint64
}

// LineagePlan reserves only topology. A source, hash or body is never invented
// for an artifact whose content has not yet been produced.
type LineagePlan struct {
	Identity                                                LineagePlanIdentity
	CandidateSourceID, DeliverySourceID, ContextBindingHash string
	Sources                                                 []SourceRef
}

type LineageReservation struct {
	Identity                                                LineagePlanIdentity
	PlanHash, State                                         string
	CandidateSourceID, DeliverySourceID, ContextBindingHash string
	Sources                                                 []SourceRef
}

type LineageCloseCommand struct {
	Identity LineagePlanIdentity
	Outcome  string
}
