package domain

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestCustomerPerformanceProjectionOmitsPrivateConfigurationAndKeepsThreeModes(t *testing.T) {
	policy := performanceValid(t, performanceFixture())
	catalog, err := ProjectCustomerPerformanceCatalog(policy)
	if err != nil || catalog.Kind != "configured" || len(catalog.Modes) != 3 || len(catalog.Offers) != 6 {
		t.Fatalf("projection: %+v %v", catalog, err)
	}
	if catalog.Availability.Execution != "not_configured" || catalog.Availability.Payments != "not_configured" {
		t.Fatal("invented execution/payment availability")
	}
}

func TestCustomerPerformanceProjectionPrivateChangesDoNotChangePublicBytes(t *testing.T) {
	d := performanceFixture()
	first := performanceValid(t, d)
	a, e := ProjectCustomerPerformanceCatalog(first)
	if e != nil {
		t.Fatal(e)
	}
	before, _ := json.Marshal(a)
	d.Models[0].ProviderModelKey = "private/vendor-secret"
	d.Models[0].ProviderCostUpperBound = "123"
	d.Routes[0].FailureThreshold = 9
	b, e := ProjectCustomerPerformanceCatalog(performanceValid(t, d))
	if e != nil {
		t.Fatal(e)
	}
	after, _ := json.Marshal(b)
	if !bytes.Equal(before, after) {
		t.Fatal("private physical configuration leaked into public projection")
	}
	if bytes.Contains(before, []byte("provider")) || bytes.Contains(before, []byte("quotaPolicies")) || bytes.Contains(before, []byte("routeKey")) {
		t.Fatal("private field leaked")
	}
	a.Modes[0].TextOfferKeys[0] = "mutated"
	a.Offers[0].RequiredModeKeys = append(a.Offers[0].RequiredModeKeys, ExperienceSoulMate)
	again, _ := ProjectCustomerPerformanceCatalog(first)
	stable, _ := json.Marshal(again)
	if !bytes.Equal(before, stable) {
		t.Fatal("projection shares policy storage")
	}
}

func TestCustomerPerformanceProjectionHidesDisabledAndInternalOffersAndNullsDefaults(t *testing.T) {
	d := performanceFixture()
	d.Offers[0].UserSelectable = false
	p := performanceValid(t, d)
	c, e := ProjectCustomerPerformanceCatalog(p)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Offers) != 5 || c.Modes[0].DefaultTextOfferKey != nil || len(c.Modes[0].TextOfferKeys) != 0 {
		t.Fatalf("hidden default %+v", c.Modes[0])
	}
	raw, _ := json.Marshal(UnconfiguredCustomerPerformanceCatalog())
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 3 {
		t.Fatalf("unconfigured closed shape %s", raw)
	}
}
