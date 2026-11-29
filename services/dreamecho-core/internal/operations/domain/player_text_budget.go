package domain

import (
	"encoding/json"
	"regexp"
)

var playerTextCurrencyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{2,7}$`)
var playerTextProviderPattern = regexp.MustCompile(`^http-text:[0-9a-f]{64}$`)

// These internal DTOs carry a frozen plan, not execution or funding authority.
// Actual raw canonical validation and the original/worker/physical SQL join are
// separate mandatory boundaries. No World Runtime or customer quote is changed.
type PlayerTextBudgetScope struct {
	TenantID    string `json:"tenantId" routing:"id=tenant"`
	PrincipalID string `json:"principalId" routing:"id=principal"`
	Region      string `json:"region" routing:"minlen=1,maxlen=64"`
	InstanceID  string `json:"instanceId" routing:"id=instance"`
	BranchID    string `json:"branchId" routing:"id=branch"`
}
type PlayerTextActorCallPlan struct {
	ActorCharacterID        string `json:"actorCharacterId" routing:"id=character"`
	StepID                  string `json:"stepId" routing:"id=step"`
	DispatchID              string `json:"dispatchId" routing:"id=dispatch"`
	ProviderCallID          string `json:"providerCallId" routing:"id=providercall"`
	ConsumptionOperationID  string `json:"consumptionOperationId" routing:"id=operation"`
	CallAttempt             uint64 `json:"callAttempt" routing:"min=1,max=1"`
	MaxOutputTokens         uint64 `json:"maxOutputTokens" routing:"min=1,max=32768"`
	SupplierUpperBoundMinor uint64 `json:"supplierUpperBoundMinor" routing:"min=1"`
}
type PlayerTextTurnBudgetBody struct {
	SchemaVersion                string                    `json:"schemaVersion" routing:"enum=1"`
	Kind                         string                    `json:"kind" routing:"enum=dreamecho.player_text.turn_budget.v1"`
	Scope                        PlayerTextBudgetScope     `json:"scope"`
	TurnID                       string                    `json:"turnId" routing:"id=turn"`
	RunID                        string                    `json:"runId" routing:"id=run"`
	CommitKey                    string                    `json:"commitKey" routing:"id=commit"`
	RequestFingerprint           string                    `json:"requestFingerprint" routing:"hash"`
	QuoteID                      string                    `json:"quoteId" routing:"id=perfquote"`
	TaskHash                     string                    `json:"taskHash" routing:"hash"`
	AcceptedRouteHash            string                    `json:"acceptedRouteHash" routing:"hash"`
	InputSourceID                string                    `json:"inputSourceId" routing:"id=source"`
	InputHash                    string                    `json:"inputHash" routing:"hash"`
	ExecutionFence               uint64                    `json:"executionFence" routing:"min=1"`
	AuthorityGeneration          uint64                    `json:"authorityGeneration" routing:"min=1"`
	AcceptedAt                   string                    `json:"acceptedAt" routing:"timestamp"`
	DeadlineAt                   string                    `json:"deadlineAt" routing:"timestamp"`
	NormalCallLimit              uint64                    `json:"normalCallLimit" routing:"min=1,max=3"`
	TotalMaxOutputTokens         uint64                    `json:"totalMaxOutputTokens" routing:"min=1,max=98304"`
	SupplierCurrency             string                    `json:"supplierCurrency" routing:"minlen=3,maxlen=8"`
	TotalSupplierUpperBoundMinor uint64                    `json:"totalSupplierUpperBoundMinor" routing:"min=1"`
	Actors                       []PlayerTextActorCallPlan `json:"actors" routing:"minlen=1,maxlen=3"`
}
type PlayerTextTurnBudget struct {
	Body        PlayerTextTurnBudgetBody `json:"body"`
	ContentHash string                   `json:"contentHash" routing:"hash"`
}
type PlayerTextWorldAuthorization struct {
	AuthorizationID   string `json:"authorizationId" routing:"id=worldtextauth"`
	Revision          uint64 `json:"revision" routing:"min=1"`
	ConfigurationHash string `json:"configurationHash" routing:"hash"`
}
type PlayerTextJobBinding struct {
	JobID               string `json:"jobId" routing:"id=job"`
	ClaimID             string `json:"claimId" routing:"id=claim"`
	WorkerID            string `json:"workerId" routing:"id=worker"`
	LeaseGeneration     uint64 `json:"leaseGeneration" routing:"min=1"`
	LeaseServiceVersion uint64 `json:"leaseServiceVersion" routing:"min=1"`
}
type PlayerTextDispatchBinding struct {
	SchemaVersion       string                       `json:"schemaVersion" routing:"enum=1"`
	Budget              PlayerTextTurnBudget         `json:"budget"`
	ActorCharacterID    string                       `json:"actorCharacterId" routing:"id=character"`
	RuntimeRequestHash  string                       `json:"runtimeRequestHash" routing:"hash"`
	FactoryRouteHash    string                       `json:"factoryRouteHash" routing:"hash"`
	PhysicalBindingHash string                       `json:"physicalBindingHash" routing:"hash"`
	ProviderIdentity    string                       `json:"providerIdentity" routing:"minlen=74,maxlen=74"`
	WorldAuthorization  PlayerTextWorldAuthorization `json:"worldAuthorization"`
	Job                 PlayerTextJobBinding         `json:"job"`
	AuthorizedAt        string                       `json:"authorizedAt" routing:"timestamp"`
	ExpiresAt           string                       `json:"expiresAt" routing:"timestamp"`
}

func ClonePlayerTextTurnBudget(v PlayerTextTurnBudget) PlayerTextTurnBudget {
	v.Body.Actors = append([]PlayerTextActorCallPlan(nil), v.Body.Actors...)
	return v
}
func ClonePlayerTextDispatchBinding(v PlayerTextDispatchBinding) PlayerTextDispatchBinding {
	v.Budget = ClonePlayerTextTurnBudget(v.Budget)
	return v
}

// Reuse the existing private closed-DTO reader; no public reflection SDK is added.
// Semantic totals and canonical hash bindings are checked by the specific codec.
type playerTextActorCallPlain PlayerTextActorCallPlan

func (v PlayerTextActorCallPlan) Validate() error { return validateRoutingRepresentation(v) }
func (v PlayerTextActorCallPlan) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(playerTextActorCallPlain(v))
}
func (v *PlayerTextActorCallPlan) UnmarshalJSON(raw []byte) error {
	var p playerTextActorCallPlain
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := PlayerTextActorCallPlan(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type playerTextBudgetBodyPlain PlayerTextTurnBudgetBody

func (v PlayerTextTurnBudgetBody) Validate() error {
	if !playerTextCurrencyPattern.MatchString(v.SupplierCurrency) {
		return ErrRoutingInvalid
	}
	return validateRoutingRepresentation(v)
}
func (v PlayerTextTurnBudgetBody) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(playerTextBudgetBodyPlain(v))
}
func (v *PlayerTextTurnBudgetBody) UnmarshalJSON(raw []byte) error {
	var p playerTextBudgetBodyPlain
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := PlayerTextTurnBudgetBody(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type playerTextBudgetPlain PlayerTextTurnBudget

func (v PlayerTextTurnBudget) Validate() error {
	if e := v.Body.Validate(); e != nil {
		return e
	}
	return validateRoutingRepresentation(v)
}
func (v PlayerTextTurnBudget) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(playerTextBudgetPlain(v))
}
func (v *PlayerTextTurnBudget) UnmarshalJSON(raw []byte) error {
	var p playerTextBudgetPlain
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := PlayerTextTurnBudget(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}

type playerTextDispatchPlain PlayerTextDispatchBinding

func (v PlayerTextDispatchBinding) Validate() error {
	if !playerTextProviderPattern.MatchString(v.ProviderIdentity) {
		return ErrRoutingInvalid
	}
	if e := v.Budget.Validate(); e != nil {
		return e
	}
	return validateRoutingRepresentation(v)
}
func (v PlayerTextDispatchBinding) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(playerTextDispatchPlain(v))
}
func (v *PlayerTextDispatchBinding) UnmarshalJSON(raw []byte) error {
	var p playerTextDispatchPlain
	if e := routingDecode(raw, &p); e != nil {
		return e
	}
	next := PlayerTextDispatchBinding(p)
	if e := next.Validate(); e != nil {
		return e
	}
	*v = next
	return nil
}
