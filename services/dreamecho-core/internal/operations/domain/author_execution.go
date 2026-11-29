package domain

import (
	"errors"
	"time"
)

var (
	ErrAuthorExecutionUnavailable  = errors.New("author synthetic execution unavailable")
	ErrAuthorExecutionInvalid      = errors.New("invalid author execution metadata")
	ErrAuthorExecutionConflict     = errors.New("author execution original conflict")
	ErrAuthorExecutionContextLimit = errors.New("complete author context exceeds budget")
)

const MaxAuthorSyntheticContextBytes uint64 = 1048576

// These are metadata-only internal values. A lease or hash is not authority;
// the application verifies the real writer and the store checks the actual UOW.
type AuthorExecutionLocator struct {
	Scope       Scope  `json:"scope"`
	TaskID      string `json:"taskId"`
	OperationID string `json:"operationId"`
}

type AuthorExecutionServiceRegistration struct {
	ServiceKey                 string   `json:"serviceKey"`
	Region                     string   `json:"region"`
	ExecutionLogin             string   `json:"executionLogin"`
	DiscoveryLogin             string   `json:"discoveryLogin"`
	WorkerID                   string   `json:"workerId"`
	WriterID                   string   `json:"writerId"`
	AuthorityIdentityHash      string   `json:"authorityIdentityHash"`
	Version                    uint64   `json:"version"`
	AuthorizationVersion       uint64   `json:"authorizationVersion"`
	IsCurrent                  bool     `json:"isCurrent"`
	Active                     bool     `json:"active"`
	ExecutionKind              string   `json:"executionKind"`
	HandlerKey                 string   `json:"handlerKey"`
	HandlerVersion             string   `json:"handlerVersion"`
	RecipeVersion              string   `json:"recipeVersion"`
	ConfigurationHash          string   `json:"configurationHash"`
	CanonicalConfigurationJSON []byte   `json:"-"`
	Capabilities               []string `json:"capabilities"`
	OfferKeys                  []string `json:"offerKeys"`
}

type AuthorExecutionInfrastructure struct {
	ContentGovernance bool
	OperationControl  bool
	NegativeRecovery  bool
	QuotaBackend      bool
	Funding           bool
	Execution         bool
}

type AuthorExecutionTask struct {
	AuthorExecutionLocator
	AdmissionHash                      string    `json:"admissionHash"`
	AdmissionRequestFingerprint        string    `json:"admissionRequestFingerprint"`
	TaskHash                           string    `json:"taskHash"`
	ContextHash                        string    `json:"contextHash"`
	ContextCanonicalBytes              uint64    `json:"contextCanonicalBytes"`
	ServiceKey                         string    `json:"serviceKey"`
	ServiceVersion                     uint64    `json:"serviceVersion"`
	LeaseServiceAuthorizationVersion   uint64    `json:"leaseServiceAuthorizationVersion"`
	CurrentServiceAuthorizationVersion uint64    `json:"currentServiceAuthorizationVersion"`
	ServiceActive                      bool      `json:"serviceActive"`
	ConfigurationHash                  string    `json:"configurationHash"`
	HandlerVersion                     string    `json:"handlerVersion"`
	RecipeVersion                      string    `json:"recipeVersion"`
	CanonicalContextRecipeJSON         []byte    `json:"-"`
	CanonicalConfigurationJSON         []byte    `json:"-"`
	WorkerID                           string    `json:"workerId"`
	AssignmentID                       string    `json:"assignmentId"`
	WriterID                           string    `json:"writerId"`
	AssignedServiceLogin               string    `json:"assignedServiceLogin"`
	WriterEvidenceHash                 string    `json:"writerEvidenceHash"`
	AuthorityGeneration                uint64    `json:"authorityGeneration"`
	AuthorityIdentityHash              string    `json:"authorityIdentityHash"`
	State                              string    `json:"state"`
	TaskVersion                        uint64    `json:"taskVersion"`
	RunnerID                           string    `json:"runnerId"`
	ClaimID                            string    `json:"claimId"`
	LeaseEpoch                         uint64    `json:"leaseEpoch"`
	LeaseUntil                         time.Time `json:"leaseUntil"`
	AvailableAt                        time.Time `json:"availableAt"`
	DeadlineAt                         time.Time `json:"deadlineAt"`
	ClockAt                            time.Time `json:"clockAt"`
	ControlVersion                     uint64    `json:"controlVersion"`
	Fence                              uint64    `json:"fence"`
	HasConsumedDispatch                bool      `json:"hasConsumedDispatch"`
	HasUnknownDispatch                 bool      `json:"hasUnknownDispatch"`
	HasPrepared                        bool      `json:"hasPrepared"`
	LocalAuthorizationHash             *string   `json:"localAuthorizationHash"`
	LocalCompletionHash                *string   `json:"localCompletionHash"`
	TerminalHash                       *string   `json:"terminalHash"`
}

type AuthorExecutionPendingTask struct{ Task AuthorExecutionTask }

type AuthorExecutionLease struct {
	AuthorExecutionLocator
	ServiceKey                  string    `json:"serviceKey"`
	ServiceVersion              uint64    `json:"serviceVersion"`
	ServiceAuthorizationVersion uint64    `json:"serviceAuthorizationVersion"`
	RunnerID                    string    `json:"runnerId"`
	ClaimID                     string    `json:"claimId"`
	LeaseEpoch                  uint64    `json:"leaseEpoch"`
	TaskVersion                 uint64    `json:"taskVersion"`
	LeaseUntil                  time.Time `json:"leaseUntil"`
	AuthorityGeneration         uint64    `json:"authorityGeneration"`
	AuthorityIdentityHash       string    `json:"authorityIdentityHash"`
}

type AuthorExecutionClaim struct {
	AuthorExecutionLocator
	ServiceKey          string
	ServiceVersion      uint64
	RunnerID            string
	ClaimID             string
	ExpectedTaskVersion uint64
	ExpectedLeaseEpoch  uint64
	LeaseDuration       time.Duration
	ExclusionID         *string
}
type AuthorExecutionRenew struct {
	Lease         AuthorExecutionLease
	LeaseDuration time.Duration
}
type AuthorExecutionLocalEvent struct {
	Lease                 AuthorExecutionLease
	EventID               string
	Kind                  string
	BindingHash           string
	ContextHash           string
	ContextCanonicalBytes uint64
	ResultHash            *string
	TerminalHash          *string
}
type AuthorExecutionExclusionRequest struct {
	AuthorExecutionLocator
	Kind                  string
	NextClaimID           string
	NextRunnerID          string
	NextLeaseEpoch        uint64
	ExclusionID           string
	ExpectedTaskVersion   uint64
	ExpectedLeaseEpoch    uint64
	ExpectedClaimID       string
	ExpectedRunnerID      string
	Reason                string
	AuthorityGeneration   uint64
	AuthorityIdentityHash string
	WriterEvidenceHash    string
}
type AuthorExecutionExclusion struct {
	Task                  AuthorExecutionTask
	Kind                  string
	ExclusionID           string
	Reason                string
	EvidenceHash          string
	CanonicalEvidenceJSON []byte
	OccurredAt            time.Time
}
type AuthorExecutionCompletion struct {
	AuthorExecutionLocator
	ExpectedTaskVersion    uint64
	Lease                  *AuthorExecutionLease
	ExclusionID            *string
	TerminalHash           string
	LocalAuthorizationHash *string
	LocalCompletionHash    *string
}
type AuthorExecutionDiscoveryWitness struct {
	DiscoveryLogin string
	ExecutionLogin string
	ServiceKey     string
	Region         string
	ServiceVersion uint64
	ClockAt        time.Time
}
type AuthorExecutionInspection struct {
	Located bool
	Task    *AuthorExecutionTask
}
