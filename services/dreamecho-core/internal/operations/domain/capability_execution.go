package domain

import (
	"encoding/json"
	"time"
)

// CapabilityExecutionDispatch is immutable actual consumption metadata. Every
// generation and every GET poll has a different provider call and dispatch.
// Monetary amounts remain in the existing Commerce supplier ledger.
type CapabilityExecutionDispatch struct {
	Scope                   Scope
	OperationID             string
	TaskID                  string
	SourceKind              string
	RequiredRole            string
	Action                  string
	AttemptID               string
	DispatchID              string
	ProviderCallID          string
	ProviderIdempotencyKey  string
	PlanHash                string
	RequestHash             string
	ModelIndex              uint32
	AttemptNumber           uint32
	BudgetKind              string
	OriginalProviderCallID  string
	ProviderJobID           string
	PollSequence            uint32
	SupplierUpperBoundMinor uint64
	ClaimID                 string
	LeaseEpoch              uint64
	ControlVersion          uint64
	Fence                   uint64
	AuthorityGeneration     uint64
	CanonicalRequestJSON    json.RawMessage
	ExpiresAt               time.Time
	ConsumedAt              time.Time
}

type CapabilityExecutionObservation struct {
	ProviderCallID string          `json:"providerCallId"`
	RequestHash    string          `json:"requestHash"`
	Outcome        string          `json:"outcome"` // pending, proposed, unknown, excluded
	OutputHash     string          `json:"outputHash"`
	Transport      json.RawMessage `json:"transport"`
	ProviderJobID  string          `json:"providerJobId,omitempty"`
	MIME           string          `json:"mimeType,omitempty"`
	ContentHash    string          `json:"contentHash,omitempty"`
	ByteSize       uint64          `json:"byteSize,omitempty"`
	RecordedAt     time.Time       `json:"recordedAt"`
}
type CapabilityExecutionSnapshot struct {
	ClockAt    time.Time
	Task       ImageVideoTask
	Generation []CapabilityAttemptHistory
	Polls      []CapabilityPollHistory
	Health     []CapabilityHealthState
	Jobs       []CapabilityProviderJob
}

type ImageVideoStageIntent struct {
	ProviderCallID string          `json:"providerCallId"`
	Identity       json.RawMessage `json:"identity"`
	MIME           string          `json:"mimeType"`
	ContentHash    string          `json:"contentHash"`
	ByteSize       uint64          `json:"byteSize"`
	State          string          `json:"state"` // pending, adopted, erasure_pending, erased
}
