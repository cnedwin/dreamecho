package domain_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

func routingTypeRaw(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "contracts", "examples", "accepted", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func routingTypeDecode[T any](t *testing.T, name string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(routingTypeRaw(t, name), &value); err != nil {
		t.Fatal(err)
	}
	return value
}
func TestRoutingTypesCanonicalMetadataRoundTrips(t *testing.T) {
	values := []struct {
		name  string
		value any
	}{
		{"RoutingAdmissionRequestV1", new(domain.RoutingAdmissionRequest)},
		{"RoutingAttemptCurrentV1", new(domain.RoutingAttemptCurrent)},
		{"RoutingHealthRecordV1", new(domain.RoutingHealthRecord)},
		{"RoutingHealthRecordV1HalfOpen", new(domain.RoutingHealthRecord)},
		{"RoutingHealthRecordV1ProbeUnknown", new(domain.RoutingHealthRecord)},
		{"RoutingAdmissionResultV1Unknown", new(domain.RoutingAdmissionResult)},
		{"RoutingProviderDeploymentV1", new(domain.RoutingProviderDeployment)},
		{"RoutingReadinessFactV1Variant1", new(domain.RoutingReadinessFact)},
	}
	for _, row := range values {
		t.Run(row.name, func(t *testing.T) {
			raw := routingTypeRaw(t, row.name)
			if err := json.Unmarshal(raw, row.value); err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(row.value)
			if err != nil {
				t.Fatal(err)
			}
			var before, after any
			_ = json.Unmarshal(raw, &before)
			_ = json.Unmarshal(encoded, &after)
			if !reflect.DeepEqual(before, after) {
				t.Fatal("wire fields/nulls changed")
			}
		})
	}
}
func TestRoutingTypesRejectClosedUnionAndRawBypass(t *testing.T) {
	base := string(routingTypeRaw(t, "RoutingHealthRecordV1"))
	for name, raw := range map[string]string{
		"unknown field":         strings.Replace(base, `"state": "closed"`, `"state": "closed", "unexpected": 1`, 1),
		"missing required null": strings.Replace(base, ",\n  \"probe\": null", "", 1),
		"missing identity":      strings.Replace(base, `"tenantId": "de_tenant_00000000000000000000000000",`, "", 1),
		"typed null":            strings.Replace(base, `"revision": 1`, `"revision": null`, 1),
		"unsafe integer":        strings.Replace(base, `"revision": 1`, `"revision": 9007199254740992`, 1),
		"escaped duplicate":     strings.Replace(base, `"revision": 1`, `"revision": 1, "revis\u0069on": 1`, 1),
		"lone surrogate":        strings.Replace(base, "routing-foundation-test", `\ud800`, 1),
		"wrong union":           strings.Replace(base, `"state": "closed"`, `"state": "open"`, 1),
		"bad timestamp":         strings.Replace(base, ".123456789Z", ".123456789+00:00", 1),
	} {
		t.Run(name, func(t *testing.T) {
			var value domain.RoutingHealthRecord
			if err := json.Unmarshal([]byte(raw), &value); err == nil {
				t.Fatal("invalid raw metadata adopted")
			}
		})
	}
	for _, value := range []any{domain.RoutingHealthRecord{}, domain.RoutingExecutionEvidence{Kind: "executed", OutputState: "complete"}, domain.RoutingAttemptOriginalResult{Kind: "not_located", Original: &domain.RoutingAttempt{}}, domain.RoutingProviderCostObservation{State: "unknown", Currency: "USD", ActualUnits: new(string)}} {
		if _, err := json.Marshal(value); err == nil {
			t.Fatal("uninitialized or mixed union emitted")
		}
	}
}
func TestRoutingTypesCloneNestedMetadataAndRequiredNulls(t *testing.T) {
	source := routingTypeDecode[domain.RoutingAdmissionRequest](t, "RoutingAdmissionRequestV1")
	clone := domain.CloneRoutingAdmissionRequest(source)
	source.FrozenSelection.Route.BackupModelKeys[0] = "mutated"
	source.FrozenSelection.OrderedModels[0].Deployment.Deployment.Capabilities[0] = domain.RoutingAuthorCapability("ugc_tags")
	source.HealthLocks[0].ExpectedRevision = 4
	if clone.FrozenSelection.Route.BackupModelKeys[0] == "mutated" || clone.FrozenSelection.OrderedModels[0].Deployment.Deployment.Capabilities[0] != "ugc_text" || clone.HealthLocks[0].ExpectedRevision != 1 {
		t.Fatal("clone retained caller slices")
	}
	current := routingTypeDecode[domain.RoutingAttemptCurrent](t, "RoutingAttemptCurrentV1")
	detached := domain.CloneRoutingAttemptCurrent(current)
	current.ExecutionObservation.LatestEvidence.Body.Evidence.Proof.CoreZeroSend.ExclusionHash = "mutated"
	if detached.ExecutionObservation.LatestEvidence.Body.Evidence.Proof.CoreZeroSend.ExclusionHash == "mutated" {
		t.Fatal("proof pointer aliases")
	}
	health := routingTypeDecode[domain.RoutingHealthRecord](t, "RoutingHealthRecordV1HalfOpen")
	other := domain.CloneRoutingHealthRecord(health)
	health.Incident.TriggerSamples[0].EventID = "mutated"
	if other.Incident.TriggerSamples[0].EventID == "mutated" {
		t.Fatal("incident aliases")
	}
	if domain.CloneRoutingHealthRecord(domain.RoutingHealthRecord{}).FailureSamples != nil {
		t.Fatal("nil slice normalized")
	}
	empty := domain.CloneRoutingHealthRecord(domain.RoutingHealthRecord{FailureSamples: []domain.RoutingFailureSample{}})
	if empty.FailureSamples == nil {
		t.Fatal("empty slice became null")
	}
	encoded, err := json.Marshal(clone)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"modeKey":null`, `"governedExtraGrantHash":null`, `"priorAttempt":null`, `"priorExecutionEvidence":null`} {
		if !strings.Contains(string(encoded), key) {
			t.Fatal("required null missing", key)
		}
	}
	if clone.FrozenSelection.OriginalStartedAt != "2026-11-01T00:00:00.123456789Z" {
		t.Fatal("timestamp lexeme normalized")
	}
}
func TestRoutingStoreBoundaryHasExactlyNineCallerUOWMethods(t *testing.T) {
	typeOf := reflect.TypeOf((*ports.PerformanceRoutingStore)(nil)).Elem()
	if typeOf.NumMethod() != 9 {
		t.Fatal("store method count changed")
	}
	for _, name := range []string{"ReadRoutingClock", "InspectRoutingAttemptOriginal", "LockRoutingAttemptPrefix", "ReadLockedRoutingCandidates", "AppendRoutingAttempt", "AppendRoutingExecutionEvidence", "AppendRoutingHealthEvent", "ReadRoutingAttemptCurrent", "ReadRegisteredRoutingDeployment"} {
		if _, ok := typeOf.MethodByName(name); !ok {
			t.Fatal("missing method", name)
		}
	}
	prepared := domain.PreparedRoutingAttempt{CanonicalRequestJSON: []byte("original")}
	cloned := domain.ClonePreparedRoutingAttempt(prepared)
	prepared.CanonicalRequestJSON[0] = 'X'
	if string(cloned.CanonicalRequestJSON) != "original" {
		t.Fatal("canonical bytes aliases")
	}
}

func TestRoutingStorePrivateCommandsContainOnlySemanticInputs(t *testing.T) {
	for _, row := range []struct {
		value  any
		fields []string
	}{
		{domain.PreparedRoutingAttempt{}, []string{"Authority", "CanonicalRequestJSON"}},
		{domain.PreparedRoutingEvidence{}, []string{"Authority", "AttemptID", "EvidenceID", "ObservationKind", "OutputState"}},
		{domain.PreparedRoutingHealthEvent{}, []string{"Authority", "EvidenceID", "ExpectedEvidenceHash", "EventID", "Classification"}},
		{domain.LockedRoutingOperation{}, []string{"Original", "Anchor", "Authority", "Budget"}},
	} {
		typeOf := reflect.TypeOf(row.value)
		fields := make([]string, typeOf.NumField())
		for i := range fields {
			fields[i] = typeOf.Field(i).Name
		}
		if !reflect.DeepEqual(fields, row.fields) {
			t.Errorf("%s private command fields: got %v, want %v", typeOf.Name(), fields, row.fields)
		}
	}
	method, _ := reflect.TypeOf((*ports.PerformanceRoutingStore)(nil)).Elem().MethodByName("ReadRegisteredRoutingDeployment")
	if method.Type.In(1).Name() != "RoutingDeploymentLookup" {
		t.Error("deployment lookup must carry explicit capability and installed adapter identity")
	}
}

func routingTypePrototypes() map[string]any {
	return map[string]any{
		"RoutingDeploymentIdV1": new(domain.RoutingDeploymentID), "RoutingAttemptIdV1": new(domain.RoutingAttemptID), "RoutingProbeIdV1": new(domain.RoutingProbeID), "RoutingDispatchIdV1": new(domain.RoutingDispatchID), "RoutingProviderCallIdV1": new(domain.RoutingProviderCallID),
		"RoutingAuthorCapabilityV1": new(domain.RoutingAuthorCapability), "RoutingBudgetKindV1": new(domain.RoutingBudgetKind), "RoutingOwnerScopeV1": new(domain.RoutingOwnerScope), "RoutingHealthIdentityV1": new(domain.RoutingHealthIdentity), "RoutingOperationAnchorV1": new(domain.RoutingOperationAnchor), "RoutingAuthorityWitnessV1": new(domain.RoutingAuthorityWitness), "RoutingDeploymentWitnessV1": new(domain.RoutingDeploymentWitness), "RoutingRouteModelV1": new(domain.RoutingRouteModel), "RoutingFrozenSelectionV1": new(domain.RoutingFrozenSelection), "RoutingBudgetSnapshotV1": new(domain.RoutingBudgetSnapshot), "RoutingProbeLeaseV1": new(domain.RoutingProbeLease), "RoutingOpenIncidentV1": new(domain.RoutingOpenIncident), "RoutingHealthRecordV1": new(domain.RoutingHealthRecord), "RoutingHealthLockV1": new(domain.RoutingHealthLock), "RoutingHealthLockSetV1": new(domain.RoutingHealthLockSet), "RoutingAttemptBindingV1": new(domain.RoutingAttemptBinding), "RoutingAttemptBodyV1": new(domain.RoutingAttemptBody), "RoutingAttemptV1": new(domain.RoutingAttempt), "RoutingAttemptOriginalQueryV1": new(domain.RoutingAttemptOriginalQuery), "RoutingAttemptOriginalResultV1": new(domain.RoutingAttemptOriginalResult), "RoutingCoreZeroSendProofV1": new(domain.RoutingCoreZeroSendProof), "RoutingProviderReceiptProofV1": new(domain.RoutingProviderReceiptProof), "RoutingExecutionEvidenceV1": new(domain.RoutingExecutionEvidence), "RoutingExecutionEvidenceBodyV1": new(domain.RoutingExecutionEvidenceBody), "RoutingExecutionEvidenceReceiptV1": new(domain.RoutingExecutionEvidenceReceipt), "RoutingProviderCostObservationV1": new(domain.RoutingProviderCostObservation), "RoutingHealthEventV1": new(domain.RoutingHealthEvent), "RoutingAttemptCurrentV1": new(domain.RoutingAttemptCurrent), "RoutingAdmissionRequestV1": new(domain.RoutingAdmissionRequest), "RoutingProblemV1": new(domain.RoutingProblem), "RoutingAdmissionResultV1": new(domain.RoutingAdmissionResult), "RoutingReadinessFactV1": new(domain.RoutingReadinessFact), "RoutingDeploymentReferenceV1": new(domain.RoutingDeploymentReference), "RoutingProviderDeploymentV1": new(domain.RoutingProviderDeployment), "RoutingFailureSampleV1": new(domain.RoutingFailureSample),
	}
}

func TestRoutingTypesAllFortyPublishedShapesAndVariants(t *testing.T) {
	prototypes := routingTypePrototypes()
	if len(prototypes) != 40 {
		t.Fatal("canonical mapping inventory changed")
	}
	names := make([]string, 0, len(prototypes))
	for key := range prototypes {
		names = append(names, key)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	directory := filepath.Join("..", "..", "..", "..", "..", "contracts", "examples", "accepted")
	files, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	count := 0
	for _, entry := range files {
		if !strings.HasPrefix(entry.Name(), "Routing") {
			continue
		}
		for _, name := range names {
			if !strings.HasPrefix(entry.Name(), name) {
				continue
			}
			count++
			seen[name] = true
			t.Run(entry.Name(), func(t *testing.T) {
				value := reflect.New(reflect.TypeOf(prototypes[name]).Elem()).Interface()
				raw, err := os.ReadFile(filepath.Join(directory, entry.Name()))
				if err != nil {
					t.Fatal(err)
				}
				if err = json.Unmarshal(raw, value); err != nil {
					t.Fatal(err)
				}
				encoded, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				var before, after any
				_ = json.Unmarshal(raw, &before)
				_ = json.Unmarshal(encoded, &after)
				if !reflect.DeepEqual(before, after) {
					t.Fatal("published shape changed")
				}
			})
			break
		}
	}
	if len(seen) != 40 || count < 62 {
		t.Fatalf("published fixture coverage missing: %d types/%d fixtures", len(seen), count)
	}
}

func TestRoutingTypesConstructedValuesCannotEmitInvalidUnion(t *testing.T) {
	ready := routingTypeDecode[domain.RoutingReadinessFact](t, "RoutingReadinessFactV1Variant1")
	ready.HealthRevision = 0
	unknown := routingTypeDecode[domain.RoutingExecutionEvidence](t, "RoutingExecutionEvidenceV1Unknown")
	unknown.OutputState = "complete"
	health := routingTypeDecode[domain.RoutingHealthRecord](t, "RoutingHealthRecordV1")
	health.Revision = domain.MaxRoutingCounter + 1
	for _, value := range []any{ready, unknown, health, domain.RoutingExecutionProof{}} {
		if _, err := json.Marshal(value); err == nil {
			t.Fatal("invalid constructed union/counter emitted")
		}
	}
	valid := routingTypeDecode[domain.RoutingHealthRecord](t, "RoutingHealthRecordV1")
	valid.Revision = domain.MaxRoutingCounter
	if _, err := json.Marshal(valid); err != nil {
		t.Fatal("maximum safe counter rejected", err)
	}
}

func TestRoutingTypesAllPublishedRejectionsFailClosed(t *testing.T) {
	prototypes := routingTypePrototypes()
	names := make([]string, 0, len(prototypes))
	for key := range prototypes {
		names = append(names, key)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	directory := filepath.Join("..", "..", "..", "..", "..", "contracts", "examples", "rejected")
	files, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range files {
		if !strings.HasPrefix(entry.Name(), "Routing") {
			continue
		}
		matched := false
		for _, name := range names {
			if !strings.HasPrefix(entry.Name(), name) {
				continue
			}
			matched = true
			count++
			t.Run(entry.Name(), func(t *testing.T) {
				raw, err := os.ReadFile(filepath.Join(directory, entry.Name()))
				if err != nil {
					t.Fatal(err)
				}
				value := reflect.New(reflect.TypeOf(prototypes[name]).Elem()).Interface()
				if err = json.Unmarshal(raw, value); err == nil {
					t.Fatal("rejected canonical fixture adopted by direct typed decoder")
				}
			})
			break
		}
		if !matched {
			t.Fatal("unmapped routing rejection", entry.Name())
		}
	}
	if count != 264 {
		t.Fatalf("canonical rejection inventory changed: %d", count)
	}
}

func TestRoutingTypesEnumsRejectJoinedMembers(t *testing.T) {
	for _, row := range []struct {
		name        string
		raw         string
		target      any
		constructed any
	}{
		{"capability", `"ugc_text|ugc_tags"`, new(domain.RoutingAuthorCapability), domain.RoutingAuthorCapability("ugc_text|ugc_tags")},
		{"budget_kind", `"normal|extra"`, new(domain.RoutingBudgetKind), domain.RoutingBudgetKind("normal|extra")},
	} {
		t.Run(row.name, func(t *testing.T) {
			if err := json.Unmarshal([]byte(row.raw), row.target); err == nil {
				t.Error("joined enum members adopted by direct decode")
			}
			if _, err := json.Marshal(row.constructed); err == nil {
				t.Error("joined enum members emitted from constructed value")
			}
		})
	}
}

func TestRoutingTypesReusedS1LabelBounds(t *testing.T) {
	for _, row := range []struct{ name, field, value string }{{"blank_en", "en", ""}, {"overlong_zh", "zh", strings.Repeat("汉", 121)}, {"whitespace_en", "en", "\u2003"}} {
		t.Run(row.name, func(t *testing.T) {
			var object map[string]any
			if err := json.Unmarshal(routingTypeRaw(t, "RoutingRouteModelV1"), &object); err != nil {
				t.Fatal(err)
			}
			object["model"].(map[string]any)["label"].(map[string]any)[row.field] = row.value
			raw, err := json.Marshal(object)
			if err != nil {
				t.Fatal(err)
			}
			var value domain.RoutingRouteModel
			if err = json.Unmarshal(raw, &value); err == nil {
				t.Error("invalid reused S1 label adopted by direct decoder")
			}
			valid := routingTypeDecode[domain.RoutingRouteModel](t, "RoutingRouteModelV1")
			if row.field == "en" {
				valid.Model.Label.EN = row.value
			} else {
				valid.Model.Label.ZH = row.value
			}
			if _, err = json.Marshal(valid); err == nil {
				t.Error("invalid reused S1 label emitted from constructed DTO")
			}
		})
	}
	valid := routingTypeDecode[domain.RoutingRouteModel](t, "RoutingRouteModelV1")
	valid.Model.Label.EN = strings.Repeat("🌌", 120)
	valid.Model.Label.ZH = strings.Repeat("汉", 120)
	if _, err := json.Marshal(valid); err != nil {
		t.Fatal("valid scalar-count label boundary rejected", err)
	}
}
