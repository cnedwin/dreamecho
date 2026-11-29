package domain

import "encoding/json"

// Closed released wire values. Application schema/JCS validation remains authoritative.
type PerformanceGenerationSourceReference struct {
	OwnerScopeHash string `json:"ownerScopeHash"`
	SourceID       string `json:"sourceId"`
	SourceRevision uint64 `json:"sourceRevision"`
	ContentHash    string `json:"contentHash"`
}

type PerformanceAuthorInstructionInput struct {
	Kind             string                                 `json:"kind"`
	Instruction      string                                 `json:"instruction"`
	ReferenceSources []PerformanceGenerationSourceReference `json:"referenceSources"`
}

type PerformanceQuoteAcceptance struct {
	Kind         string `json:"kind"`
	QuoteID      string `json:"quoteId"`
	QuoteTag     string `json:"quoteTag"`
	PriceVersion string `json:"priceVersion"`
	TaskHash     string `json:"taskHash"`
}

type CreateAuthoringPerformanceRequest struct {
	OwnerScopeHash string                            `json:"ownerScopeHash"`
	Acceptance     PerformanceQuoteAcceptance        `json:"acceptance"`
	Input          PerformanceAuthorInstructionInput `json:"input"`
}

type PerformanceReservationAnchor struct {
	Kind        string                   `json:"kind"`
	OperationID string                   `json:"operationId"`
	Purpose     PerformanceAuthorPurpose `json:"purpose"`
}

type PerformanceAdmissionBinding struct {
	OperationType   string                     `json:"operationType"`
	TargetID        string                     `json:"targetId"`
	OwnerScopeHash  string                     `json:"ownerScopeHash"`
	Acceptance      PerformanceQuoteAcceptance `json:"acceptance"`
	Task            PerformanceQuoteTask       `json:"task"`
	ClientMessageID *string                    `json:"clientMessageId"`
}

type PerformanceAdmissionOriginalQuery struct {
	OperationType      string `json:"operationType"`
	TargetID           string `json:"targetId"`
	OwnerScopeHash     string `json:"ownerScopeHash"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
}

type PerformanceMoneyState struct {
	ReservedUnits CreditUnits `json:"reservedUnits"`
	HeldUnits     CreditUnits `json:"heldUnits"`
	CapturedUnits CreditUnits `json:"capturedUnits"`
	ReleasedUnits CreditUnits `json:"releasedUnits"`
}

type PerformanceAcceptedQuotaWindowState struct {
	Kind         string `json:"kind"`
	StartsAt     string `json:"startsAt"`
	EndsAt       string `json:"endsAt"`
	HardHeld     uint64 `json:"hardHeld"`
	HardUsed     uint64 `json:"hardUsed"`
	HardReleased uint64 `json:"hardReleased"`
	FreeHeld     uint64 `json:"freeHeld"`
	FreeUsed     uint64 `json:"freeUsed"`
	FreeReleased uint64 `json:"freeReleased"`
}

type PerformanceAcceptedQuotaState struct {
	Quantity            uint64                                `json:"quantity"`
	AllocationHash      string                                `json:"allocationHash"`
	HardLogicalKeyCount uint64                                `json:"hardLogicalKeyCount"`
	FreeBasisVersion    *string                               `json:"freeBasisVersion"`
	Windows             []PerformanceAcceptedQuotaWindowState `json:"windows"`
}

type PerformanceFundingState struct {
	ReservationID string                        `json:"reservationId"`
	Phase         string                        `json:"phase"`
	Money         PerformanceMoneyState         `json:"money"`
	Quota         PerformanceAcceptedQuotaState `json:"quota"`
}

type PerformanceAdmissionBody struct {
	OperationID    string                               `json:"operationId"`
	OwnerScopeHash string                               `json:"ownerScopeHash"`
	Binding        PerformanceAdmissionBinding          `json:"binding"`
	Anchor         PerformanceReservationAnchor         `json:"anchor"`
	Quote          PerformanceRetailQuote               `json:"quote"`
	InputSource    PerformanceGenerationSourceReference `json:"inputSource"`
	Funding        PerformanceFundingState              `json:"funding"`
	AcceptedAt     string                               `json:"acceptedAt"`
}

type PerformanceAdmissionMetadata struct {
	ContentHash string `json:"contentHash"`
	Tag         string `json:"tag"`
}

type PerformanceAdmission struct {
	Body     PerformanceAdmissionBody     `json:"body"`
	Metadata PerformanceAdmissionMetadata `json:"metadata"`
}

type PerformanceAdmissionReceipt struct {
	OperationID          string `json:"operationId"`
	OperationType        string `json:"operationType"`
	TargetID             string `json:"targetId"`
	OwnerScopeHash       string `json:"ownerScopeHash"`
	IdempotencyKey       string `json:"idempotencyKey"`
	RequestFingerprint   string `json:"requestFingerprint"`
	AdmissionContentHash string `json:"admissionContentHash"`
	AdmissionTag         string `json:"admissionTag"`
	AcceptedAt           string `json:"acceptedAt"`
}

type PerformanceAdmissionWrite struct {
	Admission PerformanceAdmission        `json:"admission"`
	Receipt   PerformanceAdmissionReceipt `json:"receipt"`
}

type PerformanceGeneratedResultReference struct {
	ResultID       string                               `json:"resultId"`
	Kind           string                               `json:"kind"`
	Source         PerformanceGenerationSourceReference `json:"source"`
	ContentHash    string                               `json:"contentHash"`
	CanonicalBytes uint64                               `json:"canonicalBytes"`
}

type PerformanceCommittedTerminalBody struct {
	Kind                        string                              `json:"kind"`
	OperationID                 string                              `json:"operationId"`
	OwnerScopeHash              string                              `json:"ownerScopeHash"`
	AdmissionContentHash        string                              `json:"admissionContentHash"`
	AdmissionRequestFingerprint string                              `json:"admissionRequestFingerprint"`
	CommitKey                   string                              `json:"commitKey"`
	ControlVersion              uint64                              `json:"controlVersion"`
	Fence                       uint64                              `json:"fence"`
	AuthorityGeneration         uint64                              `json:"authorityGeneration"`
	GenerationManifestHash      string                              `json:"generationManifestHash"`
	SettlementID                string                              `json:"settlementId"`
	Result                      PerformanceGeneratedResultReference `json:"result"`
	Funding                     PerformanceFundingState             `json:"funding"`
	OccurredAt                  string                              `json:"occurredAt"`
}

type PerformanceAbortedTerminalBody struct {
	Kind                        string                  `json:"kind"`
	OperationID                 string                  `json:"operationId"`
	OwnerScopeHash              string                  `json:"ownerScopeHash"`
	AdmissionContentHash        string                  `json:"admissionContentHash"`
	AdmissionRequestFingerprint string                  `json:"admissionRequestFingerprint"`
	DecisionID                  string                  `json:"decisionId"`
	ReleaseOperationID          string                  `json:"releaseOperationId"`
	NegativeEvidenceHash        string                  `json:"negativeEvidenceHash"`
	Reason                      string                  `json:"reason"`
	ControlVersion              uint64                  `json:"controlVersion"`
	ClosedFence                 uint64                  `json:"closedFence"`
	NextFence                   uint64                  `json:"nextFence"`
	AuthorityGeneration         uint64                  `json:"authorityGeneration"`
	Funding                     PerformanceFundingState `json:"funding"`
	OccurredAt                  string                  `json:"occurredAt"`
}

type PerformanceTerminalMetadata struct {
	ContentHash string `json:"contentHash"`
	Tag         string `json:"tag"`
}

type PerformanceTerminal struct {
	Body     json.RawMessage             `json:"body"`
	Metadata PerformanceTerminalMetadata `json:"metadata"`
}

type PerformanceTerminalOriginalQuery struct {
	OwnerScopeHash              string `json:"ownerScopeHash"`
	OperationID                 string `json:"operationId"`
	AdmissionContentHash        string `json:"admissionContentHash"`
	AdmissionRequestFingerprint string `json:"admissionRequestFingerprint"`
}

type PerformanceOperationStateBody struct {
	Admission           PerformanceAdmission    `json:"admission"`
	ControlVersion      uint64                  `json:"controlVersion"`
	Fence               uint64                  `json:"fence"`
	AuthorityGeneration uint64                  `json:"authorityGeneration"`
	Status              string                  `json:"status"`
	Funding             PerformanceFundingState `json:"funding"`
	Terminal            *PerformanceTerminal    `json:"terminal"`
}

type PerformanceOperationStateMetadata struct {
	ContentHash string `json:"contentHash"`
	Tag         string `json:"tag"`
}

type PerformanceOperationState struct {
	Body     PerformanceOperationStateBody     `json:"body"`
	Metadata PerformanceOperationStateMetadata `json:"metadata"`
}

type PerformanceCancellationRequest struct {
	OwnerScopeHash         string `json:"ownerScopeHash"`
	AdmissionContentHash   string `json:"admissionContentHash"`
	ExpectedControlVersion uint64 `json:"expectedControlVersion"`
	Reason                 string `json:"reason"`
}

type PerformanceCancellationDecisionBody struct {
	OperationID string                         `json:"operationId"`
	Request     PerformanceCancellationRequest `json:"request"`
	Disposition string                         `json:"disposition"`
	Terminal    PerformanceTerminal            `json:"terminal"`
	DecidedAt   string                         `json:"decidedAt"`
}

type PerformanceCancellationMetadata struct {
	ContentHash string `json:"contentHash"`
	Tag         string `json:"tag"`
}

type PerformanceCancellationDecision struct {
	Body     PerformanceCancellationDecisionBody `json:"body"`
	Metadata PerformanceCancellationMetadata     `json:"metadata"`
}

type PerformanceCancellationReceipt struct {
	OperationID         string `json:"operationId"`
	OperationType       string `json:"operationType"`
	OwnerScopeHash      string `json:"ownerScopeHash"`
	IdempotencyKey      string `json:"idempotencyKey"`
	RequestFingerprint  string `json:"requestFingerprint"`
	DecisionContentHash string `json:"decisionContentHash"`
	DecisionTag         string `json:"decisionTag"`
	DecidedAt           string `json:"decidedAt"`
}

type PerformanceCancellationWrite struct {
	Decision PerformanceCancellationDecision `json:"decision"`
	Receipt  PerformanceCancellationReceipt  `json:"receipt"`
}

type PerformanceCancellationOriginalQuery struct {
	OperationType      string `json:"operationType"`
	TargetID           string `json:"targetId"`
	OwnerScopeHash     string `json:"ownerScopeHash"`
	IdempotencyKey     string `json:"idempotencyKey"`
	RequestFingerprint string `json:"requestFingerprint"`
}

type PerformanceAuthorPurpose struct {
	Kind          string          `json:"kind"`
	Editor        json.RawMessage `json:"editor,omitempty"`
	BranchID      string          `json:"branchId,omitempty"`
	SourceRunID   string          `json:"sourceRunId,omitempty"`
	Source        json.RawMessage `json:"source,omitempty"`
	ApprovedCueID string          `json:"approvedCueId,omitempty"`
	Locale        string          `json:"locale"`
}
