package domain

import "encoding/json"

type RoutingProbeID string

func CloneRoutingProbeID(v RoutingProbeID) RoutingProbeID { return routingClone(v) }

func (v RoutingProbeID) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingProbeID RoutingProbeID

func (v RoutingProbeID) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingProbeID(v))
}

func (v *RoutingProbeID) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingProbeID
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingProbeID(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingHealthIdentity struct {
	TenantID     string                  `json:"tenantId" routing:"id=tenant"`
	Region       string                  `json:"region" routing:"minlen=1,maxlen=64"`
	Capability   RoutingAuthorCapability `json:"capability" routing:"enum=ugc_text|ugc_tags"`
	DeploymentID RoutingDeploymentID     `json:"deploymentId"`
}

func CloneRoutingHealthIdentity(v RoutingHealthIdentity) RoutingHealthIdentity {
	return routingClone(v)
}

func (v RoutingHealthIdentity) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingHealthIdentity RoutingHealthIdentity

func (v RoutingHealthIdentity) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingHealthIdentity(v))
}

func (v *RoutingHealthIdentity) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingHealthIdentity
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingHealthIdentity(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingProbeLease struct {
	ProbeID           RoutingProbeID        `json:"probeId"`
	HealthIdentity    RoutingHealthIdentity `json:"healthIdentity"`
	CircuitGeneration uint64                `json:"circuitGeneration" routing:"min=1"`
	ProbeFence        uint64                `json:"probeFence" routing:"min=1"`
	AttemptID         RoutingAttemptID      `json:"attemptId"`
	ClaimedAt         string                `json:"claimedAt" routing:"time"`
	LeaseUntil        string                `json:"leaseUntil" routing:"time"`
}

func CloneRoutingProbeLease(v RoutingProbeLease) RoutingProbeLease { return routingClone(v) }

func (v RoutingProbeLease) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingProbeLease RoutingProbeLease

func (v RoutingProbeLease) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingProbeLease(v))
}

func (v *RoutingProbeLease) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingProbeLease
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingProbeLease(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingOpenIncident struct {
	CircuitGeneration    uint64                 `json:"circuitGeneration" routing:"min=1"`
	OpenedAt             string                 `json:"openedAt" routing:"time"`
	CooldownUntil        string                 `json:"cooldownUntil" routing:"time"`
	TriggeringRouteKey   string                 `json:"triggeringRouteKey" routing:"minlen=1,maxlen=64,key"`
	TriggeringRouteHash  string                 `json:"triggeringRouteHash" routing:"hash"`
	TriggeringPolicyRef  RoutingPolicyReference `json:"triggeringPolicyRef"`
	FailureThreshold     uint64                 `json:"failureThreshold" routing:"min=1,max=10"`
	FailureWindowSeconds uint64                 `json:"failureWindowSeconds" routing:"min=1,max=3600"`
	CooldownSeconds      uint64                 `json:"cooldownSeconds" routing:"min=1,max=3600"`
	TriggerEvidenceHash  string                 `json:"triggerEvidenceHash" routing:"hash"`
	SourceGeneration     uint64                 `json:"sourceGeneration" routing:"min=1"`
	TriggerSamples       []RoutingFailureSample `json:"triggerSamples" routing:"minlen=1,maxlen=10"`
}

func CloneRoutingOpenIncident(v RoutingOpenIncident) RoutingOpenIncident { return routingClone(v) }

func (v RoutingOpenIncident) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingOpenIncident RoutingOpenIncident

func (v RoutingOpenIncident) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingOpenIncident(v))
}

func (v *RoutingOpenIncident) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingOpenIncident
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingOpenIncident(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingHealthRecord struct {
	Identity          RoutingHealthIdentity  `json:"identity"`
	Revision          uint64                 `json:"revision" routing:"min=1"`
	CircuitGeneration uint64                 `json:"circuitGeneration" routing:"min=1"`
	EvaluatedAt       string                 `json:"evaluatedAt" routing:"time"`
	FailureSamples    []RoutingFailureSample `json:"failureSamples" routing:"minlen=0,maxlen=10"`
	State             string                 `json:"state" routing:"enum=closed|open|half_open|probe_resolution_pending"`
	Incident          *RoutingOpenIncident   `json:"incident"`
	Probe             *RoutingProbeLease     `json:"probe"`
}

func CloneRoutingHealthRecord(v RoutingHealthRecord) RoutingHealthRecord { return routingClone(v) }

func (v RoutingHealthRecord) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingHealthRecord RoutingHealthRecord

func (v RoutingHealthRecord) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingHealthRecord(v))
}

func (v *RoutingHealthRecord) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingHealthRecord
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingHealthRecord(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingHealthLock struct {
	Identity                  RoutingHealthIdentity `json:"identity"`
	ExpectedRevision          uint64                `json:"expectedRevision" routing:"min=1"`
	ExpectedCircuitGeneration uint64                `json:"expectedCircuitGeneration" routing:"min=1"`
}

func CloneRoutingHealthLock(v RoutingHealthLock) RoutingHealthLock { return routingClone(v) }

func (v RoutingHealthLock) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingHealthLock RoutingHealthLock

func (v RoutingHealthLock) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingHealthLock(v))
}

func (v *RoutingHealthLock) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingHealthLock
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingHealthLock(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingHealthLockSet []RoutingHealthLock

func CloneRoutingHealthLockSet(v RoutingHealthLockSet) RoutingHealthLockSet { return routingClone(v) }

func (v RoutingHealthLockSet) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingHealthLockSet RoutingHealthLockSet

func (v RoutingHealthLockSet) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingHealthLockSet(v))
}

func (v *RoutingHealthLockSet) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingHealthLockSet
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingHealthLockSet(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingHealthEvent struct {
	SchemaVersion         string                `json:"schemaVersion" routing:"const=1"`
	Identity              RoutingHealthIdentity `json:"identity"`
	AttemptID             RoutingAttemptID      `json:"attemptId"`
	AttemptContentHash    string                `json:"attemptContentHash" routing:"hash"`
	CircuitGeneration     uint64                `json:"circuitGeneration" routing:"min=1"`
	ProbeID               *RoutingProbeID       `json:"probeId"`
	ProbeFence            *uint64               `json:"probeFence" routing:"min=1"`
	Classification        string                `json:"classification" routing:"enum=provider_success|provider_transient_failure|provider_transport_timeout|provider_outcome_unknown|caller_invalid|source_denied|user_cancelled"`
	ExecutionEvidenceHash string                `json:"executionEvidenceHash" routing:"hash"`
	ObservedAt            string                `json:"observedAt" routing:"time"`
	ContentHash           string                `json:"contentHash" routing:"hash"`
	EvidenceID            string                `json:"evidenceId" routing:"id=operation"`
	EventID               string                `json:"eventId" routing:"id=operation"`
	FirstVerifiedAt       string                `json:"firstVerifiedAt" routing:"time"`
}

func CloneRoutingHealthEvent(v RoutingHealthEvent) RoutingHealthEvent { return routingClone(v) }

func (v RoutingHealthEvent) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingHealthEvent RoutingHealthEvent

func (v RoutingHealthEvent) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingHealthEvent(v))
}

func (v *RoutingHealthEvent) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingHealthEvent
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingHealthEvent(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingFailureSample struct {
	ProviderCallID        RoutingProviderCallID `json:"providerCallId"`
	EvidenceID            string                `json:"evidenceId" routing:"id=operation"`
	FirstVerifiedAt       string                `json:"firstVerifiedAt" routing:"time"`
	EventID               string                `json:"eventId" routing:"id=operation"`
	CircuitGeneration     uint64                `json:"circuitGeneration" routing:"min=1"`
	ExecutionEvidenceHash string                `json:"executionEvidenceHash" routing:"hash"`
}

func CloneRoutingFailureSample(v RoutingFailureSample) RoutingFailureSample { return routingClone(v) }

func (v RoutingFailureSample) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingFailureSample RoutingFailureSample

func (v RoutingFailureSample) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingFailureSample(v))
}

func (v *RoutingFailureSample) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingFailureSample
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingFailureSample(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}
