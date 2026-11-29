package domain

import (
	"encoding/json"
	"time"
)

// This lineage is reconstructed from the immutable first-only AUTHOR row. The
// first call remains in origin author; only subsequent actual calls enter the
// capability_execution origin. Neither row is overwritten or billed twice.
type AuthorCapabilityFirstDispatch struct {
	OperationID            string    `json:"operationId"`
	TaskID                 string    `json:"taskId"`
	AttemptID              string    `json:"attemptId"`
	DispatchID             string    `json:"dispatchId"`
	ProviderCallID         string    `json:"providerCallId"`
	ProviderIdempotencyKey string    `json:"providerIdempotencyKey"`
	ProviderIdentity       string    `json:"providerIdentity"`
	RequestHash            string    `json:"requestHash"`
	AuthorizedAt           time.Time `json:"authorizedAt"`
}

type AuthorCapabilityBackend struct {
	Model               CapabilityProcurementModel `json:"model"`
	EndpointBindingHash string                     `json:"endpointBindingHash"`
	MaxCallsPerMinute   uint32                     `json:"maxCallsPerMinute"`
	MaxOutputTokens     uint64                     `json:"maxOutputTokens"`
}

type AuthorCapabilityFrozenQuote struct {
	Scope     Scope                     `json:"Scope"`
	Plan      CapabilityProcurementPlan `json:"Plan"`
	PlanHash  string                    `json:"PlanHash"`
	Backends  []AuthorCapabilityBackend `json:"Backends"`
	QuoteJSON json.RawMessage           `json:"QuoteJSON"`
}

type AuthorCapabilitySnapshot struct {
	Plan                   CapabilityProcurementPlan
	PlanHash               string
	First                  AuthorCapabilityFirstDispatch
	FirstAuthorizationJSON json.RawMessage
	Backends               []AuthorCapabilityBackend
	History                []CapabilityAttemptHistory
	Health                 []CapabilityHealthState
	ClockAt                time.Time
}

type AuthorCapabilityInitialData struct {
	Frozen       AuthorCapabilityFrozenQuote
	SourcePolicy RoutingPolicyReference
	Route        PerformanceRouteV1
	Models       []RoutingRouteModel
	HealthLocks  RoutingHealthLockSet
}

type AuthorCapabilityConsumption struct {
	Lease                AuthorExecutionLease
	CanonicalRequestJSON []byte
	Health               CapabilityHealthState
}

type AuthorCapabilityObservation struct {
	Lease                    AuthorExecutionLease
	ProviderCallID           string
	Outcome                  string
	CanonicalObservationJSON []byte
}

type AuthorCapabilityCompletion struct {
	Lease          AuthorExecutionLease
	ProviderCallID string
	RequestHash    string
	CandidateHash  string
	ResultSourceID string
	TerminalHash   string
}
