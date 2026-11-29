package domain

import (
	"reflect"
	"sort"
	"time"
)

// Rule inputs and outputs are detached metadata proposals. They neither verify
// RFC8785 hashes/evidence provenance nor grant locks, funds or dispatch rights.
type RoutingDecisionInput struct {
	Request                   RoutingAdmissionRequest
	Candidates                LockedRoutingCandidates
	Budget                    RoutingBudgetSnapshot
	AcceptedConfigurationHash string
}
type RoutingDecision struct {
	Selected            RoutingRouteModel
	AttemptNumber       uint64
	BudgetKind          RoutingBudgetKind
	NormalUsedAfter     uint64
	ExtraUsedAfter      uint64
	EffectiveDeadlineAt string
	RetryNotBeforeAt    string
	ProbeRequired       bool
}
type RoutingHealthProjectionInput struct {
	Previous        RoutingHealthRecord
	Event           RoutingHealthEvent
	EvidenceReceipt RoutingExecutionEvidenceReceipt
	FrozenSelection RoutingFrozenSelection
	RouteHash       string
}
type RoutingHealthProjection struct {
	Disposition string
	Record      *RoutingHealthRecord
	Transition  *RoutingHealthTransitionDraft
}

// A transition is deliberately not a canonical HealthRecord. A newly opened
// incident has no digest until the application hashes the exact descriptor.
type RoutingHealthTransitionDraft struct {
	Identity          RoutingHealthIdentity
	Revision          uint64
	CircuitGeneration uint64
	EvaluatedAt       string
	FailureSamples    []RoutingFailureSample
	State             string
	ExistingIncident  *RoutingOpenIncident
	NewIncident       *RoutingOpenIncidentDraft
	Probe             *RoutingProbeLease
}
type RoutingOpenIncidentDraft struct {
	CircuitGeneration    uint64
	OpenedAt             string
	CooldownUntil        string
	TriggeringRouteKey   string
	TriggeringRouteHash  string
	TriggeringPolicyRef  RoutingPolicyReference
	FailureThreshold     uint64
	FailureWindowSeconds uint64
	CooldownSeconds      uint64
	SourceGeneration     uint64
	TriggerSamples       []RoutingFailureSample
	TriggerDescriptor    RoutingIncidentTriggerDraft
}
type RoutingIncidentTriggerDraft struct {
	Kind                string                 `json:"kind"`
	SourceGeneration    uint64                 `json:"sourceGeneration"`
	TriggeringRouteHash string                 `json:"triggeringRouteHash"`
	TriggerSamples      []RoutingFailureSample `json:"triggerSamples"`
}

func routingRulesHashValid(value string) bool {
	if len(value) != 71 || value[:7] != "sha256:" {
		return false
	}
	for _, char := range value[7:] {
		if !(char >= '0' && char <= '9') && !(char >= 'a' && char <= 'f') {
			return false
		}
	}
	return true
}

func routingRulesFormat(at time.Time) (string, error) {
	value := at.UTC().Format(time.RFC3339Nano)
	parsed, err := ParseRoutingTimestamp(value)
	if err != nil || !parsed.Equal(at) {
		return "", ErrRoutingInvalid
	}
	return value, nil
}

func routingRulesDeadline(selection RoutingFrozenSelection) (time.Time, time.Time, error) {
	started, err := ParseRoutingTimestamp(selection.OriginalStartedAt)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	deadline, err := ParseRoutingTimestamp(selection.OriginalDeadlineAt)
	if err != nil || !deadline.After(started) {
		return time.Time{}, time.Time{}, ErrRoutingInvalid
	}
	limit := started.Add(time.Duration(selection.Route.OperationDeadlineMs) * time.Millisecond)
	if limit.Before(deadline) {
		deadline = limit
	}
	if _, err = routingRulesFormat(deadline); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return started, deadline, nil
}

// ValidateRoutingFrozenSelection checks the entire detached model set, not
// merely the candidate that would be chosen first. Reconstructible hashes and
// accepted-configuration provenance still require the application/SQL boundary.
func ValidateRoutingFrozenSelection(selection RoutingFrozenSelection) error {
	if selection.Validate() != nil || !validPerformanceRoute(selection.Route) ||
		selection.Route.Capability != PerformanceCapabilityKey(selection.Capability) ||
		len(selection.OrderedModels) != 1+len(selection.Route.BackupModelKeys) {
		return ErrRoutingInvalid
	}
	if _, _, err := routingRulesDeadline(selection); err != nil {
		return err
	}
	modelKeys, deploymentIDs, physical := map[string]bool{}, map[RoutingDeploymentID]bool{}, map[string]bool{}
	var first RoutingHealthIdentity
	for index, candidate := range selection.OrderedModels {
		model, witness := candidate.Model, candidate.Deployment
		registry, identity := witness.Deployment, witness.Identity
		expectedKey := selection.Route.PrimaryModelKey
		if index > 0 {
			expectedKey = selection.Route.BackupModelKeys[index-1]
		}
		if index == 0 {
			first = identity
		}
		if model.Key != expectedKey || modelKeys[model.Key] || deploymentIDs[identity.DeploymentID] || physical[registry.PhysicalBindingHash] ||
			model.Capability != PerformanceCapabilityKey(selection.Capability) || !validPerformanceLabel(model.Label) ||
			identity.Capability != selection.Capability || identity.TenantID != first.TenantID || identity.Region != first.Region ||
			identity.TenantID != registry.TenantID || identity.Region != registry.Region || identity.DeploymentID != registry.Reference.DeploymentID ||
			model.ProviderProfileKey != registry.ProviderProfileKey || model.ProviderModelKey != registry.ProviderModelKey ||
			!routingRulesHasCapability(registry.Capabilities, selection.Capability) {
			return ErrRoutingInvalid
		}
		if index > 0 && model.ProviderCostCurrency != selection.OrderedModels[0].Model.ProviderCostCurrency {
			return ErrRoutingInvalid
		}
		modelKeys[model.Key], deploymentIDs[identity.DeploymentID], physical[registry.PhysicalBindingHash] = true, true, true
	}
	return nil
}

func routingRulesHasCapability(values []RoutingAuthorCapability, wanted RoutingAuthorCapability) bool {
	seen := map[RoutingAuthorCapability]bool{}
	found := false
	for _, value := range values {
		if seen[value] {
			return false
		}
		seen[value] = true
		found = found || value == wanted
	}
	return found
}

func routingRulesHealthValid(record RoutingHealthRecord) error {
	if record.Validate() != nil {
		return ErrRoutingInvalid
	}
	evaluated, err := ParseRoutingTimestamp(record.EvaluatedAt)
	if err != nil {
		return err
	}
	calls, evidence, events := map[RoutingProviderCallID]bool{}, map[string]bool{}, map[string]bool{}
	var previous time.Time
	previousID := ""
	for _, sample := range record.FailureSamples {
		at, e := ParseRoutingTimestamp(sample.FirstVerifiedAt)
		if e != nil || at.After(evaluated) || sample.CircuitGeneration != record.CircuitGeneration || calls[sample.ProviderCallID] || evidence[sample.EvidenceID] || events[sample.EventID] ||
			(!previous.IsZero() && (at.Before(previous) || at.Equal(previous) && sample.EventID <= previousID)) {
			return ErrRoutingInvalid
		}
		calls[sample.ProviderCallID], evidence[sample.EvidenceID], events[sample.EventID] = true, true, true
		previous, previousID = at, sample.EventID
	}
	if record.Incident != nil {
		incident := record.Incident
		if incident.CircuitGeneration != record.CircuitGeneration || incident.SourceGeneration >= MaxRoutingCounter || incident.SourceGeneration+1 != record.CircuitGeneration {
			return ErrRoutingInvalid
		}
		opened, e := ParseRoutingTimestamp(incident.OpenedAt)
		if e != nil || opened.After(evaluated) {
			return ErrRoutingInvalid
		}
		seen := map[RoutingProviderCallID]bool{}
		seenEvidence, seenEvents := map[string]bool{}, map[string]bool{}
		var last time.Time
		lastID := ""
		for _, sample := range incident.TriggerSamples {
			at, e := ParseRoutingTimestamp(sample.FirstVerifiedAt)
			if e != nil || at.After(opened) || sample.CircuitGeneration != incident.SourceGeneration || seen[sample.ProviderCallID] || seenEvidence[sample.EvidenceID] || seenEvents[sample.EventID] ||
				(!last.IsZero() && (at.Before(last) || at.Equal(last) && sample.EventID <= lastID)) {
				return ErrRoutingInvalid
			}
			seen[sample.ProviderCallID] = true
			seenEvidence[sample.EvidenceID], seenEvents[sample.EventID] = true, true
			last, lastID = at, sample.EventID
		}
	}
	if record.Probe != nil {
		probe := record.Probe
		claimed, e := ParseRoutingTimestamp(probe.ClaimedAt)
		if e != nil {
			return e
		}
		until, e := ParseRoutingTimestamp(probe.LeaseUntil)
		if e != nil || !until.After(claimed) || probe.HealthIdentity != record.Identity || probe.CircuitGeneration != record.CircuitGeneration || probe.ProbeFence > record.Revision {
			return ErrRoutingInvalid
		}
	}
	return nil
}

func ValidateRoutingCandidateSet(selection RoutingFrozenSelection, locks RoutingHealthLockSet, actual LockedRoutingCandidates) error {
	if err := ValidateRoutingFrozenSelection(selection); err != nil {
		return err
	}
	if locks.Validate() != nil || len(locks) != len(selection.OrderedModels) || len(actual.Candidates) != len(locks) || actual.ClockAt.IsZero() {
		return ErrRoutingInvalid
	}
	declared := map[RoutingHealthIdentity]RoutingDeploymentWitness{}
	for _, candidate := range selection.OrderedModels {
		declared[candidate.Deployment.Identity] = candidate.Deployment
	}
	lockByID := map[RoutingHealthIdentity]RoutingHealthLock{}
	for index, lock := range locks {
		if _, ok := declared[lock.Identity]; !ok {
			return ErrRoutingInvalid
		}
		// All candidates already have the same tenant/region/capability and an
		// ASCII opaque deployment ID. Its byte order is therefore the exact JCS
		// identity order, without introducing a Domain JSON canonicalizer.
		if index > 0 && lock.Identity.DeploymentID <= locks[index-1].Identity.DeploymentID {
			return ErrRoutingInvalid
		}
		lockByID[lock.Identity] = lock
	}
	seen := map[RoutingHealthIdentity]bool{}
	for _, candidate := range actual.Candidates {
		identity := candidate.Deployment.Identity
		expected, ok := declared[identity]
		if !ok || seen[identity] || !reflect.DeepEqual(candidate.Deployment, expected) || candidate.Health.Identity != identity || candidate.UnresolvedInFlight > MaxRoutingCounter {
			return ErrRoutingInvalid
		}
		if err := routingRulesHealthValid(candidate.Health); err != nil {
			return err
		}
		evaluated, _ := ParseRoutingTimestamp(candidate.Health.EvaluatedAt)
		if evaluated.After(actual.ClockAt) {
			return ErrRoutingInvalid
		}
		registry := candidate.Deployment.Deployment
		if !registry.Active || !registry.IsCurrent {
			return ErrRoutingNotConfigured
		}
		lock := lockByID[identity]
		if lock.ExpectedRevision != candidate.Health.Revision || lock.ExpectedCircuitGeneration != candidate.Health.CircuitGeneration {
			return ErrRoutingHealthBusy
		}
		seen[identity] = true
	}
	return nil
}

func routingRulesBudget(budget RoutingBudgetSnapshot, kind RoutingBudgetKind) error {
	if budget.Validate() != nil {
		return ErrRoutingBudgetExhausted
	}
	if kind == RoutingBudgetExtra {
		return ErrRoutingNotConfigured
	} // no installed independent extra-grant verifier
	if kind != RoutingBudgetNormal {
		return ErrRoutingInvalid
	}
	if budget.NormalUsed >= 4 || budget.NormalUsed+budget.ExtraUsed >= 2 {
		return ErrRoutingBudgetExhausted
	}
	return nil
}

func routingRulesReceiptBound(prior RoutingAttempt, receipt RoutingExecutionEvidenceReceipt) error {
	if prior.Validate() != nil || receipt.Validate() != nil {
		return ErrRoutingFallbackUnsafe
	}
	binding, body := prior.Body.Binding, receipt.Body
	if body.AttemptID != binding.AttemptID || body.AttemptContentHash != prior.ContentHash || body.ProviderCallID != binding.ProviderCallID || body.RequestFingerprint != binding.RequestFingerprint {
		return ErrRoutingFallbackUnsafe
	}
	proof := body.Evidence.Proof
	if proof == nil {
		return nil
	}
	if proof.CoreZeroSend != nil {
		p := proof.CoreZeroSend
		if p.AttemptID != binding.AttemptID || p.ClosedAttemptFence != binding.AttemptFence || p.ClosedAttemptFence >= MaxRoutingCounter || p.NextAttemptFence != p.ClosedAttemptFence+1 ||
			p.OperationFence != binding.Authority.OperationFence || p.AuthorityGeneration != binding.Authority.AuthorityGeneration || p.WriterEvidenceHash != binding.Authority.WriterEvidenceHash {
			return ErrRoutingFallbackUnsafe
		}
	}
	if proof.ProviderReceipt != nil {
		p, deployment := proof.ProviderReceipt, binding.SelectedDeployment
		if p.OriginalRequestHash != binding.RequestFingerprint || p.ProviderIdempotencyKey != binding.ProviderIdempotencyKey || p.AdapterKey != deployment.AdapterKey || p.AdapterVersion != deployment.AdapterVersion ||
			p.ProviderProfileKey != deployment.Deployment.ProviderProfileKey || p.ProviderProfileVersion != deployment.Deployment.ProviderProfileVersion {
			return ErrRoutingFallbackUnsafe
		}
	}
	return nil
}

// CanRoutingFallback checks metadata safety only. The application and SQL must
// independently establish provenance and reconstruct the full selection hash.
func CanRoutingFallback(selection RoutingFrozenSelection, prior RoutingAttempt, evidence RoutingExecutionEvidenceReceipt, budget RoutingBudgetSnapshot, dbNow time.Time) error {
	if err := ValidateRoutingFrozenSelection(selection); err != nil {
		return err
	}
	if err := routingRulesBudget(budget, RoutingBudgetNormal); err != nil {
		return err
	}
	if dbNow.IsZero() {
		return ErrRoutingInvalid
	}
	if err := routingRulesReceiptBound(prior, evidence); err != nil {
		return err
	}
	binding, observation := prior.Body.Binding, evidence.Body.Evidence
	if binding.AttemptNumber != 1 || binding.AttemptNumber >= selection.Route.KnownFailureMaxAttempts || observation.OutputState != "none" ||
		(observation.Kind != "not_sent" && observation.Kind != "rejected_not_executed") || observation.Proof == nil {
		return ErrRoutingFallbackUnsafe
	}
	matched := false
	for _, model := range selection.OrderedModels {
		if model.Model.Key == binding.SelectedModelKey && reflect.DeepEqual(model.Deployment, binding.SelectedDeployment) {
			matched = true
		}
	}
	if !matched || !reflect.DeepEqual(prior.Body.BudgetAfterConsume, budget) || budget.NormalUsed+budget.ExtraUsed != binding.AttemptNumber {
		return ErrRoutingFallbackUnsafe
	}
	started, deadline, err := routingRulesDeadline(selection)
	if err != nil {
		return err
	}
	priorDeadline, _ := ParseRoutingTimestamp(binding.EffectiveDeadlineAt)
	consumed, _ := ParseRoutingTimestamp(prior.Body.ConsumedAt)
	recorded, _ := ParseRoutingTimestamp(evidence.Body.RecordedAt)
	if !priorDeadline.Equal(deadline) || consumed.Before(started) || consumed.After(deadline) || recorded.Before(consumed) || recorded.After(dbNow) {
		return ErrRoutingFallbackUnsafe
	}
	retry := consumed.Add(time.Duration(selection.Route.RetryBackoffMs) * time.Millisecond)
	if dbNow.Before(retry) || !dbNow.Before(deadline) {
		return ErrRoutingDeadlineElapsed
	}
	return nil
}

func DecideRoutingAttempt(input RoutingDecisionInput, dbNow time.Time) (RoutingDecision, error) {
	request := CloneRoutingAdmissionRequest(input.Request)
	actual := CloneLockedRoutingCandidates(input.Candidates)
	selection := request.FrozenSelection
	if request.Validate() != nil || dbNow.IsZero() || !routingRulesHashValid(input.AcceptedConfigurationHash) || selection.ConfigurationHash != input.AcceptedConfigurationHash {
		return RoutingDecision{}, ErrRoutingInvalid
	}
	if err := ValidateRoutingFrozenSelection(selection); err != nil {
		return RoutingDecision{}, err
	}
	if err := ValidateRoutingCandidateSet(selection, request.HealthLocks, actual); err != nil {
		return RoutingDecision{}, err
	}
	if actual.ClockAt.After(dbNow) || request.Anchor.OwnerScopeHash != request.Anchor.InputSource.OwnerScopeHash || request.Anchor.InputSource.ContentHash != selection.InputHash {
		return RoutingDecision{}, ErrRoutingInvalid
	}
	for _, model := range selection.OrderedModels {
		identity, registry := model.Deployment.Identity, model.Deployment.Deployment
		if identity.TenantID != request.Scope.TenantID || identity.Region != request.Scope.Region || registry.ExecutionLogin != request.ExpectedAuthority.AssignedServiceLogin || registry.WorkerID != request.ExpectedAuthority.WorkerID || registry.WriterID != request.ExpectedAuthority.WriterID {
			return RoutingDecision{}, ErrRoutingInvalid
		}
	}
	if err := routingRulesBudget(input.Budget, request.BudgetKind); err != nil {
		return RoutingDecision{}, err
	}
	attempt := input.Budget.NormalUsed + input.Budget.ExtraUsed + 1
	if attempt > selection.Route.KnownFailureMaxAttempts {
		return RoutingDecision{}, ErrRoutingBudgetExhausted
	}
	started, deadline, err := routingRulesDeadline(selection)
	if err != nil {
		return RoutingDecision{}, err
	}
	if dbNow.Before(started) {
		return RoutingDecision{}, ErrRoutingInvalid
	}
	retry, retryText := started, selection.OriginalStartedAt
	if attempt == 1 {
		if request.PriorAttempt != nil || request.PriorExecutionEvidence != nil {
			return RoutingDecision{}, ErrRoutingFallbackUnsafe
		}
	} else {
		if request.PriorAttempt == nil || request.PriorExecutionEvidence == nil {
			return RoutingDecision{}, ErrRoutingFallbackUnsafe
		}
		if err := CanRoutingFallback(selection, *request.PriorAttempt, *request.PriorExecutionEvidence, input.Budget, dbNow); err != nil {
			return RoutingDecision{}, err
		}
		prior := request.PriorAttempt.Body.Binding
		if prior.Scope != request.Scope || !reflect.DeepEqual(prior.Anchor, request.Anchor) || prior.LogicalStepID != request.LogicalStepID || prior.AttemptID == request.AttemptID || prior.DispatchID == request.DispatchID || prior.ProviderCallID == request.ProviderCallID || prior.ConsumptionOperationID == request.ConsumptionOperationID || prior.ProviderIdempotencyKey == request.ProviderIdempotencyKey {
			return RoutingDecision{}, ErrRoutingFallbackUnsafe
		}
		consumed, _ := ParseRoutingTimestamp(request.PriorAttempt.Body.ConsumedAt)
		retry = consumed.Add(time.Duration(selection.Route.RetryBackoffMs) * time.Millisecond)
		retryText, err = routingRulesFormat(retry)
		if err != nil {
			return RoutingDecision{}, err
		}
	}
	if dbNow.Before(retry) || !dbNow.Before(deadline) {
		return RoutingDecision{}, ErrRoutingDeadlineElapsed
	}
	deadlineText := selection.OriginalDeadlineAt
	originalDeadline, _ := ParseRoutingTimestamp(selection.OriginalDeadlineAt)
	if !deadline.Equal(originalDeadline) {
		deadlineText, err = routingRulesFormat(deadline)
		if err != nil {
			return RoutingDecision{}, err
		}
	}
	byID := map[RoutingHealthIdentity]LockedRoutingCandidate{}
	for _, candidate := range actual.Candidates {
		byID[candidate.Deployment.Identity] = candidate
	}
	pending, timeBlocked := false, false
	for _, model := range selection.OrderedModels {
		candidate := byID[model.Deployment.Identity]
		if request.PriorAttempt != nil && (model.Model.Key == request.PriorAttempt.Body.Binding.SelectedModelKey || model.Deployment.Identity.DeploymentID == request.PriorAttempt.Body.Binding.SelectedDeployment.Identity.DeploymentID) {
			continue
		}
		if !model.Model.Enabled {
			continue
		}
		health := candidate.Health
		probe := false
		switch health.State {
		case "closed":
		case "open":
			until, _ := ParseRoutingTimestamp(health.Incident.CooldownUntil)
			if dbNow.Before(until) {
				continue
			}
			if health.Revision >= MaxRoutingCounter {
				return RoutingDecision{}, ErrRoutingInvalid
			}
			probe = true
		case "half_open", "probe_resolution_pending":
			pending = true
			continue // TTL never excludes an already consumed probe
		}
		if candidate.UnresolvedInFlight >= model.Deployment.Deployment.MaxInFlight {
			continue
		}
		if dbNow.Add(time.Duration(model.Model.RequestTimeoutMs) * time.Millisecond).After(deadline) {
			timeBlocked = true
			continue
		}
		return RoutingDecision{Selected: CloneRoutingRouteModel(model), AttemptNumber: attempt, BudgetKind: request.BudgetKind, NormalUsedAfter: input.Budget.NormalUsed + 1, ExtraUsedAfter: input.Budget.ExtraUsed, EffectiveDeadlineAt: deadlineText, RetryNotBeforeAt: retryText, ProbeRequired: probe}, nil
	}
	if pending {
		return RoutingDecision{}, ErrRoutingProbeResolutionPending
	}
	if timeBlocked {
		return RoutingDecision{}, ErrRoutingDeadlineElapsed
	}
	return RoutingDecision{}, ErrRoutingHealthBusy
}

func routingRulesProjectionBound(input RoutingHealthProjectionInput, dbNow time.Time) error {
	if err := ValidateRoutingFrozenSelection(input.FrozenSelection); err != nil {
		return err
	}
	if routingRulesHealthValid(input.Previous) != nil || input.Event.Validate() != nil || input.EvidenceReceipt.Validate() != nil || !routingRulesHashValid(input.RouteHash) || dbNow.IsZero() {
		return ErrRoutingInvalid
	}
	event, receipt := input.Event, input.EvidenceReceipt
	if event.Identity != input.Previous.Identity || event.Identity.Capability != input.FrozenSelection.Capability ||
		event.AttemptID != receipt.Body.AttemptID || event.AttemptContentHash != receipt.Body.AttemptContentHash || event.ExecutionEvidenceHash != receipt.ContentHash || event.CircuitGeneration > input.Previous.CircuitGeneration {
		return ErrRoutingInvalid
	}
	matched := false
	for _, model := range input.FrozenSelection.OrderedModels {
		if model.Deployment.Identity != event.Identity {
			continue
		}
		matched = true
		if proof := receipt.Body.Evidence.Proof; proof != nil && proof.ProviderReceipt != nil {
			p := proof.ProviderReceipt
			if p.AdapterKey != model.Deployment.AdapterKey || p.AdapterVersion != model.Deployment.AdapterVersion || p.ProviderProfileKey != model.Deployment.Deployment.ProviderProfileKey || p.ProviderProfileVersion != model.Deployment.Deployment.ProviderProfileVersion || p.OriginalRequestHash != receipt.Body.RequestFingerprint {
				return ErrRoutingInvalid
			}
		}
	}
	if !matched || (event.ProbeID == nil) != (event.ProbeFence == nil) {
		return ErrRoutingInvalid
	}
	if proof := receipt.Body.Evidence.Proof; proof != nil && proof.CoreZeroSend != nil {
		p := proof.CoreZeroSend
		if p.AttemptID != event.AttemptID || p.ClosedAttemptFence >= MaxRoutingCounter || p.NextAttemptFence != p.ClosedAttemptFence+1 {
			return ErrRoutingInvalid
		}
	}
	observed, _ := ParseRoutingTimestamp(event.ObservedAt)
	first, _ := ParseRoutingTimestamp(event.FirstVerifiedAt)
	recorded, _ := ParseRoutingTimestamp(receipt.Body.RecordedAt)
	evaluated, _ := ParseRoutingTimestamp(input.Previous.EvaluatedAt)
	started, _ := ParseRoutingTimestamp(input.FrozenSelection.OriginalStartedAt)
	if !observed.Equal(dbNow) || first.Before(started) || recorded.Before(started) || first.After(dbNow) || recorded.After(dbNow) || evaluated.After(dbNow) {
		return ErrRoutingInvalid
	}
	observation := receipt.Body.Evidence
	switch event.Classification {
	case "provider_success":
		if observation.Kind != "executed" || observation.OutputState != "complete" {
			return ErrRoutingInvalid
		}
	case "provider_transient_failure":
		if observation.Kind == "unknown" || observation.Kind == "executed" && observation.OutputState == "complete" {
			return ErrRoutingInvalid
		}
	case "provider_transport_timeout":
		if observation.Kind != "not_sent" {
			return ErrRoutingInvalid
		}
	case "provider_outcome_unknown":
		if observation.Kind != "unknown" {
			return ErrRoutingInvalid
		}
	}
	return nil
}

// ProjectRoutingHealth receives an already verified, newly appended event.
// Exact stored-event replay is resolved by original-first storage, not by this
// bounded current-record projection. It never hashes or returns a new sealed
// incident; callers must finalize the exact draft descriptor in application.
func ProjectRoutingHealth(input RoutingHealthProjectionInput, dbNow time.Time) (RoutingHealthProjection, error) {
	if err := routingRulesProjectionBound(input, dbNow); err != nil {
		return RoutingHealthProjection{}, err
	}
	previous, event, receipt := CloneRoutingHealthRecord(input.Previous), CloneRoutingHealthEvent(input.Event), CloneRoutingExecutionEvidenceReceipt(input.EvidenceReceipt)
	if event.CircuitGeneration < previous.CircuitGeneration {
		return RoutingHealthProjection{Disposition: "history", Record: &previous}, nil
	}
	if previous.Revision >= MaxRoutingCounter {
		return RoutingHealthProjection{}, ErrRoutingInvalid
	}
	next := &RoutingHealthTransitionDraft{Identity: previous.Identity, Revision: previous.Revision + 1, CircuitGeneration: previous.CircuitGeneration, EvaluatedAt: event.ObservedAt,
		FailureSamples: previous.FailureSamples, State: previous.State, ExistingIncident: previous.Incident, Probe: previous.Probe}
	observation, route := receipt.Body.Evidence, input.FrozenSelection.Route
	exactProbe := previous.Probe != nil && (previous.State == "half_open" || previous.State == "probe_resolution_pending") && event.ProbeID != nil && event.ProbeFence != nil &&
		*event.ProbeID == previous.Probe.ProbeID && *event.ProbeFence == previous.Probe.ProbeFence && event.AttemptID == previous.Probe.AttemptID && event.CircuitGeneration == previous.Probe.CircuitGeneration
	duplicateCall := false
	for _, sample := range next.FailureSamples {
		if sample.ProviderCallID == receipt.Body.ProviderCallID {
			originalClock, _ := ParseRoutingTimestamp(sample.FirstVerifiedAt)
			reportedClock, _ := ParseRoutingTimestamp(event.FirstVerifiedAt)
			if !originalClock.Equal(reportedClock) {
				return RoutingHealthProjection{}, ErrRoutingInvalid
			}
			duplicateCall = true
		} else if sample.EvidenceID == event.EvidenceID || sample.EventID == event.EventID {
			return RoutingHealthProjection{}, ErrRoutingEvidenceConflict
		}
	}
	counts := !duplicateCall && observation.Kind != "unknown" && (event.Classification == "provider_transient_failure" || event.Classification == "provider_transport_timeout")
	first, _ := ParseRoutingTimestamp(event.FirstVerifiedAt)
	if counts {
		next.FailureSamples = append(next.FailureSamples, RoutingFailureSample{ProviderCallID: receipt.Body.ProviderCallID, EvidenceID: event.EvidenceID, FirstVerifiedAt: event.FirstVerifiedAt, EventID: event.EventID, CircuitGeneration: event.CircuitGeneration, ExecutionEvidenceHash: receipt.ContentHash})
		sort.Slice(next.FailureSamples, func(i, j int) bool {
			a, _ := ParseRoutingTimestamp(next.FailureSamples[i].FirstVerifiedAt)
			b, _ := ParseRoutingTimestamp(next.FailureSamples[j].FirstVerifiedAt)
			if a.Equal(b) {
				return next.FailureSamples[i].EventID < next.FailureSamples[j].EventID
			}
			return a.Before(b)
		})
		if len(next.FailureSamples) > 10 {
			next.FailureSamples = append([]RoutingFailureSample{}, next.FailureSamples[len(next.FailureSamples)-10:]...)
		}
	}
	window := dbNow.Add(-time.Duration(route.FailureWindowSeconds) * time.Second)
	trigger := []RoutingFailureSample{}
	for _, sample := range next.FailureSamples {
		at, _ := ParseRoutingTimestamp(sample.FirstVerifiedAt)
		if !at.Before(window) && !at.After(dbNow) {
			trigger = append(trigger, CloneRoutingFailureSample(sample))
		}
	}
	eligible := counts && !first.Before(window) && !first.After(dbNow)
	terminal := observation.Kind != "unknown"
	mustOpen := false
	switch {
	case exactProbe && terminal && event.Classification == "provider_success":
		if next.CircuitGeneration >= MaxRoutingCounter {
			return RoutingHealthProjection{}, ErrRoutingInvalid
		}
		next.State, next.CircuitGeneration = "closed", next.CircuitGeneration+1
		next.FailureSamples, next.ExistingIncident, next.Probe = []RoutingFailureSample{}, nil, nil
	case exactProbe && observation.Kind == "unknown":
		next.State = "probe_resolution_pending"
	case eligible && (previous.State == "closed" && uint64(len(trigger)) >= route.FailureThreshold || exactProbe):
		mustOpen = true
	case eligible && previous.State == "open":
		until := first.Add(time.Duration(route.CooldownSeconds) * time.Second)
		old, _ := ParseRoutingTimestamp(next.ExistingIncident.CooldownUntil)
		if until.After(old) {
			text, err := routingRulesFormat(until)
			if err != nil {
				return RoutingHealthProjection{}, err
			}
			next.ExistingIncident.CooldownUntil = text
		}
	case exactProbe && terminal:
		next.State, next.Probe = "open", nil
	}
	if mustOpen {
		if next.CircuitGeneration >= MaxRoutingCounter {
			return RoutingHealthProjection{}, ErrRoutingInvalid
		}
		until := first.Add(time.Duration(route.CooldownSeconds) * time.Second)
		if previous.Incident != nil {
			old, _ := ParseRoutingTimestamp(previous.Incident.CooldownUntil)
			if old.After(until) {
				until = old
			}
		}
		untilText, err := routingRulesFormat(until)
		if err != nil {
			return RoutingHealthProjection{}, err
		}
		next.State, next.CircuitGeneration = "open", next.CircuitGeneration+1
		draft := &RoutingOpenIncidentDraft{CircuitGeneration: next.CircuitGeneration, OpenedAt: event.ObservedAt, CooldownUntil: untilText, TriggeringRouteKey: route.Key, TriggeringRouteHash: input.RouteHash,
			TriggeringPolicyRef: input.FrozenSelection.SourcePolicy, FailureThreshold: route.FailureThreshold, FailureWindowSeconds: route.FailureWindowSeconds, CooldownSeconds: route.CooldownSeconds,
			SourceGeneration: previous.CircuitGeneration, TriggerSamples: append([]RoutingFailureSample{}, trigger...)}
		draft.TriggerDescriptor = RoutingIncidentTriggerDraft{Kind: "dreamecho.operations.routing_incident_trigger.v1", SourceGeneration: draft.SourceGeneration, TriggeringRouteHash: input.RouteHash, TriggerSamples: append([]RoutingFailureSample{}, trigger...)}
		next.NewIncident, next.ExistingIncident, next.Probe = draft, nil, nil
		next.FailureSamples = []RoutingFailureSample{}
	}
	return RoutingHealthProjection{Disposition: "transition", Transition: next}, nil
}
