package domain

import "time"

// LearningCommand is an internal Core command. It is never a Runtime grant.
// CandidateSourceID names the immutable, already admitted candidate body; every
// decision and derived body remains a descendant of it for erasure.
type LearningCommand struct {
	TurnID, RunID, SceneID, CandidateSourceID string
	RunDeadline                               time.Time
	Candidate                                 LearningCandidate
}

type LearningReceipt struct {
	CandidateID, ObserverID, RequestFingerprint, PolicyVersion string
	Disposition, Reason, MemoryID, FactID                      string
	RecordedAt                                                 time.Time
}

// LearningWrite is produced by the application policy after loading the exact
// committed evidence snapshot. A repository must recheck that snapshot before
// applying the write in the caller's same transaction.
type LearningWrite struct {
	Command            LearningCommand
	Decision           LearningDecision
	Governance         Governance
	RequestFingerprint string
}

func LearningDerivedSourceID(memoryID string) string {
	return learningIdentity("source", memoryID, "derived")
}

func LearningGrantID(memoryID, permission string) string {
	return learningIdentity("record", memoryID, permission)
}

func LearningCandidateID(sourceID, observerID, ordinal string) string {
	return learningIdentity("candidate", sourceID, observerID, ordinal)
}
