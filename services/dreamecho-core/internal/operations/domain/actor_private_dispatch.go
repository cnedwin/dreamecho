package domain

import (
	"encoding/json"
	"time"
)

// A purpose-specific audited link to an existing real World-text physical
// registration. That existing registration alone grants no private purpose.
type ActorPrivateRuntimeRoute struct {
	Stage, ModelKey, RouteHash, OutputRightsHash string
	RuntimeAuthorization                         PlayerTextRuntimeAuthorization
	ValidUntil                                   time.Time
}
type ActorPrivatePolicyBinding struct {
	ReleaseHash                string          `json:"releaseHash"`
	RoleConsentHash            string          `json:"roleConsentHash"`
	PolicyHash                 string          `json:"policyHash"`
	PrivateReadConsentHash     string          `json:"privateReadConsentHash"`
	PrivatePlanningConsentHash string          `json:"privatePlanningConsentHash"`
	Configuration              json.RawMessage `json:"configuration"`
	ExpiresAt                  time.Time       `json:"expiresAt"`
}

type ActorPrivateDispatchConsumption struct {
	Scope                                                                Scope
	Identity                                                             Identity
	Stage, ActorCharacterID, DispatchID, ProviderCallID, AuthorizationID string
	AttemptID, QuoteID, PlanHash, RequestHash, ContextHash, ManifestHash string
	Route                                                                ActorPrivateRuntimeRoute
	ProviderIdempotencyKey                                               string
	Job                                                                  PlayerTextJobBinding
	Fence, AuthorityGeneration, ExpectedRevision                         uint64
	SupplierCurrency                                                     string
	SupplierUpperBoundMinor                                              uint64
	IssuedAt, ExpiresAt                                                  time.Time
	// Transient statement evidence; only authorization metadata and hashes are
	// persisted by SQL. Never duplicate private context or public output bodies.
	DraftJSON, ContextJSON, ManifestJSON json.RawMessage
}

type ActorPrivateRuntimeOutcome struct {
	SchemaVersion  string          `json:"schemaVersion"`
	Status         string          `json:"status"`
	DispatchID     string          `json:"dispatchId"`
	ProviderCallID string          `json:"providerCallId"`
	RequestHash    string          `json:"requestHash"`
	Selection      json.RawMessage `json:"selection,omitempty"`
	Items          json.RawMessage `json:"items,omitempty"`
	Transport      json.RawMessage `json:"transport"`
}

type ActorPrivateOutcomeRecord struct {
	Scope                                                                           Scope
	Identity                                                                        Identity
	DispatchID, ProviderCallID, RequestHash, ResponseHash, Status, SelectedOptionID string
	Transport                                                                       json.RawMessage
}
