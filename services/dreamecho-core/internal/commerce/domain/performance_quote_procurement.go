package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"time"
)

// Each branch is a complete immutable procurement commitment. A quote is still
// only a reviewed price: it does not reserve funds or authorize a dispatch.
// Separate pointers make a mixed capability/actor-cast object unrepresentable
// on the wire. Domain modules do not import one another's implementation.
type PerformanceQuoteProcurement struct {
	Capability *CapabilityProcurementTerms
	ActorCast  *ActorPrivateCastProcurementTerms
}

func (p PerformanceQuoteProcurement) MarshalJSON() ([]byte, error) {
	if p.Capability != nil && p.ActorCast == nil && p.Capability.Kind == "capability_execution" {
		return json.Marshal(p.Capability)
	}
	if p.ActorCast != nil && p.Capability == nil && p.ActorCast.Kind == "world_actor_cast" {
		return json.Marshal(p.ActorCast)
	}
	return nil, ErrPerformanceQuoteInvalid
}
func (p *PerformanceQuoteProcurement) UnmarshalJSON(raw []byte) error {
	if p == nil || len(raw) > 49152 {
		return ErrPerformanceQuoteInvalid
	}
	var head struct{ Kind string }
	if json.Unmarshal(raw, &head) != nil {
		return ErrPerformanceQuoteInvalid
	}
	var next PerformanceQuoteProcurement
	switch head.Kind {
	case "capability_execution":
		next.Capability = new(CapabilityProcurementTerms)
	case "world_actor_cast":
		next.ActorCast = new(ActorPrivateCastProcurementTerms)
	default:
		return ErrPerformanceQuoteInvalid
	}
	var target any = next.Capability
	if next.ActorCast != nil {
		target = next.ActorCast
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil {
		return ErrPerformanceQuoteInvalid
	}
	if _, err := d.Token(); err != io.EOF {
		return ErrPerformanceQuoteInvalid
	}
	*p = next
	return nil
}

type CapabilityProcurementPool struct {
	Currency                    string `json:"currency"`
	MinorExponent               uint32 `json:"minorExponent"`
	UpperBoundMinor             uint64 `json:"upperBoundMinor"`
	MaxUnknownLiabilityMinor    uint64 `json:"maxUnknownLiabilityMinor"`
	NormalCallLimit             uint32 `json:"normalCallLimit"`
	ExtraCallLimit              uint32 `json:"extraCallLimit"`
	ExplicitBackupConsent       bool   `json:"explicitBackupConsent"`
	NoAdditionalUserCharge      bool   `json:"noAdditionalUserCharge"`
	ReadOnlyPollCallLimit       uint32 `json:"readOnlyPollCallLimit"`
	ReadOnlyPollUpperBoundMinor uint64 `json:"readOnlyPollUpperBoundMinor"`
}

type CapabilityProcurementModel struct {
	LogicalModelKey          string    `json:"logicalModelKey"`
	ProviderIdentity         string    `json:"providerIdentity"`
	ProviderProfileKey       string    `json:"providerProfileKey"`
	ProviderModelKey         string    `json:"providerModelKey"`
	DeploymentID             string    `json:"deploymentId"`
	DeploymentRevision       uint64    `json:"deploymentRevision"`
	ConfigurationHash        string    `json:"configurationHash"`
	PhysicalBindingHash      string    `json:"physicalBindingHash"`
	UpperBoundMinor          uint64    `json:"upperBoundMinor"`
	SupplierCurrency         string    `json:"supplierCurrency"`
	MinorExponent            uint32    `json:"minorExponent"`
	OutputRightsEvidenceHash string    `json:"outputRightsEvidenceHash"`
	ValidUntil               time.Time `json:"validUntil"`
}

type CapabilityProcurementTerms struct {
	Kind                    string                       `json:"kind"`
	SchemaVersion           string                       `json:"schemaVersion"`
	OwnerScopeHash          string                       `json:"ownerScopeHash"`
	InputHash               string                       `json:"inputHash"`
	Capability              string                       `json:"capability"`
	RequiredRole            string                       `json:"requiredRole"`
	PolicyHash              string                       `json:"policyHash"`
	CircuitPolicy           PerformanceRouteV1           `json:"circuitPolicy"`
	Pool                    CapabilityProcurementPool    `json:"pool"`
	Models                  []CapabilityProcurementModel `json:"models"`
	KnownFailureMaxAttempts uint32                       `json:"knownFailureMaxAttempts"`
	RetryBackoffMs          uint32                       `json:"retryBackoffMs"`
	DeadlineAt              time.Time                    `json:"deadlineAt"`
	ValidUntil              time.Time                    `json:"validUntil"`
}

type PerformanceRouteV1 struct {
	Key                     string   `json:"key"`
	Capability              string   `json:"capability"`
	PrimaryModelKey         string   `json:"primaryModelKey"`
	BackupModelKeys         []string `json:"backupModelKeys"`
	KnownFailureMaxAttempts uint64   `json:"knownFailureMaxAttempts"`
	FailureThreshold        uint64   `json:"failureThreshold"`
	FailureWindowSeconds    uint64   `json:"failureWindowSeconds"`
	CooldownSeconds         uint64   `json:"cooldownSeconds"`
	HalfOpenLeaseSeconds    uint64   `json:"halfOpenLeaseSeconds"`
	RetryBackoffMs          uint64   `json:"retryBackoffMs"`
	OperationDeadlineMs     uint64   `json:"operationDeadlineMs"`
}

type ActorPrivateStagePlan struct {
	Stage                   string `json:"stage"`
	DispatchID              string `json:"dispatchId"`
	ProviderCallID          string `json:"providerCallId"`
	ModelKey                string `json:"modelKey"`
	RouteHash               string `json:"routeHash"`
	AuthorizationID         string `json:"authorizationId"`
	OutputRightsHash        string `json:"outputRightsHash"`
	SupplierUpperBoundMinor uint64 `json:"supplierUpperBoundMinor"`
	MaxOutputTokens         uint64 `json:"maxOutputTokens"`
}

type ActorPrivateCastMember struct {
	ActorCharacterID           string                  `json:"actorCharacterId"`
	Mode                       string                  `json:"mode"`
	PrivateReadConsentHash     string                  `json:"privateReadConsentHash"`
	PrivatePlanningConsentHash string                  `json:"privatePlanningConsentHash"`
	Stages                     []ActorPrivateStagePlan `json:"stages"`
}

type ActorPrivateCastProcurementTerms struct {
	Kind                      string                   `json:"kind"`
	SchemaVersion             string                   `json:"schemaVersion"`
	ReleaseHash               string                   `json:"releaseHash"`
	SupplierCurrency          string                   `json:"supplierCurrency"`
	SupplierPoolMinor         uint64                   `json:"supplierPoolMinor"`
	NormalCallLimit           uint64                   `json:"normalCallLimit"`
	ExtraCallLimit            uint64                   `json:"extraCallLimit"`
	ExtraSupplierPoolMinor    uint64                   `json:"extraSupplierPoolMinor"`
	ExplicitPublicOnlyConsent bool                     `json:"explicitPublicOnlyConsent"`
	Actors                    []ActorPrivateCastMember `json:"actors"`
}
