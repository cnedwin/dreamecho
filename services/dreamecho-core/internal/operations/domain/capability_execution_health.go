package domain

import "time"

// HealthIdentity deliberately includes the exact profile and capability. A
// speech failure cannot open text/image routing, nor cross tenant or region.
type CapabilityHealthIdentity struct {
	TenantID           string `json:"tenantId"`
	Region             string `json:"region"`
	Capability         string `json:"capability"`
	ProviderProfileKey string `json:"providerProfileKey"`
	DeploymentID       string `json:"deploymentId"`
}
type CapabilityHealthState struct {
	Identity            CapabilityHealthIdentity `json:"identity"`
	Revision            uint64                   `json:"revision"`
	Generation          uint64                   `json:"generation"`
	State               string                   `json:"state"`
	FailureTimes        []time.Time              `json:"failureTimes"`
	CooldownUntil       time.Time                `json:"cooldownUntil"`
	ProbeCallID         string                   `json:"probeCallId"`
	ProbeLeaseUntil     time.Time                `json:"probeLeaseUntil"`
	RateWindowStartedAt time.Time                `json:"rateWindowStartedAt"`
	RateCalls           uint32                   `json:"rateCalls"`
}

func (s CapabilityHealthState) valid() bool {
	if !ValidPerformancePolicyID(s.Identity.TenantID, "tenant") || s.Identity.Region == "" || !validCapabilityProcurementKey(s.Identity.ProviderProfileKey) || !ValidPerformancePolicyID(s.Identity.DeploymentID, "deployment") || s.Revision < 1 || s.Revision >= capabilityMaxCounter || s.Generation < 1 || s.Generation >= capabilityMaxCounter || len(s.FailureTimes) > 10 {
		return false
	}
	switch s.Identity.Capability {
	case "chat_text", "chat_tts", "story_image", "story_video", "ugc_text", "ugc_tags", "ugc_image", "ugc_video":
	default:
		return false
	}
	switch s.State {
	case "closed":
		return s.ProbeCallID == ""
	case "open":
		return s.ProbeCallID == "" && !s.CooldownUntil.IsZero()
	case "half_open", "probe_resolution_pending":
		return ValidPerformancePolicyID(s.ProbeCallID, "providercall") && !s.ProbeLeaseUntil.IsZero()
	default:
		return false
	}
}

// The caller locks the persisted row and checks its revision in the same
// transaction as actual dispatch consumption. Merely evaluating this reducer
// grants nothing. Expired probes stay occupied until independently resolved.
func ConsumeCapabilityHealth(s CapabilityHealthState, route PerformanceRouteV1, call string, maxPerMinute uint32, now time.Time) (CapabilityHealthState, error) {
	if !s.valid() || !validPerformanceRoute(route) || string(route.Capability) != s.Identity.Capability || !ValidPerformancePolicyID(call, "providercall") || maxPerMinute < 1 || maxPerMinute > 60000 || now.IsZero() {
		return s, ErrCapabilityFallbackUnproven
	}
	if s.State == "half_open" || s.State == "probe_resolution_pending" || s.State == "open" && now.Before(s.CooldownUntil) {
		return s, ErrCapabilityProcurementExhausted
	}
	if s.RateWindowStartedAt.After(now) {
		return s, ErrCapabilityFallbackUnproven
	}
	if s.RateWindowStartedAt.IsZero() || !now.Before(s.RateWindowStartedAt.Add(time.Minute)) {
		s.RateWindowStartedAt = now
		s.RateCalls = 0
	}
	if s.RateCalls >= maxPerMinute {
		return s, ErrCapabilityProcurementExhausted
	}
	s.RateCalls++
	s.Revision++
	if s.State == "open" {
		s.State = "half_open"
		s.ProbeCallID = call
		s.ProbeLeaseUntil = now.Add(time.Duration(route.HalfOpenLeaseSeconds) * time.Second)
	}
	return s, nil
}

// evidence is read from an immutable observation/exclusion, never an arbitrary
// runtime error. Unknown never marks success or releases a half-open slot.
func ResolveCapabilityHealth(s CapabilityHealthState, route PerformanceRouteV1, call, outcome, evidence string, now time.Time) (CapabilityHealthState, error) {
	if !s.valid() || !validPerformanceRoute(route) || string(route.Capability) != s.Identity.Capability || !ValidPerformancePolicyID(call, "providercall") || !validCapabilityProcurementHash(evidence) || now.IsZero() {
		return s, ErrCapabilityFallbackUnproven
	}
	probe := s.ProbeCallID == call
	switch outcome {
	case "unknown":
		if probe {
			s.State = "probe_resolution_pending"
			s.Revision++
			return s, nil
		}
		// Unknown transport can damage endpoint health while retaining all
		// execution/cost uncertainty. It is never a known-negative proof.
	case "success", "known_failure":
	default:
		return s, ErrCapabilityFallbackUnproven
	}
	// An unrelated success cannot resolve or overwrite somebody else's probe.
	if s.ProbeCallID != "" && !probe {
		return s, nil
	}
	s.Revision++
	if outcome == "success" {
		if probe {
			s.State = "closed"
			s.Generation++
			s.ProbeCallID = ""
			s.ProbeLeaseUntil = time.Time{}
			s.CooldownUntil = time.Time{}
			s.FailureTimes = nil
		}
		return s, nil
	}
	cutoff := now.Add(-time.Duration(route.FailureWindowSeconds) * time.Second)
	times := make([]time.Time, 0, 10)
	for _, at := range s.FailureTimes {
		if at.After(now) {
			return s, ErrCapabilityFallbackUnproven
		}
		if !at.Before(cutoff) {
			times = append(times, at)
		}
	}
	times = append(times, now)
	if len(times) > 10 {
		times = times[len(times)-10:]
	}
	s.FailureTimes = times
	if probe || uint64(len(times)) >= route.FailureThreshold {
		s.State = "open"
		s.Generation++
		s.CooldownUntil = now.Add(time.Duration(route.CooldownSeconds) * time.Second)
		s.ProbeCallID = ""
		s.ProbeLeaseUntil = time.Time{}
	}
	return s, nil
}
