package domain

import (
	"encoding/json"
	"errors"
	"time"
)

type RoutingDeploymentID string

func CloneRoutingDeploymentID(v RoutingDeploymentID) RoutingDeploymentID { return routingClone(v) }

func (v RoutingDeploymentID) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingDeploymentID RoutingDeploymentID

func (v RoutingDeploymentID) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingDeploymentID(v))
}

func (v *RoutingDeploymentID) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingDeploymentID
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingDeploymentID(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAttemptID string

func CloneRoutingAttemptID(v RoutingAttemptID) RoutingAttemptID { return routingClone(v) }

func (v RoutingAttemptID) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAttemptID RoutingAttemptID

func (v RoutingAttemptID) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAttemptID(v))
}

func (v *RoutingAttemptID) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAttemptID
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAttemptID(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingDispatchID string

func CloneRoutingDispatchID(v RoutingDispatchID) RoutingDispatchID { return routingClone(v) }

func (v RoutingDispatchID) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingDispatchID RoutingDispatchID

func (v RoutingDispatchID) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingDispatchID(v))
}

func (v *RoutingDispatchID) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingDispatchID
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingDispatchID(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingProviderCallID string

func CloneRoutingProviderCallID(v RoutingProviderCallID) RoutingProviderCallID {
	return routingClone(v)
}

func (v RoutingProviderCallID) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingProviderCallID RoutingProviderCallID

func (v RoutingProviderCallID) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingProviderCallID(v))
}

func (v *RoutingProviderCallID) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingProviderCallID
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingProviderCallID(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAuthorCapability string

func CloneRoutingAuthorCapability(v RoutingAuthorCapability) RoutingAuthorCapability {
	return routingClone(v)
}

func (v RoutingAuthorCapability) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAuthorCapability RoutingAuthorCapability

func (v RoutingAuthorCapability) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAuthorCapability(v))
}

func (v *RoutingAuthorCapability) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAuthorCapability
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAuthorCapability(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingBudgetKind string

func CloneRoutingBudgetKind(v RoutingBudgetKind) RoutingBudgetKind { return routingClone(v) }

func (v RoutingBudgetKind) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingBudgetKind RoutingBudgetKind

func (v RoutingBudgetKind) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingBudgetKind(v))
}

func (v *RoutingBudgetKind) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingBudgetKind
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingBudgetKind(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingOwnerScope struct {
	TenantID    string `json:"tenantId" routing:"id=tenant"`
	PrincipalID string `json:"principalId" routing:"id=principal"`
	Region      string `json:"region" routing:"minlen=1,maxlen=64"`
}

func CloneRoutingOwnerScope(v RoutingOwnerScope) RoutingOwnerScope { return routingClone(v) }

func (v RoutingOwnerScope) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingOwnerScope RoutingOwnerScope

func (v RoutingOwnerScope) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingOwnerScope(v))
}

func (v *RoutingOwnerScope) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingOwnerScope
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingOwnerScope(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingOperationAnchor struct {
	Kind                        string                           `json:"kind" routing:"const=author_performance_operation"`
	OwnerScopeHash              string                           `json:"ownerScopeHash" routing:"hash"`
	OperationID                 string                           `json:"operationId" routing:"id=perfop"`
	AdmissionContentHash        string                           `json:"admissionContentHash" routing:"hash"`
	AdmissionRequestFingerprint string                           `json:"admissionRequestFingerprint" routing:"hash"`
	InputSource                 RoutingGenerationSourceReference `json:"inputSource"`
}

func CloneRoutingOperationAnchor(v RoutingOperationAnchor) RoutingOperationAnchor {
	return routingClone(v)
}

func (v RoutingOperationAnchor) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingOperationAnchor RoutingOperationAnchor

func (v RoutingOperationAnchor) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingOperationAnchor(v))
}

func (v *RoutingOperationAnchor) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingOperationAnchor
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingOperationAnchor(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAuthorityWitness struct {
	WorkerID                string `json:"workerId" routing:"id=worker"`
	AssignmentID            string `json:"assignmentId" routing:"id=assignment"`
	WriterID                string `json:"writerId" routing:"id=writer"`
	AssignedServiceLogin    string `json:"assignedServiceLogin" routing:"minlen=1,maxlen=63,key"`
	OperationControlVersion uint64 `json:"operationControlVersion" routing:"min=1"`
	OperationFence          uint64 `json:"operationFence" routing:"min=1"`
	AuthorityGeneration     uint64 `json:"authorityGeneration" routing:"min=1"`
	WriterEvidenceHash      string `json:"writerEvidenceHash" routing:"hash"`
}

func CloneRoutingAuthorityWitness(v RoutingAuthorityWitness) RoutingAuthorityWitness {
	return routingClone(v)
}

func (v RoutingAuthorityWitness) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAuthorityWitness RoutingAuthorityWitness

func (v RoutingAuthorityWitness) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAuthorityWitness(v))
}

func (v *RoutingAuthorityWitness) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAuthorityWitness
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAuthorityWitness(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingDeploymentWitness struct {
	Identity       RoutingHealthIdentity     `json:"identity"`
	Deployment     RoutingProviderDeployment `json:"deployment"`
	AdapterKey     string                    `json:"adapterKey" routing:"minlen=1,maxlen=64,key"`
	AdapterVersion string                    `json:"adapterVersion" routing:"hash"`
}

func CloneRoutingDeploymentWitness(v RoutingDeploymentWitness) RoutingDeploymentWitness {
	return routingClone(v)
}

func (v RoutingDeploymentWitness) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingDeploymentWitness RoutingDeploymentWitness

func (v RoutingDeploymentWitness) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingDeploymentWitness(v))
}

func (v *RoutingDeploymentWitness) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingDeploymentWitness
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingDeploymentWitness(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingRouteModel struct {
	Model      PerformanceModelV1       `json:"model"`
	Deployment RoutingDeploymentWitness `json:"deployment"`
}

func CloneRoutingRouteModel(v RoutingRouteModel) RoutingRouteModel { return routingClone(v) }

func (v RoutingRouteModel) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingRouteModel RoutingRouteModel

func (v RoutingRouteModel) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingRouteModel(v))
}

func (v *RoutingRouteModel) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingRouteModel
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingRouteModel(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingFrozenSelection struct {
	SchemaVersion          string                  `json:"schemaVersion" routing:"const=1"`
	SourcePolicy           RoutingPolicyReference  `json:"sourcePolicy"`
	Capability             RoutingAuthorCapability `json:"capability" routing:"enum=ugc_text|ugc_tags"`
	OfferKey               string                  `json:"offerKey" routing:"minlen=1,maxlen=64,key"`
	ModeKey                *ExperienceModeKey      `json:"modeKey" routing:"null"`
	Route                  PerformanceRouteV1      `json:"route"`
	OrderedModels          []RoutingRouteModel     `json:"orderedModels" routing:"minlen=1,maxlen=3"`
	ConfigurationHash      string                  `json:"configurationHash" routing:"hash"`
	OriginalStartedAt      string                  `json:"originalStartedAt" routing:"time"`
	OriginalDeadlineAt     string                  `json:"originalDeadlineAt" routing:"time"`
	InputHash              string                  `json:"inputHash" routing:"hash"`
	ContextHash            string                  `json:"contextHash" routing:"hash"`
	ContextCanonicalBytes  uint64                  `json:"contextCanonicalBytes" routing:"min=1,max=1048576"`
	ManifestHash           string                  `json:"manifestHash" routing:"hash"`
	GovernedExtraGrantHash *string                 `json:"governedExtraGrantHash" routing:"hash"`
}

func CloneRoutingFrozenSelection(v RoutingFrozenSelection) RoutingFrozenSelection {
	return routingClone(v)
}

func (v RoutingFrozenSelection) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingFrozenSelection RoutingFrozenSelection

func (v RoutingFrozenSelection) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingFrozenSelection(v))
}

func (v *RoutingFrozenSelection) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingFrozenSelection
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingFrozenSelection(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingBudgetSnapshot struct {
	NormalLimit   uint64 `json:"normalLimit" routing:"const=4"`
	ExtraLimit    uint64 `json:"extraLimit" routing:"const=1"`
	NormalUsed    uint64 `json:"normalUsed" routing:"min=0,max=4"`
	ExtraUsed     uint64 `json:"extraUsed" routing:"min=0,max=1"`
	BudgetVersion string `json:"budgetVersion" routing:"hash"`
}

func CloneRoutingBudgetSnapshot(v RoutingBudgetSnapshot) RoutingBudgetSnapshot {
	return routingClone(v)
}

func (v RoutingBudgetSnapshot) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingBudgetSnapshot RoutingBudgetSnapshot

func (v RoutingBudgetSnapshot) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingBudgetSnapshot(v))
}

func (v *RoutingBudgetSnapshot) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingBudgetSnapshot
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingBudgetSnapshot(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAttemptBinding struct {
	SchemaVersion          string                   `json:"schemaVersion" routing:"const=1"`
	Scope                  RoutingOwnerScope        `json:"scope"`
	Anchor                 RoutingOperationAnchor   `json:"anchor"`
	CommandIdempotencyKey  string                   `json:"commandIdempotencyKey" routing:"idem"`
	AttemptID              RoutingAttemptID         `json:"attemptId"`
	LogicalStepID          string                   `json:"logicalStepId" routing:"id=step"`
	AttemptNumber          uint64                   `json:"attemptNumber" routing:"min=1,max=2"`
	AttemptFence           uint64                   `json:"attemptFence" routing:"min=1"`
	DispatchID             RoutingDispatchID        `json:"dispatchId"`
	ProviderCallID         RoutingProviderCallID    `json:"providerCallId"`
	ConsumptionOperationID string                   `json:"consumptionOperationId" routing:"id=operation"`
	ProviderIdempotencyKey string                   `json:"providerIdempotencyKey" routing:"idem"`
	SelectedModelKey       string                   `json:"selectedModelKey" routing:"minlen=1,maxlen=64,key"`
	SelectedDeployment     RoutingDeploymentWitness `json:"selectedDeployment"`
	FrozenSelectionHash    string                   `json:"frozenSelectionHash" routing:"hash"`
	RequestFingerprint     string                   `json:"requestFingerprint" routing:"hash"`
	Authority              RoutingAuthorityWitness  `json:"authority"`
	BudgetKind             RoutingBudgetKind        `json:"budgetKind" routing:"enum=normal|extra"`
	EffectiveDeadlineAt    string                   `json:"effectiveDeadlineAt" routing:"time"`
	RetryNotBeforeAt       string                   `json:"retryNotBeforeAt" routing:"time"`
}

func CloneRoutingAttemptBinding(v RoutingAttemptBinding) RoutingAttemptBinding {
	return routingClone(v)
}

func (v RoutingAttemptBinding) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAttemptBinding RoutingAttemptBinding

func (v RoutingAttemptBinding) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAttemptBinding(v))
}

func (v *RoutingAttemptBinding) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAttemptBinding
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAttemptBinding(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAttemptBody struct {
	Binding            RoutingAttemptBinding `json:"binding"`
	BudgetAfterConsume RoutingBudgetSnapshot `json:"budgetAfterConsume"`
	ProbeLease         *RoutingProbeLease    `json:"probeLease"`
	ConsumedAt         string                `json:"consumedAt" routing:"time"`
}

func CloneRoutingAttemptBody(v RoutingAttemptBody) RoutingAttemptBody { return routingClone(v) }

func (v RoutingAttemptBody) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAttemptBody RoutingAttemptBody

func (v RoutingAttemptBody) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAttemptBody(v))
}

func (v *RoutingAttemptBody) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAttemptBody
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAttemptBody(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAttempt struct {
	Body        RoutingAttemptBody `json:"body"`
	ContentHash string             `json:"contentHash" routing:"hash"`
}

func CloneRoutingAttempt(v RoutingAttempt) RoutingAttempt { return routingClone(v) }

func (v RoutingAttempt) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAttempt RoutingAttempt

func (v RoutingAttempt) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAttempt(v))
}

func (v *RoutingAttempt) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAttempt
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAttempt(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAttemptOriginalQuery struct {
	SchemaVersion         string           `json:"schemaVersion" routing:"const=1"`
	OwnerScopeHash        string           `json:"ownerScopeHash" routing:"hash"`
	OperationID           string           `json:"operationId" routing:"id=perfop"`
	CommandIdempotencyKey string           `json:"commandIdempotencyKey" routing:"idem"`
	AttemptID             RoutingAttemptID `json:"attemptId"`
	RequestFingerprint    string           `json:"requestFingerprint" routing:"hash"`
}

func CloneRoutingAttemptOriginalQuery(v RoutingAttemptOriginalQuery) RoutingAttemptOriginalQuery {
	return routingClone(v)
}

func (v RoutingAttemptOriginalQuery) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAttemptOriginalQuery RoutingAttemptOriginalQuery

func (v RoutingAttemptOriginalQuery) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAttemptOriginalQuery(v))
}

func (v *RoutingAttemptOriginalQuery) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAttemptOriginalQuery
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAttemptOriginalQuery(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAttemptOriginalResult struct {
	Kind     string          `json:"kind" routing:"enum=not_located|located"`
	Original *RoutingAttempt `json:"original,omitempty"`
}

func CloneRoutingAttemptOriginalResult(v RoutingAttemptOriginalResult) RoutingAttemptOriginalResult {
	return routingClone(v)
}

func (v RoutingAttemptOriginalResult) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAttemptOriginalResult RoutingAttemptOriginalResult

func (v RoutingAttemptOriginalResult) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAttemptOriginalResult(v))
}

func (v *RoutingAttemptOriginalResult) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAttemptOriginalResult
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAttemptOriginalResult(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingCoreZeroSendProof struct {
	Kind                string           `json:"kind" routing:"const=core_zero_send_exclusion"`
	ExclusionID         string           `json:"exclusionId" routing:"id=decision"`
	AttemptID           RoutingAttemptID `json:"attemptId"`
	ClosedAttemptFence  uint64           `json:"closedAttemptFence" routing:"min=1"`
	NextAttemptFence    uint64           `json:"nextAttemptFence" routing:"min=1"`
	OperationFence      uint64           `json:"operationFence" routing:"min=1"`
	AuthorityGeneration uint64           `json:"authorityGeneration" routing:"min=1"`
	WriterEvidenceHash  string           `json:"writerEvidenceHash" routing:"hash"`
	ExclusionHash       string           `json:"exclusionHash" routing:"hash"`
	ObservedAt          string           `json:"observedAt" routing:"time"`
}

func CloneRoutingCoreZeroSendProof(v RoutingCoreZeroSendProof) RoutingCoreZeroSendProof {
	return routingClone(v)
}

func (v RoutingCoreZeroSendProof) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingCoreZeroSendProof RoutingCoreZeroSendProof

func (v RoutingCoreZeroSendProof) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingCoreZeroSendProof(v))
}

func (v *RoutingCoreZeroSendProof) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingCoreZeroSendProof
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingCoreZeroSendProof(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingProviderReceiptProof struct {
	Kind                   string `json:"kind" routing:"const=provider_original_receipt"`
	AdapterKey             string `json:"adapterKey" routing:"minlen=1,maxlen=64,key"`
	AdapterVersion         string `json:"adapterVersion" routing:"hash"`
	ProviderProfileKey     string `json:"providerProfileKey" routing:"minlen=1,maxlen=64,key"`
	ProviderProfileVersion uint64 `json:"providerProfileVersion" routing:"min=1"`
	ProviderRequestID      string `json:"providerRequestId" routing:"minlen=1,maxlen=256"`
	ProviderIdempotencyKey string `json:"providerIdempotencyKey" routing:"idem"`
	OriginalRequestHash    string `json:"originalRequestHash" routing:"hash"`
	ResponseHash           string `json:"responseHash" routing:"hash"`
	VerifiedReceiptHash    string `json:"verifiedReceiptHash" routing:"hash"`
	ObservedAt             string `json:"observedAt" routing:"time"`
}

func CloneRoutingProviderReceiptProof(v RoutingProviderReceiptProof) RoutingProviderReceiptProof {
	return routingClone(v)
}

func (v RoutingProviderReceiptProof) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingProviderReceiptProof RoutingProviderReceiptProof

func (v RoutingProviderReceiptProof) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingProviderReceiptProof(v))
}

func (v *RoutingProviderReceiptProof) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingProviderReceiptProof
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingProviderReceiptProof(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingExecutionEvidence struct {
	Kind        string                 `json:"kind"`
	OutputState string                 `json:"outputState"`
	Proof       *RoutingExecutionProof `json:"proof"`
}

func CloneRoutingExecutionEvidence(v RoutingExecutionEvidence) RoutingExecutionEvidence {
	return routingClone(v)
}

func (v RoutingExecutionEvidence) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingExecutionEvidence RoutingExecutionEvidence

func (v RoutingExecutionEvidence) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingExecutionEvidence(v))
}

func (v *RoutingExecutionEvidence) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingExecutionEvidence
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingExecutionEvidence(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingExecutionEvidenceBody struct {
	SchemaVersion      string                   `json:"schemaVersion" routing:"const=1"`
	AttemptID          RoutingAttemptID         `json:"attemptId"`
	AttemptContentHash string                   `json:"attemptContentHash" routing:"hash"`
	ProviderCallID     RoutingProviderCallID    `json:"providerCallId"`
	RequestFingerprint string                   `json:"requestFingerprint" routing:"hash"`
	Evidence           RoutingExecutionEvidence `json:"evidence"`
	RecordedAt         string                   `json:"recordedAt" routing:"time"`
}

func CloneRoutingExecutionEvidenceBody(v RoutingExecutionEvidenceBody) RoutingExecutionEvidenceBody {
	return routingClone(v)
}

func (v RoutingExecutionEvidenceBody) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingExecutionEvidenceBody RoutingExecutionEvidenceBody

func (v RoutingExecutionEvidenceBody) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingExecutionEvidenceBody(v))
}

func (v *RoutingExecutionEvidenceBody) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingExecutionEvidenceBody
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingExecutionEvidenceBody(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingExecutionEvidenceReceipt struct {
	Body        RoutingExecutionEvidenceBody `json:"body"`
	ContentHash string                       `json:"contentHash" routing:"hash"`
}

func CloneRoutingExecutionEvidenceReceipt(v RoutingExecutionEvidenceReceipt) RoutingExecutionEvidenceReceipt {
	return routingClone(v)
}

func (v RoutingExecutionEvidenceReceipt) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingExecutionEvidenceReceipt RoutingExecutionEvidenceReceipt

func (v RoutingExecutionEvidenceReceipt) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingExecutionEvidenceReceipt(v))
}

func (v *RoutingExecutionEvidenceReceipt) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingExecutionEvidenceReceipt
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingExecutionEvidenceReceipt(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingProviderCostObservation struct {
	State               string  `json:"state" routing:"enum=unknown|reconciling|disputed|known"`
	Currency            string  `json:"currency" routing:"minlen=2,maxlen=16,currency"`
	ActualUnits         *string `json:"actualUnits" routing:"units"`
	FinalityReceiptHash *string `json:"finalityReceiptHash" routing:"hash"`
}

func CloneRoutingProviderCostObservation(v RoutingProviderCostObservation) RoutingProviderCostObservation {
	return routingClone(v)
}

func (v RoutingProviderCostObservation) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingProviderCostObservation RoutingProviderCostObservation

func (v RoutingProviderCostObservation) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingProviderCostObservation(v))
}

func (v *RoutingProviderCostObservation) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingProviderCostObservation
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingProviderCostObservation(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAttemptCurrent struct {
	Original              RoutingAttempt                 `json:"original"`
	ExecutionObservation  RoutingExecutionObservation    `json:"executionObservation"`
	Cost                  RoutingProviderCostObservation `json:"cost"`
	RecoveryState         string                         `json:"recoveryState" routing:"enum=awaiting_dispatch_or_evidence|fallback_proof_ready|output_ready|provider_reconciling|closed"`
	LatestHealthEventHash *string                        `json:"latestHealthEventHash" routing:"hash"`
	ProjectedAt           string                         `json:"projectedAt" routing:"time"`
}

func CloneRoutingAttemptCurrent(v RoutingAttemptCurrent) RoutingAttemptCurrent {
	return routingClone(v)
}

func (v RoutingAttemptCurrent) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAttemptCurrent RoutingAttemptCurrent

func (v RoutingAttemptCurrent) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAttemptCurrent(v))
}

func (v *RoutingAttemptCurrent) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAttemptCurrent
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAttemptCurrent(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAdmissionRequest struct {
	SchemaVersion          string                           `json:"schemaVersion" routing:"const=1"`
	Scope                  RoutingOwnerScope                `json:"scope"`
	Anchor                 RoutingOperationAnchor           `json:"anchor"`
	CommandIdempotencyKey  string                           `json:"commandIdempotencyKey" routing:"idem"`
	FrozenSelection        RoutingFrozenSelection           `json:"frozenSelection"`
	ExpectedAuthority      RoutingAuthorityWitness          `json:"expectedAuthority"`
	LogicalStepID          string                           `json:"logicalStepId" routing:"id=step"`
	AttemptID              RoutingAttemptID                 `json:"attemptId"`
	DispatchID             RoutingDispatchID                `json:"dispatchId"`
	ProviderCallID         RoutingProviderCallID            `json:"providerCallId"`
	ConsumptionOperationID string                           `json:"consumptionOperationId" routing:"id=operation"`
	ProviderIdempotencyKey string                           `json:"providerIdempotencyKey" routing:"idem"`
	BudgetKind             RoutingBudgetKind                `json:"budgetKind" routing:"enum=normal|extra"`
	HealthLocks            RoutingHealthLockSet             `json:"healthLocks"`
	PriorAttempt           *RoutingAttempt                  `json:"priorAttempt"`
	PriorExecutionEvidence *RoutingExecutionEvidenceReceipt `json:"priorExecutionEvidence"`
}

func CloneRoutingAdmissionRequest(v RoutingAdmissionRequest) RoutingAdmissionRequest {
	return routingClone(v)
}

func (v RoutingAdmissionRequest) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAdmissionRequest RoutingAdmissionRequest

func (v RoutingAdmissionRequest) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAdmissionRequest(v))
}

func (v *RoutingAdmissionRequest) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAdmissionRequest
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAdmissionRequest(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingProblem struct {
	Code      string   `json:"code" routing:"enum=routing_invalid|routing_original_conflict|routing_not_configured|routing_health_busy|routing_budget_exhausted|routing_deadline_elapsed|routing_fallback_unsafe|routing_probe_resolution_pending|routing_evidence_conflict|routing_source_erased|routing_authority_lost"`
	Retryable bool     `json:"retryable" routing:"const=false"`
	Details   struct{} `json:"details"`
}

func CloneRoutingProblem(v RoutingProblem) RoutingProblem { return routingClone(v) }

func (v RoutingProblem) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingProblem RoutingProblem

func (v RoutingProblem) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingProblem(v))
}

func (v *RoutingProblem) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingProblem
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingProblem(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingAdmissionResult struct {
	Knowledge     string                       `json:"knowledge" routing:"enum=committed|known_not_committed|unknown"`
	Kind          string                       `json:"kind" routing:"enum=located|rejected|reconciling"`
	Original      *RoutingAttempt              `json:"original,omitempty"`
	Problem       *RoutingProblem              `json:"problem,omitempty"`
	OriginalQuery *RoutingAttemptOriginalQuery `json:"originalQuery,omitempty"`
	Code          string                       `json:"code,omitempty" routing:"const=DREAMECHO_OPERATION_UNKNOWN_OUTCOME"`
}

func CloneRoutingAdmissionResult(v RoutingAdmissionResult) RoutingAdmissionResult {
	return routingClone(v)
}

func (v RoutingAdmissionResult) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingAdmissionResult RoutingAdmissionResult

func (v RoutingAdmissionResult) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingAdmissionResult(v))
}

func (v *RoutingAdmissionResult) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingAdmissionResult
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingAdmissionResult(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingReadinessFact struct {
	Available         bool                      `json:"available"`
	Reason            string                    `json:"reason,omitempty" routing:"enum=registry_not_installed|deployment_not_registered|adapter_not_configured|health_not_installed|health_unavailable|attempt_protocol_unavailable|cost_liability_unavailable|writer_unavailable"`
	EvaluatedAt       string                    `json:"evaluatedAt" routing:"time"`
	Deployment        *RoutingDeploymentWitness `json:"deployment,omitempty"`
	HealthRevision    uint64                    `json:"healthRevision,omitempty" routing:"min=1"`
	CircuitGeneration uint64                    `json:"circuitGeneration,omitempty" routing:"min=1"`
	ConfigurationHash string                    `json:"configurationHash,omitempty" routing:"hash"`
	ValidUntil        string                    `json:"validUntil,omitempty" routing:"time"`
}

func CloneRoutingReadinessFact(v RoutingReadinessFact) RoutingReadinessFact { return routingClone(v) }

func (v RoutingReadinessFact) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingReadinessFact RoutingReadinessFact

func (v RoutingReadinessFact) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingReadinessFact(v))
}

func (v *RoutingReadinessFact) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingReadinessFact
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingReadinessFact(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingDeploymentReference struct {
	DeploymentID      RoutingDeploymentID `json:"deploymentId"`
	Revision          uint64              `json:"revision" routing:"min=1"`
	ConfigurationHash string              `json:"configurationHash" routing:"hash"`
}

func CloneRoutingDeploymentReference(v RoutingDeploymentReference) RoutingDeploymentReference {
	return routingClone(v)
}

func (v RoutingDeploymentReference) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingDeploymentReference RoutingDeploymentReference

func (v RoutingDeploymentReference) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingDeploymentReference(v))
}

func (v *RoutingDeploymentReference) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingDeploymentReference
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingDeploymentReference(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type RoutingProviderDeployment struct {
	Reference                       RoutingDeploymentReference `json:"reference"`
	TenantID                        string                     `json:"tenantId" routing:"id=tenant"`
	Region                          string                     `json:"region" routing:"minlen=1,maxlen=64"`
	PhysicalBindingHash             string                     `json:"physicalBindingHash" routing:"hash"`
	EndpointBindingHash             string                     `json:"endpointBindingHash" routing:"hash"`
	AuthorizationVersion            uint64                     `json:"authorizationVersion" routing:"min=1"`
	IsCurrent                       bool                       `json:"isCurrent"`
	Active                          bool                       `json:"active"`
	DeploymentKind                  string                     `json:"deploymentKind" routing:"enum=provider|protocol_fixture"`
	Capabilities                    []RoutingAuthorCapability  `json:"capabilities" routing:"minlen=1,maxlen=2"`
	ExecutionLogin                  string                     `json:"executionLogin" routing:"minlen=1,maxlen=63,key"`
	RuntimeServiceKey               string                     `json:"runtimeServiceKey" routing:"minlen=1,maxlen=64,key"`
	RuntimeDeploymentKey            string                     `json:"runtimeDeploymentKey" routing:"minlen=1,maxlen=64,key"`
	RuntimeDeploymentRevision       uint64                     `json:"runtimeDeploymentRevision" routing:"min=1"`
	RuntimeAuthenticationKey        string                     `json:"runtimeAuthenticationKey" routing:"minlen=1,maxlen=64,key"`
	RuntimeAuthenticationKeyVersion uint64                     `json:"runtimeAuthenticationKeyVersion" routing:"min=1"`
	WorkerID                        string                     `json:"workerId" routing:"id=worker"`
	WriterID                        string                     `json:"writerId" routing:"id=writer"`
	AuthorityIdentityHash           string                     `json:"authorityIdentityHash" routing:"hash"`
	ProviderProfileKey              string                     `json:"providerProfileKey" routing:"minlen=1,maxlen=64,key"`
	ProviderProfileVersion          uint64                     `json:"providerProfileVersion" routing:"min=1"`
	ProviderModelKey                string                     `json:"providerModelKey" routing:"minlen=1,maxlen=256"`
	CredentialReferenceKey          string                     `json:"credentialReferenceKey" routing:"minlen=1,maxlen=64,key"`
	CredentialReferenceGeneration   uint64                     `json:"credentialReferenceGeneration" routing:"min=1"`
	RuntimeProtocolKey              string                     `json:"runtimeProtocolKey" routing:"minlen=1,maxlen=64,key"`
	RuntimeProtocolVersion          uint64                     `json:"runtimeProtocolVersion" routing:"min=1"`
	MaxInFlight                     uint64                     `json:"maxInFlight" routing:"min=1,max=1024"`
	AuditOperationID                string                     `json:"auditOperationId" routing:"id=operation"`
	AuditHash                       string                     `json:"auditHash" routing:"hash"`
}

func CloneRoutingProviderDeployment(v RoutingProviderDeployment) RoutingProviderDeployment {
	return routingClone(v)
}

func (v RoutingProviderDeployment) Validate() error { return validateRoutingRepresentation(v) }

type routingPlainRoutingProviderDeployment RoutingProviderDeployment

func (v RoutingProviderDeployment) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainRoutingProviderDeployment(v))
}

func (v *RoutingProviderDeployment) UnmarshalJSON(raw []byte) error {
	var p routingPlainRoutingProviderDeployment
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := RoutingProviderDeployment(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

// References are Operations-owned projections, not imports of another module.
type RoutingPolicyReference struct {
	PolicyID    string `json:"policyId" routing:"id=policy"`
	Revision    uint64 `json:"revision" routing:"min=1"`
	ContentHash string `json:"contentHash" routing:"hash"`
}
type RoutingGenerationSourceReference struct {
	OwnerScopeHash string `json:"ownerScopeHash" routing:"hash"`
	SourceID       string `json:"sourceId" routing:"id=gensource"`
	SourceRevision uint64 `json:"sourceRevision" routing:"min=1"`
	ContentHash    string `json:"contentHash" routing:"hash"`
}
type RoutingExecutionProof struct {
	CoreZeroSend    *RoutingCoreZeroSendProof    `json:"-"`
	ProviderReceipt *RoutingProviderReceiptProof `json:"-"`
}

func (v RoutingExecutionProof) MarshalJSON() ([]byte, error) {
	if (v.CoreZeroSend == nil) == (v.ProviderReceipt == nil) {
		return nil, ErrRoutingInvalid
	}
	if v.CoreZeroSend != nil {
		return json.Marshal(v.CoreZeroSend)
	}
	return json.Marshal(v.ProviderReceipt)
}
func (v *RoutingExecutionProof) UnmarshalJSON(raw []byte) error {
	tree, e := routingTree(raw)
	if e != nil {
		return e
	}
	m, ok := tree.(map[string]any)
	if !ok {
		return ErrRoutingInvalid
	}
	var next RoutingExecutionProof
	switch m["kind"] {
	case "core_zero_send_exclusion":
		next.CoreZeroSend = new(RoutingCoreZeroSendProof)
		e = json.Unmarshal(raw, next.CoreZeroSend)
	case "provider_original_receipt":
		next.ProviderReceipt = new(RoutingProviderReceiptProof)
		e = json.Unmarshal(raw, next.ProviderReceipt)
	default:
		return ErrRoutingInvalid
	}
	if e == nil {
		*v = next
	}
	return e
}

type RoutingExecutionObservation struct {
	Kind           string                           `json:"kind"`
	LatestEvidence *RoutingExecutionEvidenceReceipt `json:"latestEvidence"`
}
type routingPlainObservation RoutingExecutionObservation

func (v RoutingExecutionObservation) MarshalJSON() ([]byte, error) {
	if e := validateRoutingRepresentation(v); e != nil {
		return nil, e
	}
	return json.Marshal(routingPlainObservation(v))
}
func (v *RoutingExecutionObservation) UnmarshalJSON(raw []byte) error {
	var next routingPlainObservation
	if e := routingDecode(raw, &next); e != nil {
		return e
	}
	if e := validateRoutingRepresentation(RoutingExecutionObservation(next)); e != nil {
		return e
	}
	*v = RoutingExecutionObservation(next)
	return nil
}

// Internal metadata copies do not confer locks, verified evidence or permits.
type RoutingOriginalAuthority struct {
	Scope     RoutingOwnerScope
	Anchor    RoutingOperationAnchor
	Authority RoutingAuthorityWitness
}
type RoutingAdmissionAuthority struct {
	RoutingOriginalAuthority
	Request RoutingAdmissionRequest
}
type LockedRoutingOperation struct {
	Original  RoutingAttemptOriginalResult
	Anchor    RoutingOperationAnchor
	Authority RoutingAuthorityWitness
	Budget    RoutingBudgetSnapshot
}
type LockedRoutingCandidate struct {
	Deployment         RoutingDeploymentWitness
	Health             RoutingHealthRecord
	UnresolvedInFlight uint64
}
type LockedRoutingCandidates struct {
	Candidates []LockedRoutingCandidate
	ClockAt    time.Time
}
type PreparedRoutingAttempt struct {
	Authority            RoutingAdmissionAuthority
	CanonicalRequestJSON []byte
}
type StoredRoutingAttempt struct {
	Original                 RoutingAttempt
	CanonicalOriginalJSON    []byte
	CreatedInThisTransaction bool
}
type PreparedRoutingEvidence struct {
	Authority       RoutingOriginalAuthority
	AttemptID       RoutingAttemptID
	EvidenceID      string
	ObservationKind string
	OutputState     string
}
type PreparedRoutingHealthEvent struct {
	Authority            RoutingOriginalAuthority
	EvidenceID           string
	ExpectedEvidenceHash string
	EventID              string
	Classification       string
}

// These internal values describe expected metadata, never installed authority.
type RoutingDeploymentLookup struct {
	Identity       RoutingHealthIdentity
	Reference      RoutingDeploymentReference
	AdapterKey     string
	AdapterVersion string
}

type RoutingFixtureAdapterDescriptor struct {
	AdapterKey     string
	AdapterVersion string
}

func CloneRoutingOriginalAuthority(v RoutingOriginalAuthority) RoutingOriginalAuthority {
	return routingClone(v)
}

func CloneRoutingAdmissionAuthority(v RoutingAdmissionAuthority) RoutingAdmissionAuthority {
	return routingClone(v)
}

func CloneLockedRoutingOperation(v LockedRoutingOperation) LockedRoutingOperation {
	return routingClone(v)
}

func CloneLockedRoutingCandidate(v LockedRoutingCandidate) LockedRoutingCandidate {
	return routingClone(v)
}

func CloneLockedRoutingCandidates(v LockedRoutingCandidates) LockedRoutingCandidates {
	return routingClone(v)
}

func ClonePreparedRoutingAttempt(v PreparedRoutingAttempt) PreparedRoutingAttempt {
	return routingClone(v)
}

func CloneStoredRoutingAttempt(v StoredRoutingAttempt) StoredRoutingAttempt { return routingClone(v) }

func ClonePreparedRoutingEvidence(v PreparedRoutingEvidence) PreparedRoutingEvidence {
	return routingClone(v)
}

func ClonePreparedRoutingHealthEvent(v PreparedRoutingHealthEvent) PreparedRoutingHealthEvent {
	return routingClone(v)
}

func CloneRoutingExecutionProof(v RoutingExecutionProof) RoutingExecutionProof {
	return routingClone(v)
}

func CloneRoutingExecutionObservation(v RoutingExecutionObservation) RoutingExecutionObservation {
	return routingClone(v)
}

var (
	ErrRoutingInvalid                = errors.New("routing_invalid")
	ErrRoutingOriginalConflict       = errors.New("routing_original_conflict")
	ErrRoutingNotConfigured          = errors.New("routing_not_configured")
	ErrRoutingHealthBusy             = errors.New("routing_health_busy")
	ErrRoutingBudgetExhausted        = errors.New("routing_budget_exhausted")
	ErrRoutingDeadlineElapsed        = errors.New("routing_deadline_elapsed")
	ErrRoutingFallbackUnsafe         = errors.New("routing_fallback_unsafe")
	ErrRoutingProbeResolutionPending = errors.New("routing_probe_resolution_pending")
	ErrRoutingEvidenceConflict       = errors.New("routing_evidence_conflict")
	ErrRoutingSourceErased           = errors.New("routing_source_erased")
	ErrRoutingAuthorityLost          = errors.New("routing_authority_lost")
)

const (
	RoutingUGCText           RoutingAuthorCapability = "ugc_text"
	RoutingUGCTags           RoutingAuthorCapability = "ugc_tags"
	RoutingBudgetNormal      RoutingBudgetKind       = "normal"
	RoutingBudgetExtra       RoutingBudgetKind       = "extra"
	MaxRoutingAdmissionBytes                         = 294912
	MaxRoutingEvidenceBytes                          = 16384
	MaxRoutingOriginalBytes                          = 32768
	MaxRoutingCounter        uint64                  = 9007199254740991
)
