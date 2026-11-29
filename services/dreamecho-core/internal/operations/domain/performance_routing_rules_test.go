package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// These are detached metadata fixtures, not verified execution capabilities.
// Hash reconstruction, actual writer/locks and evidence provenance belong to
// the application/SQL boundary and are not established by these pure tests.
func routingRulesFixture[T any](t *testing.T, name string) T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "contracts", "examples", "accepted", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var value T
	if err = json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return value
}
func routingRulesHash() string                 { return "sha256:" + strings.Repeat("a", 64) }
func routingRulesID(kind string, n int) string { return fmt.Sprintf("de_%s_%026d", kind, n) }
func routingRulesTime(t *testing.T, value string) time.Time {
	t.Helper()
	at, err := ParseRoutingTimestamp(value)
	if err != nil {
		t.Fatal(err)
	}
	return at
}
func routingRulesStamp(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

func routingRulesInput(t *testing.T, count int) RoutingDecisionInput {
	t.Helper()
	request := routingRulesFixture[RoutingAdmissionRequest](t, "RoutingAdmissionRequestV1")
	first := request.FrozenSelection.OrderedModels[0]
	start := routingRulesTime(t, "2026-11-01T00:00:00.000000001Z")
	selection := request.FrozenSelection
	selection.OriginalStartedAt, selection.OriginalDeadlineAt = routingRulesStamp(start), routingRulesStamp(start.Add(time.Minute))
	selection.Capability, selection.ModeKey = RoutingUGCText, nil
	selection.Route.Capability = PerformanceUGCText
	selection.Route.PrimaryModelKey = "primary_model"
	selection.Route.BackupModelKeys = []string{}
	selection.Route.KnownFailureMaxAttempts, selection.Route.OperationDeadlineMs = 2, 60000
	selection.Route.FailureThreshold, selection.Route.FailureWindowSeconds = 2, 60
	selection.Route.CooldownSeconds, selection.Route.HalfOpenLeaseSeconds = 30, 5
	selection.Route.RetryBackoffMs = 1000
	selection.OrderedModels = []RoutingRouteModel{}
	request.HealthLocks = RoutingHealthLockSet{}
	locked := LockedRoutingCandidates{Candidates: []LockedRoutingCandidate{}, ClockAt: start.Add(time.Second)}
	for i := 0; i < count; i++ {
		model := CloneRoutingRouteModel(first)
		key := "primary_model"
		if i > 0 {
			key = fmt.Sprintf("backup_model_%d", i)
			selection.Route.BackupModelKeys = append(selection.Route.BackupModelKeys, key)
		}
		model.Model.Key, model.Model.Capability, model.Model.Enabled = key, PerformanceUGCText, true
		model.Model.RequestTimeoutMs = 1000
		model.Model.ProviderCostUpperBound, model.Model.ProviderCostCurrency = "9007199254740993", "USD"
		identity := RoutingHealthIdentity{TenantID: request.Scope.TenantID, Region: request.Scope.Region, Capability: RoutingUGCText, DeploymentID: RoutingDeploymentID(routingRulesID("deployment", i+1))}
		model.Deployment.Identity = identity
		registry := &model.Deployment.Deployment
		registry.Reference.DeploymentID = identity.DeploymentID
		registry.TenantID, registry.Region = request.Scope.TenantID, request.Scope.Region
		registry.Active, registry.IsCurrent, registry.MaxInFlight = true, true, 1
		registry.ExecutionLogin, registry.WorkerID, registry.WriterID = request.ExpectedAuthority.AssignedServiceLogin, request.ExpectedAuthority.WorkerID, request.ExpectedAuthority.WriterID
		registry.Capabilities = []RoutingAuthorCapability{RoutingUGCText, RoutingUGCTags}
		registry.ProviderProfileKey, registry.ProviderModelKey = model.Model.ProviderProfileKey, model.Model.ProviderModelKey
		registry.PhysicalBindingHash = "sha256:" + fmt.Sprintf("%064d", i+1)
		selection.OrderedModels = append(selection.OrderedModels, model)
		health := RoutingHealthRecord{Identity: identity, Revision: 1, CircuitGeneration: 1, EvaluatedAt: selection.OriginalStartedAt, FailureSamples: []RoutingFailureSample{}, State: "closed"}
		request.HealthLocks = append(request.HealthLocks, RoutingHealthLock{Identity: identity, ExpectedRevision: 1, ExpectedCircuitGeneration: 1})
		locked.Candidates = append(locked.Candidates, LockedRoutingCandidate{Deployment: CloneRoutingDeploymentWitness(model.Deployment), Health: health})
	}
	request.FrozenSelection, request.PriorAttempt, request.PriorExecutionEvidence = selection, nil, nil
	request.BudgetKind = RoutingBudgetNormal
	request.Anchor.InputSource.ContentHash = selection.InputHash
	return RoutingDecisionInput{Request: request, Candidates: locked, AcceptedConfigurationHash: selection.ConfigurationHash,
		Budget: RoutingBudgetSnapshot{NormalLimit: 4, ExtraLimit: 1, BudgetVersion: routingRulesHash()}}
}

func routingRulesPrior(t *testing.T, input *RoutingDecisionInput) (RoutingAttempt, RoutingExecutionEvidenceReceipt) {
	t.Helper()
	prior := routingRulesFixture[RoutingAttempt](t, "RoutingAttemptV1")
	request, selection := input.Request, input.Request.FrozenSelection
	start := routingRulesTime(t, selection.OriginalStartedAt)
	b := &prior.Body.Binding
	b.Scope, b.Anchor, b.Authority = request.Scope, request.Anchor, request.ExpectedAuthority
	b.LogicalStepID, b.AttemptNumber, b.AttemptFence = request.LogicalStepID, 1, 1
	b.AttemptID, b.ProviderCallID = RoutingAttemptID(routingRulesID("routeattempt", 71)), RoutingProviderCallID(routingRulesID("providercall", 71))
	b.DispatchID, b.ConsumptionOperationID, b.ProviderIdempotencyKey = RoutingDispatchID(routingRulesID("dispatch", 71)), routingRulesID("operation", 71), "provider_prior_request_01"
	b.SelectedModelKey, b.SelectedDeployment = selection.OrderedModels[0].Model.Key, CloneRoutingDeploymentWitness(selection.OrderedModels[0].Deployment)
	b.EffectiveDeadlineAt, b.RetryNotBeforeAt = selection.OriginalDeadlineAt, selection.OriginalStartedAt
	b.BudgetKind, b.RequestFingerprint = RoutingBudgetNormal, routingRulesHash()
	prior.Body.ConsumedAt, prior.Body.ProbeLease = routingRulesStamp(start.Add(time.Second)), nil
	input.Budget.NormalUsed = 1
	prior.Body.BudgetAfterConsume = input.Budget
	receipt := routingRulesFixture[RoutingExecutionEvidenceReceipt](t, "RoutingExecutionEvidenceReceiptV1")
	receipt.Body.AttemptID, receipt.Body.AttemptContentHash = b.AttemptID, prior.ContentHash
	receipt.Body.ProviderCallID, receipt.Body.RequestFingerprint = b.ProviderCallID, b.RequestFingerprint
	receipt.Body.RecordedAt = routingRulesStamp(start.Add(1500 * time.Millisecond))
	receipt.Body.Evidence = RoutingExecutionEvidence{Kind: "not_sent", OutputState: "none", Proof: &RoutingExecutionProof{CoreZeroSend: &RoutingCoreZeroSendProof{
		Kind: "core_zero_send_exclusion", ExclusionID: routingRulesID("decision", 71), AttemptID: b.AttemptID,
		ClosedAttemptFence: b.AttemptFence, NextAttemptFence: b.AttemptFence + 1, OperationFence: b.Authority.OperationFence,
		AuthorityGeneration: b.Authority.AuthorityGeneration, WriterEvidenceHash: b.Authority.WriterEvidenceHash,
		ExclusionHash: routingRulesHash(), ObservedAt: receipt.Body.RecordedAt}}}
	input.Request.PriorAttempt, input.Request.PriorExecutionEvidence = &prior, &receipt
	return prior, receipt
}

func routingRulesProviderReceipt(prior RoutingAttempt, kind, output string) RoutingExecutionEvidence {
	b := prior.Body.Binding
	return RoutingExecutionEvidence{Kind: kind, OutputState: output, Proof: &RoutingExecutionProof{ProviderReceipt: &RoutingProviderReceiptProof{
		Kind: "provider_original_receipt", AdapterKey: b.SelectedDeployment.AdapterKey, AdapterVersion: b.SelectedDeployment.AdapterVersion,
		ProviderProfileKey: b.SelectedDeployment.Deployment.ProviderProfileKey, ProviderProfileVersion: b.SelectedDeployment.Deployment.ProviderProfileVersion,
		ProviderRequestID: "controlled_metadata_original", ProviderIdempotencyKey: b.ProviderIdempotencyKey,
		OriginalRequestHash: b.RequestFingerprint, ResponseHash: routingRulesHash(), VerifiedReceiptHash: routingRulesHash(), ObservedAt: prior.Body.ConsumedAt}}}
}

func TestRoutingRulesValidateEntireFrozenSetBeforeSelecting(t *testing.T) {
	input := routingRulesInput(t, 3)
	if err := ValidateRoutingFrozenSelection(input.Request.FrozenSelection); err != nil {
		t.Fatal(err)
	}
	before := CloneRoutingAdmissionRequest(input.Request)
	input.Request.FrozenSelection.OrderedModels[2].Model.Capability = PerformanceUGCTags
	if _, err := DecideRoutingAttempt(input, input.Candidates.ClockAt); !errors.Is(err, ErrRoutingInvalid) {
		t.Fatalf("invalid third candidate hidden: %v", err)
	}
	if !reflect.DeepEqual(before, CloneRoutingAdmissionRequest(before)) {
		t.Fatal("clone changed input")
	}
}

func TestRoutingRulesFrozenBindingsRejectAliasesNamespaceAndConfigurationSplice(t *testing.T) {
	changes := map[string]func(*RoutingDecisionInput){
		"duplicate model": func(x *RoutingDecisionInput) {
			x.Request.FrozenSelection.OrderedModels[1].Model.Key = x.Request.FrozenSelection.OrderedModels[0].Model.Key
		},
		"physical alias": func(x *RoutingDecisionInput) {
			x.Request.FrozenSelection.OrderedModels[1].Deployment.Deployment.PhysicalBindingHash = x.Request.FrozenSelection.OrderedModels[0].Deployment.Deployment.PhysicalBindingHash
		},
		"foreign namespace": func(x *RoutingDecisionInput) {
			x.Request.FrozenSelection.OrderedModels[1].Deployment.Identity.Region = "another-region"
		},
		"profile splice": func(x *RoutingDecisionInput) {
			x.Request.FrozenSelection.OrderedModels[1].Deployment.Deployment.ProviderModelKey = "another-model"
		},
		"accepted configuration": func(x *RoutingDecisionInput) { x.AcceptedConfigurationHash = "sha256:" + strings.Repeat("b", 64) },
		"unreviewed mode":        func(x *RoutingDecisionInput) { v := ExperienceQuickChat; x.Request.FrozenSelection.ModeKey = &v },
		"zero context":           func(x *RoutingDecisionInput) { x.Request.FrozenSelection.ContextCanonicalBytes = 0 },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			input := routingRulesInput(t, 2)
			change(&input)
			if _, err := DecideRoutingAttempt(input, input.Candidates.ClockAt); err == nil {
				t.Fatal("accepted spliced metadata")
			}
		})
	}
}

func TestRoutingRulesCandidateCASAndWholePhysicalCapacity(t *testing.T) {
	input := routingRulesInput(t, 2)
	input.Candidates.Candidates[0].UnresolvedInFlight = 9 // a reduction below current occupancy must not reset it
	decision, err := DecideRoutingAttempt(input, input.Candidates.ClockAt)
	if err != nil || decision.Selected.Model.Key != "backup_model_1" {
		t.Fatalf("capacity bypass/order %v %#v", err, decision)
	}
	input.Candidates.Candidates[1].Health.Revision++
	if err = ValidateRoutingCandidateSet(input.Request.FrozenSelection, input.Request.HealthLocks, input.Candidates); !errors.Is(err, ErrRoutingHealthBusy) {
		t.Fatalf("CAS ignored: %v", err)
	}
	input = routingRulesInput(t, 2)
	input.Request.HealthLocks[0], input.Request.HealthLocks[1] = input.Request.HealthLocks[1], input.Request.HealthLocks[0]
	if err = ValidateRoutingCandidateSet(input.Request.FrozenSelection, input.Request.HealthLocks, input.Candidates); !errors.Is(err, ErrRoutingInvalid) {
		t.Fatalf("unsorted lock identities: %v", err)
	}
	input = routingRulesInput(t, 2)
	input.Candidates.Candidates = input.Candidates.Candidates[:1]
	if err = ValidateRoutingCandidateSet(input.Request.FrozenSelection, input.Request.HealthLocks, input.Candidates); err == nil {
		t.Fatal("missing actual candidate invented healthy state")
	}
}

func TestRoutingRulesFirstDecisionIsDetachedAndDoesNotInventHashesOrMoney(t *testing.T) {
	input := routingRulesInput(t, 2)
	decision, err := DecideRoutingAttempt(input, input.Candidates.ClockAt)
	if err != nil {
		t.Fatal(err)
	}
	if decision.AttemptNumber != 1 || decision.NormalUsedAfter != 1 || decision.ExtraUsedAfter != 0 || decision.BudgetKind != RoutingBudgetNormal || decision.ProbeRequired {
		t.Fatalf("wrong pure decision %#v", decision)
	}
	if decision.Selected.Model.ProviderCostUpperBound != "9007199254740993" {
		t.Fatal("provider units rounded")
	}
	input.Request.FrozenSelection.OrderedModels[0].Deployment.Deployment.Capabilities[0] = RoutingUGCTags
	if decision.Selected.Deployment.Deployment.Capabilities[0] != RoutingUGCText {
		t.Fatal("decision aliases caller slice")
	}
}

func TestRoutingRulesPersistedBackoffDeadlineAndTwoAttemptBound(t *testing.T) {
	input := routingRulesInput(t, 2)
	prior, receipt := routingRulesPrior(t, &input)
	now := routingRulesTime(t, prior.Body.ConsumedAt).Add(time.Second)
	input.Candidates.ClockAt = now
	decision, err := DecideRoutingAttempt(input, now)
	if err != nil || decision.AttemptNumber != 2 || decision.Selected.Model.Key != "backup_model_1" || decision.NormalUsedAfter != 2 {
		t.Fatalf("safe fallback %v %#v", err, decision)
	}
	if routingRulesTime(t, decision.RetryNotBeforeAt) != now {
		t.Fatal("backoff refreshed instead of using original consumed time")
	}
	if err = CanRoutingFallback(input.Request.FrozenSelection, prior, receipt, input.Budget, now.Add(-time.Nanosecond)); !errors.Is(err, ErrRoutingDeadlineElapsed) {
		t.Fatalf("persisted backoff ignored %v", err)
	}
	late := routingRulesTime(t, input.Request.FrozenSelection.OriginalDeadlineAt).Add(-time.Second + time.Nanosecond)
	input.Candidates.ClockAt = late
	if _, err = DecideRoutingAttempt(input, late); !errors.Is(err, ErrRoutingDeadlineElapsed) {
		t.Fatalf("timeout must fit by exact nanosecond: %v", err)
	}
	input = routingRulesInput(t, 2)
	input.Budget.NormalUsed = 2
	if _, err = DecideRoutingAttempt(input, input.Candidates.ClockAt); !errors.Is(err, ErrRoutingBudgetExhausted) {
		t.Fatalf("third attempt admitted: %v", err)
	}
}

func TestRoutingRulesUnsafeFallbackEvidenceNeverBecomesAuthorization(t *testing.T) {
	for _, test := range []struct {
		kind, output string
		safe         bool
	}{{"not_sent", "none", true}, {"rejected_not_executed", "none", true}, {"executed", "none", false}, {"executed", "partial", false}, {"executed", "complete", false}, {"unknown", "none", false}, {"unknown", "partial", false}} {
		t.Run(test.kind+"_"+test.output, func(t *testing.T) {
			input := routingRulesInput(t, 2)
			prior, receipt := routingRulesPrior(t, &input)
			if test.kind != "not_sent" {
				receipt.Body.Evidence = routingRulesProviderReceipt(prior, test.kind, test.output)
				if test.kind == "unknown" {
					receipt.Body.Evidence.Proof = nil
				}
			}
			err := CanRoutingFallback(input.Request.FrozenSelection, prior, receipt, input.Budget, routingRulesTime(t, prior.Body.ConsumedAt).Add(time.Second))
			if (err == nil) != test.safe {
				t.Fatalf("safe=%v err=%v", test.safe, err)
			}
		})
	}
}

func TestRoutingRulesFallbackBindsExactAttemptReceiptAndExclusionFence(t *testing.T) {
	changes := map[string]func(*RoutingAttempt, *RoutingExecutionEvidenceReceipt){
		"attempt": func(_ *RoutingAttempt, e *RoutingExecutionEvidenceReceipt) {
			e.Body.AttemptID = RoutingAttemptID(routingRulesID("routeattempt", 99))
		},
		"attempt hash": func(_ *RoutingAttempt, e *RoutingExecutionEvidenceReceipt) {
			e.Body.AttemptContentHash = "sha256:" + strings.Repeat("b", 64)
		},
		"call": func(_ *RoutingAttempt, e *RoutingExecutionEvidenceReceipt) {
			e.Body.ProviderCallID = RoutingProviderCallID(routingRulesID("providercall", 99))
		},
		"fingerprint": func(_ *RoutingAttempt, e *RoutingExecutionEvidenceReceipt) {
			e.Body.RequestFingerprint = "sha256:" + strings.Repeat("b", 64)
		},
		"exclusion fence": func(_ *RoutingAttempt, e *RoutingExecutionEvidenceReceipt) {
			e.Body.Evidence.Proof.CoreZeroSend.NextAttemptFence += 2
		},
		"writer": func(_ *RoutingAttempt, e *RoutingExecutionEvidenceReceipt) {
			e.Body.Evidence.Proof.CoreZeroSend.WriterEvidenceHash = "sha256:" + strings.Repeat("b", 64)
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			input := routingRulesInput(t, 2)
			p, e := routingRulesPrior(t, &input)
			change(&p, &e)
			if err := CanRoutingFallback(input.Request.FrozenSelection, p, e, input.Budget, routingRulesTime(t, p.Body.ConsumedAt).Add(time.Second)); err == nil {
				t.Fatal("unbound fallback proof accepted")
			}
		})
	}
}

func TestRoutingRulesOriginalPoolsNeverResetAndExtraStaysUnavailable(t *testing.T) {
	for _, change := range []func(*RoutingDecisionInput){func(x *RoutingDecisionInput) { x.Budget.NormalUsed = 4 }, func(x *RoutingDecisionInput) { x.Budget.ExtraUsed = 2 }, func(x *RoutingDecisionInput) {
		x.Request.BudgetKind = RoutingBudgetExtra
		x.Request.FrozenSelection.GovernedExtraGrantHash = new(string)
		*x.Request.FrozenSelection.GovernedExtraGrantHash = routingRulesHash()
	}} {
		input := routingRulesInput(t, 2)
		change(&input)
		if _, err := DecideRoutingAttempt(input, input.Candidates.ClockAt); err == nil {
			t.Fatal("budget/grant invented")
		}
	}
}

func routingRulesProjection(t *testing.T) (RoutingHealthProjectionInput, time.Time) {
	t.Helper()
	decision := routingRulesInput(t, 2)
	prior, receipt := routingRulesPrior(t, &decision)
	now := routingRulesTime(t, receipt.Body.RecordedAt).Add(time.Second)
	event := routingRulesFixture[RoutingHealthEvent](t, "RoutingHealthEventV1")
	event.Identity = decision.Candidates.Candidates[0].Health.Identity
	event.AttemptID, event.AttemptContentHash = receipt.Body.AttemptID, receipt.Body.AttemptContentHash
	event.ExecutionEvidenceHash, event.CircuitGeneration = receipt.ContentHash, 1
	event.Classification = "provider_transient_failure"
	event.ProbeID, event.ProbeFence = nil, nil
	event.EvidenceID, event.EventID = routingRulesID("operation", 71), routingRulesID("operation", 81)
	event.FirstVerifiedAt, event.ObservedAt = receipt.Body.RecordedAt, routingRulesStamp(now)
	_ = prior
	return RoutingHealthProjectionInput{Previous: CloneRoutingHealthRecord(decision.Candidates.Candidates[0].Health), Event: event, EvidenceReceipt: receipt, FrozenSelection: decision.Request.FrozenSelection, RouteHash: routingRulesHash()}, now
}

// Apply only a hash-free closed transition or a transition retaining an already
// sealed incident. New incidents intentionally cannot become canonical here.
func routingRulesApplyExisting(t *testing.T, value RoutingHealthProjection) RoutingHealthRecord {
	t.Helper()
	if value.Record != nil {
		return CloneRoutingHealthRecord(*value.Record)
	}
	n := value.Transition
	if n == nil || n.NewIncident != nil {
		t.Fatal("requires application hash finalization")
	}
	return RoutingHealthRecord{Identity: n.Identity, Revision: n.Revision, CircuitGeneration: n.CircuitGeneration, EvaluatedAt: n.EvaluatedAt, FailureSamples: n.FailureSamples, State: n.State, Incident: n.ExistingIncident, Probe: n.Probe}
}

func TestRoutingRulesHealthDraftCountsDistinctCallsAtEqualTimes(t *testing.T) {
	input, now := routingRulesProjection(t)
	first, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Transition == nil || first.Transition.State != "closed" || len(first.Transition.FailureSamples) != 1 {
		t.Fatalf("first failure %#v", first)
	}
	input.Previous = routingRulesApplyExisting(t, first)
	input.Event.EventID, input.Event.EvidenceID = routingRulesID("operation", 70), routingRulesID("operation", 72)
	input.Event.AttemptID = RoutingAttemptID(routingRulesID("routeattempt", 72))
	input.EvidenceReceipt.Body.AttemptID = input.Event.AttemptID
	input.EvidenceReceipt.Body.ProviderCallID = RoutingProviderCallID(routingRulesID("providercall", 72))
	input.EvidenceReceipt.Body.Evidence.Proof.CoreZeroSend.AttemptID = input.Event.AttemptID
	second, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	draft := second.Transition
	if draft == nil || draft.State != "open" || draft.NewIncident == nil || draft.CircuitGeneration != 2 || len(draft.FailureSamples) != 0 {
		t.Fatalf("threshold/open draft %#v", second)
	}
	incident := draft.NewIncident
	if len(incident.TriggerSamples) != 2 || incident.SourceGeneration != 1 || incident.TriggerDescriptor.Kind != "dreamecho.operations.routing_incident_trigger.v1" || len(incident.TriggerDescriptor.TriggerSamples) != 2 {
		t.Fatalf("wrong unsealed trigger %#v", incident)
	}
	if incident.TriggerSamples[0].EventID != routingRulesID("operation", 70) {
		t.Fatal("equal-time samples are not sorted by event ID bytes")
	}
	if second.Record != nil || draft.ExistingIncident != nil {
		t.Fatal("new draft pretends to be a sealed canonical record")
	}
	input.Previous.FailureSamples[0].EventID = routingRulesID("operation", 99)
	if incident.TriggerSamples[0].EventID == input.Previous.FailureSamples[0].EventID {
		t.Fatal("draft aliases previous samples")
	}
}

func TestRoutingRulesSameCallEvidenceCannotRefreshClockOrCooldown(t *testing.T) {
	input, now := routingRulesProjection(t)
	first, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	input.Previous = routingRulesApplyExisting(t, first)
	original := input.Previous.FailureSamples[0]
	input.Event.EventID, input.Event.EvidenceID = routingRulesID("operation", 91), routingRulesID("operation", 92)
	input.Event.ObservedAt = routingRulesStamp(now.Add(time.Second))
	input.EvidenceReceipt.Body.RecordedAt = input.Event.ObservedAt
	second, err := ProjectRoutingHealth(input, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	next := routingRulesApplyExisting(t, second)
	if len(next.FailureSamples) != 1 || !reflect.DeepEqual(next.FailureSamples[0], original) {
		t.Fatal("same actual call counted again/refreshed first verified time")
	}
}

func TestRoutingRulesHealthKeepsTenSamplesOutsideNarrowWindow(t *testing.T) {
	input, now := routingRulesProjection(t)
	input.FrozenSelection.Route.FailureThreshold = 10
	input.FrozenSelection.Route.FailureWindowSeconds = 1
	input.Previous.FailureSamples = []RoutingFailureSample{}
	for i := 0; i < 10; i++ {
		input.Previous.FailureSamples = append(input.Previous.FailureSamples, RoutingFailureSample{ProviderCallID: RoutingProviderCallID(routingRulesID("providercall", 100+i)), EvidenceID: routingRulesID("operation", 100+i), EventID: routingRulesID("operation", 200+i), FirstVerifiedAt: routingRulesStamp(now.Add(time.Duration(i-20) * time.Second)), CircuitGeneration: 1, ExecutionEvidenceHash: routingRulesHash()})
	}
	input.Event.FirstVerifiedAt = routingRulesStamp(now.Add(-2 * time.Second))
	input.EvidenceReceipt.Body.RecordedAt = input.Event.FirstVerifiedAt
	result, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Transition.FailureSamples) != 10 || result.Transition.State != "closed" {
		t.Fatalf("narrow window deleted history/opened %#v", result)
	}
}

func routingRulesOpenPrevious(t *testing.T, input *RoutingHealthProjectionInput, now time.Time, state string) time.Time {
	t.Helper()
	open := routingRulesFixture[RoutingHealthRecord](t, "RoutingHealthRecordV1Open")
	// Keep the existing incident/trigger bytes intact. Only its surrounding
	// read projection and a new probe are advanced to an authoritative clock.
	now = routingRulesTime(t, open.Incident.CooldownUntil).Add(10 * time.Second)
	input.Event.ObservedAt = routingRulesStamp(now)
	open.Identity = input.Previous.Identity
	open.State = state
	open.FailureSamples = []RoutingFailureSample{}
	open.EvaluatedAt = routingRulesStamp(now.Add(-time.Second))
	input.Event.CircuitGeneration = open.CircuitGeneration
	if state == "half_open" || state == "probe_resolution_pending" {
		id := RoutingProbeID(routingRulesID("probe", 71))
		fence := uint64(4)
		open.Probe = &RoutingProbeLease{ProbeID: id, HealthIdentity: open.Identity, CircuitGeneration: open.CircuitGeneration, ProbeFence: fence, AttemptID: input.Event.AttemptID, ClaimedAt: routingRulesStamp(now.Add(-3 * time.Second)), LeaseUntil: routingRulesStamp(now.Add(-time.Second))}
		open.Revision = fence // the actual probe claim already advanced the health revision
		input.Event.ProbeID, input.Event.ProbeFence = &id, &fence
	}
	input.Previous = open
	return now
}

func TestRoutingRulesOnlyExactProbeSuccessClosesAndUnknownNeverExpires(t *testing.T) {
	input, now := routingRulesProjection(t)
	now = routingRulesOpenPrevious(t, &input, now, "half_open")
	input.Event.Classification = "provider_outcome_unknown"
	input.EvidenceReceipt.Body.Evidence = RoutingExecutionEvidence{Kind: "unknown", OutputState: "partial"}
	unknown, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	if unknown.Transition.State != "probe_resolution_pending" || unknown.Transition.Probe == nil {
		t.Fatal("unknown expired/released consumed probe")
	}
	input.Previous = routingRulesApplyExisting(t, unknown)
	input.Event.Classification = "provider_success"
	prior := routingRulesFixture[RoutingAttempt](t, "RoutingAttemptV1")
	prior.Body.Binding.SelectedDeployment = input.FrozenSelection.OrderedModels[0].Deployment
	prior.Body.Binding.RequestFingerprint = input.EvidenceReceipt.Body.RequestFingerprint
	input.EvidenceReceipt.Body.Evidence = routingRulesProviderReceipt(prior, "executed", "complete")
	closed, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	if closed.Transition.State != "closed" || closed.Transition.Probe != nil || closed.Transition.ExistingIncident != nil || closed.Transition.CircuitGeneration != input.Previous.CircuitGeneration+1 {
		t.Fatalf("exact probe did not close %#v", closed)
	}
	input.Event.ProbeFence = new(uint64)
	*input.Event.ProbeFence = input.Previous.Probe.ProbeFence + 1
	ordinary, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	if ordinary.Transition.State == "closed" {
		t.Fatal("wrong probe fence closed incident")
	}
}

func TestRoutingRulesOldGenerationAndOrdinarySuccessDoNotResetIncident(t *testing.T) {
	input, now := routingRulesProjection(t)
	now = routingRulesOpenPrevious(t, &input, now, "open")
	input.Event.CircuitGeneration = input.Previous.CircuitGeneration - 1
	history, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	if history.Disposition != "history" || history.Record == nil || !reflect.DeepEqual(*history.Record, input.Previous) || history.Transition != nil {
		t.Fatal("late generation mutated current projection")
	}
	input.Event.CircuitGeneration = input.Previous.CircuitGeneration
	input.Event.Classification = "provider_success"
	prior := routingRulesFixture[RoutingAttempt](t, "RoutingAttemptV1")
	prior.Body.Binding.SelectedDeployment = input.FrozenSelection.OrderedModels[0].Deployment
	prior.Body.Binding.RequestFingerprint = input.EvidenceReceipt.Body.RequestFingerprint
	input.EvidenceReceipt.Body.Evidence = routingRulesProviderReceipt(prior, "executed", "complete")
	result, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Transition.State != "open" || result.Transition.ExistingIncident.CooldownUntil != input.Previous.Incident.CooldownUntil {
		t.Fatal("ordinary success reset shared incident")
	}
}

func TestRoutingRulesDelayedEligibleFailureCanOpenAlreadyElapsedCooldown(t *testing.T) {
	input, now := routingRulesProjection(t)
	now = now.Add(20 * time.Second)
	input.Event.ObservedAt = routingRulesStamp(now)
	input.FrozenSelection.Route.FailureThreshold = 1
	input.FrozenSelection.Route.CooldownSeconds = 1
	input.Event.FirstVerifiedAt = routingRulesStamp(now.Add(-10 * time.Second))
	input.EvidenceReceipt.Body.RecordedAt = input.Event.FirstVerifiedAt
	result, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	incident := result.Transition.NewIncident
	if incident == nil || routingRulesTime(t, incident.CooldownUntil).After(now) || incident.OpenedAt != input.Event.ObservedAt {
		t.Fatal("delay refreshed the immutable failure clock/cooldown")
	}
}

func TestRoutingRulesHealthBindsReceiptAndDoesNotHashOrOverflow(t *testing.T) {
	changes := map[string]func(*RoutingHealthProjectionInput){
		"attempt": func(x *RoutingHealthProjectionInput) {
			x.Event.AttemptID = RoutingAttemptID(routingRulesID("routeattempt", 99))
		},
		"attempt content": func(x *RoutingHealthProjectionInput) {
			x.Event.AttemptContentHash = "sha256:" + strings.Repeat("b", 64)
		},
		"evidence hash": func(x *RoutingHealthProjectionInput) {
			x.Event.ExecutionEvidenceHash = "sha256:" + strings.Repeat("b", 64)
		},
		"capability":             func(x *RoutingHealthProjectionInput) { x.FrozenSelection.Capability = RoutingUGCTags },
		"classification":         func(x *RoutingHealthProjectionInput) { x.Event.Classification = "provider_success" },
		"future clock":           func(x *RoutingHealthProjectionInput) { x.Event.FirstVerifiedAt = "2027-01-01T00:00:00Z" },
		"before admission clock": func(x *RoutingHealthProjectionInput) { x.Event.FirstVerifiedAt = "2025-01-01T00:00:00Z" },
		"revision overflow":      func(x *RoutingHealthProjectionInput) { x.Previous.Revision = MaxRoutingCounter },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			input, now := routingRulesProjection(t)
			change(&input)
			if _, err := ProjectRoutingHealth(input, now); err == nil {
				t.Fatal("unbound/unsafe health projection")
			}
		})
	}
}

func TestRoutingRulesCounterIncrementsRejectMaxSafeWithoutClamping(t *testing.T) {
	t.Run("open generation", func(t *testing.T) {
		input, now := routingRulesProjection(t)
		input.Previous.CircuitGeneration = MaxRoutingCounter
		input.Event.CircuitGeneration = MaxRoutingCounter
		input.FrozenSelection.Route.FailureThreshold = 1
		if _, err := ProjectRoutingHealth(input, now); !errors.Is(err, ErrRoutingInvalid) {
			t.Fatalf("generation overflow %v", err)
		}
	})
	t.Run("close generation", func(t *testing.T) {
		input, now := routingRulesProjection(t)
		now = routingRulesOpenPrevious(t, &input, now, "half_open")
		input.Previous.CircuitGeneration, input.Previous.Incident.CircuitGeneration, input.Previous.Probe.CircuitGeneration, input.Event.CircuitGeneration = MaxRoutingCounter, MaxRoutingCounter, MaxRoutingCounter, MaxRoutingCounter
		input.Previous.Incident.SourceGeneration = MaxRoutingCounter - 1
		for i := range input.Previous.Incident.TriggerSamples {
			input.Previous.Incident.TriggerSamples[i].CircuitGeneration = MaxRoutingCounter - 1
		}
		input.Event.Classification = "provider_success"
		prior := routingRulesFixture[RoutingAttempt](t, "RoutingAttemptV1")
		prior.Body.Binding.SelectedDeployment = input.FrozenSelection.OrderedModels[0].Deployment
		prior.Body.Binding.RequestFingerprint = input.EvidenceReceipt.Body.RequestFingerprint
		input.EvidenceReceipt.Body.Evidence = routingRulesProviderReceipt(prior, "executed", "complete")
		if _, err := ProjectRoutingHealth(input, now); !errors.Is(err, ErrRoutingInvalid) {
			t.Fatalf("close generation overflow %v", err)
		}
	})
	t.Run("probe revision fence", func(t *testing.T) {
		input := routingRulesInput(t, 1)
		projection, now := routingRulesProjection(t)
		now = routingRulesOpenPrevious(t, &projection, now, "open")
		input.Candidates.Candidates[0].Health = projection.Previous
		input.Candidates.Candidates[0].Health.Revision = MaxRoutingCounter
		input.Request.HealthLocks[0].ExpectedRevision = MaxRoutingCounter
		input.Request.HealthLocks[0].ExpectedCircuitGeneration = projection.Previous.CircuitGeneration
		input.Candidates.ClockAt = now
		if _, err := DecideRoutingAttempt(input, now); !errors.Is(err, ErrRoutingInvalid) {
			t.Fatalf("probe revision/fence overflow %v", err)
		}
	})
	t.Run("exclusion next fence", func(t *testing.T) {
		input := routingRulesInput(t, 2)
		prior, receipt := routingRulesPrior(t, &input)
		prior.Body.Binding.AttemptFence = MaxRoutingCounter
		receipt.Body.Evidence.Proof.CoreZeroSend.ClosedAttemptFence = MaxRoutingCounter
		receipt.Body.Evidence.Proof.CoreZeroSend.NextAttemptFence = MaxRoutingCounter
		if err := CanRoutingFallback(input.Request.FrozenSelection, prior, receipt, input.Budget, routingRulesTime(t, prior.Body.ConsumedAt).Add(time.Second)); err == nil {
			t.Fatal("maxsafe fence clamped/reused")
		}
	})
}

func TestRoutingRulesExecutedTerminalResolvesOnlyTheProbeProposalNeverFallback(t *testing.T) {
	for _, output := range []string{"none", "partial"} {
		t.Run(output, func(t *testing.T) {
			input, now := routingRulesProjection(t)
			now = routingRulesOpenPrevious(t, &input, now, "half_open")
			prior := routingRulesFixture[RoutingAttempt](t, "RoutingAttemptV1")
			prior.Body.Binding.SelectedDeployment = input.FrozenSelection.OrderedModels[0].Deployment
			prior.Body.Binding.RequestFingerprint = input.EvidenceReceipt.Body.RequestFingerprint
			input.EvidenceReceipt.Body.Evidence = routingRulesProviderReceipt(prior, "executed", output)
			result, err := ProjectRoutingHealth(input, now)
			if err != nil {
				t.Fatal(err)
			}
			if result.Transition.State != "open" || result.Transition.Probe != nil || result.Transition.NewIncident == nil {
				t.Fatalf("terminal proof not resolved/reopened %#v", result)
			}
			// The draft carries no capacity counter, financial transition or hash.
			decision := routingRulesInput(t, 2)
			p, e := routingRulesPrior(t, &decision)
			e.Body.Evidence = routingRulesProviderReceipt(p, "executed", output)
			if err = CanRoutingFallback(decision.Request.FrozenSelection, p, e, decision.Budget, routingRulesTime(t, p.Body.ConsumedAt).Add(time.Second)); !errors.Is(err, ErrRoutingFallbackUnsafe) {
				t.Fatalf("executed terminal authorized fallback %v", err)
			}
		})
	}
}

func TestRoutingRulesDuplicateCallCannotMoveItsFirstEligibleClock(t *testing.T) {
	input, now := routingRulesProjection(t)
	first, err := ProjectRoutingHealth(input, now)
	if err != nil {
		t.Fatal(err)
	}
	input.Previous = routingRulesApplyExisting(t, first)
	input.Event.EventID = routingRulesID("operation", 99)
	input.Event.EvidenceID = routingRulesID("operation", 98)
	input.Event.ObservedAt = routingRulesStamp(now.Add(time.Second))
	input.Event.FirstVerifiedAt = input.Event.ObservedAt
	input.EvidenceReceipt.Body.RecordedAt = input.Event.ObservedAt
	if _, err = ProjectRoutingHealth(input, now.Add(time.Second)); !errors.Is(err, ErrRoutingInvalid) {
		t.Fatalf("samecall clock was mutable: %v", err)
	}
}

func TestRoutingRulesRejectsIncoherentProbeAndIncidentMetadata(t *testing.T) {
	changes := map[string]func(*RoutingHealthProjectionInput){
		"future probe fence": func(x *RoutingHealthProjectionInput) {
			x.Previous.Probe.ProbeFence = x.Previous.Revision + 1
			*x.Event.ProbeFence = x.Previous.Probe.ProbeFence
		},
		"incident generation gap": func(x *RoutingHealthProjectionInput) {
			x.Previous.CircuitGeneration = 3
			x.Previous.Incident.CircuitGeneration = 3
			x.Previous.Probe.CircuitGeneration = 3
			x.Event.CircuitGeneration = 3
		},
		"duplicate trigger evidence": func(x *RoutingHealthProjectionInput) {
			x.Previous.Incident.TriggerSamples[1].EvidenceID = x.Previous.Incident.TriggerSamples[0].EvidenceID
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			input, now := routingRulesProjection(t)
			now = routingRulesOpenPrevious(t, &input, now, "half_open")
			change(&input)
			if _, err := ProjectRoutingHealth(input, now); !errors.Is(err, ErrRoutingInvalid) {
				t.Fatalf("incoherent metadata accepted %v", err)
			}
		})
	}
}
