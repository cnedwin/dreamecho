package domain

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestProcurementUnionRejectsMixedAndUnknownBranches(t *testing.T) {
	for _, raw := range []string{
		`null`, `{}`, `{"kind":"other"}`,
		`{"kind":"world_actor_cast","pool":{}}`,
		`{"kind":"capability_execution","actors":[]}`,
	} {
		var p PerformanceQuoteProcurement
		if json.Unmarshal([]byte(raw), &p) == nil {
			t.Fatalf("accepted non-closed union: %s", raw)
		}
	}
	_, err := json.Marshal(PerformanceQuoteProcurement{
		Capability: &CapabilityProcurementTerms{Kind: "capability_execution"},
		ActorCast:  &ActorPrivateCastProcurementTerms{Kind: "world_actor_cast"},
	})
	if err == nil {
		t.Fatal("mixed branches encoded")
	}
}

func TestLegacyQuoteTermsDoNotGainVersionOrProcurementFields(t *testing.T) {
	// Exact wire field sets matter to existing immutable terms hashes. A new
	// implementation must not turn an absent optional field into JSON null.
	raw, err := json.Marshal(PerformanceQuoteTerms{})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 7 {
		t.Fatalf("legacy terms changed: %s", raw)
	}
	if _, ok := fields["schemaVersion"]; ok {
		t.Fatal("legacy terms gained schemaVersion")
	}
	if _, ok := fields["procurement"]; ok {
		t.Fatal("legacy terms gained procurement")
	}
}

func TestProcurementRoundTripPreservesCompleteStageBudget(t *testing.T) {
	p := PerformanceQuoteProcurement{ActorCast: &ActorPrivateCastProcurementTerms{
		Kind: "world_actor_cast", SchemaVersion: "1", SupplierPoolMinor: 23,
		Actors: []ActorPrivateCastMember{{Stages: []ActorPrivateStagePlan{{SupplierUpperBoundMinor: 23}}}},
	}}
	before, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var decoded PerformanceQuoteProcurement
	if err = json.Unmarshal(before, &decoded); err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(decoded)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("procurement commitment changed: %v", err)
	}
	decoded.ActorCast.Actors[0].Stages[0].SupplierUpperBoundMinor++
	changed, _ := json.Marshal(decoded)
	if bytes.Equal(before, changed) {
		t.Fatal("changed supplier ceiling disappeared from committed terms")
	}
}
