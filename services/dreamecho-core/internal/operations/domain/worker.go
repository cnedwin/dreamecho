package domain

import "time"

// Worker metadata contains no player token, input, generated body or memory.
type WorkerLocator struct {
	Scope    Scope
	Identity Identity
	JobID    string
}

type WorkerJob struct {
	WorkerLocator
	ServiceLogin, State, LeaseOwner, ClaimID, LastErrorCode                                            string
	Fence, LeaseGeneration, RetryCount, RetryLimit, AcceptedSessionEpoch, AcceptedAuthorizationVersion uint64
	LeaseUntil, AvailableAt, DeadlineAt, ClockAt                                                       time.Time
	HasConsumedDispatch, HasUnknownDispatch, HasPrepared, HasActiveLineage                             bool
	ServiceActive                                                                                      bool
	CurrentServiceVersion, LeaseServiceVersion                                                         uint64
}

type WorkerLeaseMatch struct {
	Identity                               Identity
	JobID, ServiceLogin, WorkerID, ClaimID string
	Fence, LeaseGeneration                 uint64
	LeaseServiceVersion                    uint64
}

type WorkerClaim struct {
	Identity                                         Identity
	JobID, ServiceLogin, WorkerID, ClaimID           string
	ExpectedLeaseGeneration, ExpectedFence, NewFence uint64
	LeaseDuration                                    time.Duration
}

type WorkerRenew struct {
	Match         WorkerLeaseMatch
	LeaseDuration time.Duration
}

type WorkerDiscoveryWitness struct {
	ServiceLogin, Region string
	ClockAt              time.Time
}
