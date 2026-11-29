package domain

import (
	"strings"
	"testing"
	"time"
)

func TestCapabilityHealthExpiredProbeCannotReopen(t *testing.T) {
	p, h, now := procurementFixture()
	call := "de_providercall_" + strings.Repeat("0", 26)
	s := CapabilityHealthState{Identity: CapabilityHealthIdentity{TenantID: "de_tenant_" + strings.Repeat("0", 26), Region: "test-region", Capability: p.Capability, ProviderProfileKey: p.Models[0].ProviderProfileKey, DeploymentID: p.Models[0].DeploymentID}, Revision: 1, Generation: 1, State: "open", CooldownUntil: now.Add(-time.Second)}
	v, e := ConsumeCapabilityHealth(s, p.CircuitPolicy, call, 10, now)
	if e != nil || v.State != "half_open" || v.ProbeCallID != call {
		t.Fatalf("probe not claimed: %+v %v", v, e)
	}
	v, e = ResolveCapabilityHealth(v, p.CircuitPolicy, call, "unknown", h, now)
	if e != nil || v.State != "probe_resolution_pending" {
		t.Fatalf("unknown probe not retained: %+v %v", v, e)
	}
	if _, e = ConsumeCapabilityHealth(v, p.CircuitPolicy, "de_providercall_"+strings.Repeat("1", 26), 10, now.Add(time.Hour)); e == nil {
		t.Fatal("expiry recycled a consumed unknown probe")
	}
	v, e = ResolveCapabilityHealth(v, p.CircuitPolicy, call, "success", h, now.Add(time.Hour))
	if e != nil || v.State != "closed" || v.Generation != 2 {
		t.Fatalf("actual probe resolution did not close: %+v %v", v, e)
	}
}
func TestCapabilityHealthRateAndCapabilityIsolation(t *testing.T) {
	p, _, now := procurementFixture()
	s := CapabilityHealthState{Identity: CapabilityHealthIdentity{TenantID: "de_tenant_" + strings.Repeat("0", 26), Region: "test-region", Capability: p.Capability, ProviderProfileKey: p.Models[0].ProviderProfileKey, DeploymentID: p.Models[0].DeploymentID}, Revision: 1, Generation: 1, State: "closed"}
	call := "de_providercall_" + strings.Repeat("0", 26)
	v, e := ConsumeCapabilityHealth(s, p.CircuitPolicy, call, 1, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ConsumeCapabilityHealth(v, p.CircuitPolicy, call, 1, now.Add(time.Second)); e == nil {
		t.Fatal("rate bound ignored")
	}
	if _, e = ConsumeCapabilityHealth(v, p.CircuitPolicy, call, 1, now.Add(time.Minute)); e != nil {
		t.Fatal(e)
	}
	s.Identity.Capability = "story_image"
	if _, e = ConsumeCapabilityHealth(s, p.CircuitPolicy, call, 1, now); e == nil {
		t.Fatal("health crossed capability boundary")
	}
}
