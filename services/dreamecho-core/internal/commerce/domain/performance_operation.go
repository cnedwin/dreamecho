package domain

import (
	"encoding/json"
	"errors"
	"time"
)

const PerformanceAdmissionFamily = "performance_admission"
const PerformanceCancellationFamily = "performance_cancellation"

var (
	ErrPerformanceOperationInvalid       = errors.New("invalid performance operation")
	ErrPerformanceOperationConflict      = errors.New("performance operation original differs")
	ErrPerformanceOperationStateConflict = errors.New("performance operation state conflicts")
	ErrPerformanceOperationUnavailable   = errors.New("performance operation execution not configured")
	ErrPerformanceOperationCapacity      = errors.New("performance operation capacity exhausted")
	ErrPerformanceQuoteExpired           = errors.New("performance quote expired")
	ErrPerformanceGenerationErased       = errors.New("performance generation source erased")
)

// New public AUTHOR context. Expiry is bound by the trusted authenticator,
// never supplied by the command body. Old quote/account actors stay exact.
type PerformanceOperationActor struct {
	TenantID             string `json:"tenantId"`
	PrincipalID          string `json:"principalId"`
	Region               string `json:"region"`
	RequiredRole         string `json:"requiredRole"`
	InstanceID           string `json:"instanceId,omitempty"`
	BranchID             string `json:"branchId,omitempty"`
	SessionEpoch         uint64 `json:"sessionEpoch"`
	AuthorizationVersion uint64 `json:"authorizationVersion"`
	SubjectExpiresAt     string `json:"subjectExpiresAt"`
	Intent               string `json:"intent"`
}

// Terminal authority belongs to the actual assigned worker/writer. It contains
// no user role, session or subscription eligibility gate.
type PerformanceTerminalActor struct {
	TenantID             string `json:"tenantId"`
	PrincipalID          string `json:"principalId"`
	Region               string `json:"region"`
	OperationID          string `json:"operationId"`
	WorkerID             string `json:"workerId"`
	AssignmentID         string `json:"assignmentId"`
	AssignedServiceLogin string `json:"assignedServiceLogin"`
	WriterID             string `json:"writerId"`
	ControlVersion       uint64 `json:"controlVersion"`
	Fence                uint64 `json:"fence"`
	AuthorityGeneration  uint64 `json:"authorityGeneration"`
	WriterEvidenceHash   string `json:"writerEvidenceHash"`
}
type CreateAuthoringPerformanceCommand struct {
	Request              CreateAuthoringPerformanceRequest `json:"-"`
	IdempotencyKey       string
	InputHash            string
	InputCanonicalBytes  uint64
	CanonicalInputJSON   []byte `json:"-"`
	CanonicalRequestJSON []byte `json:"-"`
}

// Store-facing command contains only the permanent closed input binding.
// No raw instruction or typed input body crosses the financial persistence port.
type PerformanceAdmissionCommandMetadata struct {
	IdempotencyKey      string                     `json:"idempotencyKey"`
	RequestFingerprint  string                     `json:"requestFingerprint"`
	OwnerScopeHash      string                     `json:"ownerScopeHash"`
	Acceptance          PerformanceQuoteAcceptance `json:"acceptance"`
	InputHash           string                     `json:"inputHash"`
	InputCanonicalBytes uint64                     `json:"inputCanonicalBytes"`
}
type PerformanceCancellationCommand struct {
	OperationID          string
	Request              PerformanceCancellationRequest
	IdempotencyKey       string
	RequestFingerprint   string
	CanonicalRequestJSON []byte
}
type PerformanceQuoteRecord = PersistPerformanceQuote
type PerformanceControlWitness struct {
	OperationID          string                               `json:"operationId"`
	CommitKey            string                               `json:"commitKey"`
	ExecutionDeadlineAt  string                               `json:"executionDeadlineAt"`
	Status               string                               `json:"status"`
	ControlVersion       uint64                               `json:"controlVersion"`
	Fence                uint64                               `json:"fence"`
	AuthorityGeneration  uint64                               `json:"authorityGeneration"`
	WriterID             string                               `json:"writerId"`
	WorkerID             string                               `json:"workerId"`
	AssignmentID         string                               `json:"assignmentId"`
	AssignedServiceLogin string                               `json:"assignedServiceLogin"`
	WriterEvidenceHash   string                               `json:"writerEvidenceHash"`
	PreparedResult       *PerformanceGeneratedResultReference `json:"preparedResult"`
	PreparedManifestHash *string                              `json:"preparedManifestHash"`
	PreparedAt           *string                              `json:"preparedAt"`
}

// Immutable reference is separate from the current Content certificate. This
// narrow value is mapped only after Operations/Content validates actual rights.
type PerformanceContentWitness struct {
	Source                 PerformanceGenerationSourceReference `json:"source"`
	Kind                   string                               `json:"kind"`
	OperationID            string                               `json:"operationId"`
	CanonicalBytes         uint64                               `json:"canonicalBytes"`
	SourceEpoch            uint64                               `json:"sourceEpoch"`
	OwnerFence             uint64                               `json:"ownerFence"`
	DAGHash                string                               `json:"dagHash"`
	DependencyManifestHash string                               `json:"dependencyManifestHash"`
	CertificateHash        string                               `json:"certificateHash"`
}
type PerformanceExecutionReadinessWitness struct {
	OwnerScopeHash    string `json:"ownerScopeHash"`
	Capability        string `json:"capability"`
	OfferKey          string `json:"offerKey"`
	ExecutionKind     string `json:"executionKind"`
	ConfigurationHash string `json:"configurationHash"`
	EvidenceHash      string `json:"evidenceHash"`
	ValidUntil        string `json:"validUntil"`
}
type ApprovedPerformanceAdmission struct {
	OperationID         string                               `json:"operationId"`
	ReservationID       string                               `json:"reservationId"`
	QuotePrivateHash    string                               `json:"quotePrivateHash"`
	Source              ApprovedPerformanceQuote             `json:"source"`
	Input               PerformanceContentWitness            `json:"input"`
	Readiness           PerformanceExecutionReadinessWitness `json:"readiness"`
	Control             PerformanceControlWitness            `json:"control"`
	AdmissionValidUntil string                               `json:"admissionValidUntil"`
}
type PerformanceAcceptedCharge struct {
	OperationID   string      `json:"operationId"`
	ReservationID string      `json:"reservationId"`
	ChargeKind    string      `json:"chargeKind"`
	Units         CreditUnits `json:"units"`
}
type PerformanceQuotaAllocation struct {
	Window       PerformanceQuotaWindowKey `json:"window"`
	HardQuantity uint64                    `json:"hardQuantity"`
	FreeQuantity uint64                    `json:"freeQuantity"`
	State        string                    `json:"state"`
}
type PerformanceFunding struct {
	Accepted             PerformanceAcceptedCharge    `json:"accepted"`
	Phase                string                       `json:"phase"`
	Money                PerformanceMoneyState        `json:"money"`
	Allocations          []PerformanceQuotaAllocation `json:"allocations"`
	TerminalEvidenceHash string                       `json:"terminalEvidenceHash"`
}
type PerformanceFundingEvidence struct {
	OperationID         string `json:"operationId"`
	AdmissionHash       string `json:"admissionHash"`
	ControlVersion      uint64 `json:"controlVersion"`
	Fence               uint64 `json:"fence"`
	AuthorityGeneration uint64 `json:"authorityGeneration"`
	EvidenceHash        string `json:"evidenceHash"`
}
type PerformanceCommitEvidence struct {
	PerformanceFundingEvidence
	Result PerformanceGeneratedResultReference
}
type PerformanceNegativeEvidence struct {
	PerformanceFundingEvidence
	ClosedFence   uint64
	NextFence     uint64
	Reason        string
	ExclusionHash string
}
type PerformanceAdmissionFundingRequest struct {
	Actor    PerformanceOperationActor
	Command  PerformanceAdmissionCommandMetadata
	Approved ApprovedPerformanceAdmission
	Quote    PerformanceQuoteRecord
	Funding  PerformanceFunding
}
type PerformanceAdmissionRecord struct {
	Actor                    PerformanceOperationActor    `json:"actor"`
	Write                    PerformanceAdmissionWrite    `json:"write"`
	Funding                  PerformanceFunding           `json:"funding"`
	Approved                 ApprovedPerformanceAdmission `json:"approved"`
	Quote                    PerformanceQuoteRecord       `json:"-"`
	CanonicalBindingJSON     []byte                       `json:"-"`
	CanonicalAdmissionJSON   []byte                       `json:"-"`
	CanonicalResponseJSON    []byte                       `json:"-"`
	CanonicalPrivateJSON     []byte                       `json:"-"`
	CanonicalAllocationsJSON []byte                       `json:"-"`
	BindingHash              string                       `json:"bindingHash"`
	AdmissionHash            string                       `json:"admissionHash"`
	ResponseHash             string                       `json:"responseHash"`
	PrivateHash              string                       `json:"privateHash"`
	AllocationHash           string                       `json:"allocationHash"`
}
type StoredPerformanceAdmissionOriginal struct {
	Located bool
	Record  *PerformanceAdmissionRecord
}
type PerformanceQuotaCounterSnapshot struct {
	Usage    PerformanceQuotaUsage `json:"usage"`
	Revision uint64                `json:"revision"`
}
type PerformanceWalletSnapshot struct {
	Exists    bool
	AccountID string
	Currency  string
	Balance   CreditUnits
	Held      CreditUnits
	Available CreditUnits
	Revision  uint64
}
type LockedPerformanceAdmissionFunding struct {
	ExistingOriginal         *PerformanceAdmissionRecord
	QuoteAcceptedOperationID *string
	Now                      time.Time
	Quote                    PerformanceQuoteRecord
	Control                  PerformanceControlWitness
	Usage                    []PerformanceQuotaCounterSnapshot
	Wallet                   PerformanceWalletSnapshot
}
type PersistPerformanceAdmission struct {
	Record  PerformanceAdmissionRecord
	Command PerformanceAdmissionCommandMetadata
	Locked  LockedPerformanceAdmissionFunding
}
type StoredPerformanceOperationState struct {
	State              PerformanceOperationState
	Admission          PerformanceAdmissionRecord
	Terminal           *PerformanceTerminalRecord
	Funding            PerformanceFunding
	Control            PerformanceControlWitness
	CanonicalStateJSON []byte
}
type PerformanceTerminalRecord struct {
	Terminal              PerformanceTerminal
	Admission             PerformanceAdmissionRecord
	Funding               PerformanceFunding
	Actor                 PerformanceTerminalActor
	CanonicalTerminalJSON []byte
	CanonicalPrivateJSON  []byte
	TerminalHash          string
	PrivateHash           string
	TerminalTag           string
	AdmissionHash         string
	AllocationHash        string
}
type StoredPerformanceTerminalOriginal struct {
	Located bool
	Record  *PerformanceTerminalRecord
}
type ApprovedPerformanceTerminal struct {
	Actor                  PerformanceTerminalActor
	Admission              PerformanceAdmissionRecord
	Current                StoredPerformanceOperationState
	Kind                   string
	Input                  PerformanceContentWitness
	Result                 *PerformanceGeneratedResultReference
	ResultWitness          *PerformanceContentWitness
	GenerationManifestHash string
	Negative               *PerformanceNegativeEvidence
	OccurredAt             string
	SettlementID           string
	DecisionID             string
	ReleaseOperationID     string
	CanonicalResultJSON    []byte `json:"-"`
}
type PersistPerformanceTerminal struct {
	Approved        ApprovedPerformanceTerminal
	Record          PerformanceTerminalRecord
	PreviousFunding PerformanceFunding
}
type ApprovedPerformanceCancellation struct {
	ExistingTerminal *PerformanceTerminalRecord
	Negative         *ApprovedPerformanceTerminal
}
type StoredPerformanceCancellationOriginal struct {
	Located               bool
	Terminal              PerformanceTerminalRecord
	Write                 *PerformanceCancellationWrite
	CanonicalDecisionJSON []byte
	CanonicalResponseJSON []byte
	DecisionHash          string
	ResponseHash          string
}
type PersistPerformanceCancellation struct {
	Command               PerformanceCancellationCommand
	Write                 PerformanceCancellationWrite
	Terminal              PerformanceTerminalRecord
	CanonicalDecisionJSON []byte
	CanonicalResponseJSON []byte
	DecisionHash          string
	ResponseHash          string
}

// The compact persisted private envelope never contains raw instruction/result
// bodies, full Funding.Rows, or a live-user gate for terminal processing.
type PerformanceAcceptedPrivate struct {
	SchemaVersion string                       `json:"schemaVersion"`
	Actor         PerformanceOperationActor    `json:"actor"`
	Approved      ApprovedPerformanceAdmission `json:"approved"`
	Funding       PerformanceFunding           `json:"funding"`
}
type PerformanceTerminalPrivate struct {
	SchemaVersion string                   `json:"schemaVersion"`
	Actor         PerformanceTerminalActor `json:"actor"`
	Funding       PerformanceFunding       `json:"funding"`
}
type PerformanceAuthorWallet struct {
	Kind           string          `json:"kind"`
	Wallet         json.RawMessage `json:"wallet,omitempty"`
	CreditUnit     string          `json:"creditUnit,omitempty"`
	PostedBalance  *CreditUnits    `json:"postedBalance,omitempty"`
	AvailableUnits *CreditUnits    `json:"availableUnits,omitempty"`
	HeldUnits      *CreditUnits    `json:"heldUnits,omitempty"`
	Revision       *uint64         `json:"revision,omitempty"`
}
