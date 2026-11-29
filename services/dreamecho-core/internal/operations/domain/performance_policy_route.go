package domain

import "time"

// Health is supplied by the authoritative caller. These values neither acquire
// a probe lease nor update a breaker. Unknown health never admits a dispatch.
type PerformanceModelHealth struct {
	Known           bool
	State           string
	FailureCount    uint64
	WindowStartedAt time.Time
	LastFailureAt   time.Time
	CooldownUntil   time.Time
	ProbeLeaseUntil time.Time
}
type PerformanceCircuitDecision struct {
	Allow         bool
	ProbeRequired bool
	NextState     string
	CooldownUntil time.Time
}
type PerformanceAttemptEvidence struct {
	ModelKey      string
	Execution     string
	PartialOutput bool
}
type PerformanceSelectionRequest struct {
	// Purpose must be explicit: internal offers need not be customer-selectable.
	Purpose        string
	Capability     PerformanceCapabilityKey
	OfferKey       string
	ModeKey        *ExperienceModeKey
	ActiveModeKeys []ExperienceModeKey
	Health         map[string]PerformanceModelHealth
	StartedAt      time.Time
	Now            time.Time
	Deadline       time.Time
	Budget         DispatchBudget
	BudgetKind     string
	PriorAttempts  []PerformanceAttemptEvidence
}
type PerformanceRouteDecision struct {
	ModeKey               *ExperienceModeKey
	Offer                 PerformanceOfferV1
	Route                 PerformanceRouteV1
	Model                 PerformanceModelV1
	QuotaPolicies         []PerformanceQuotaPolicyV1
	BudgetKind            string
	AttemptNumber         uint64
	BackoffMs             uint64
	EffectiveDeadline     time.Time
	HalfOpenProbeRequired bool
}

func performanceBudgetAvailable(b DispatchBudget, kind string) error {
	if b.NormalUsed > 4 || b.ExtraUsed > 1 {
		return ErrPerformanceBudgetExhausted
	}
	switch kind {
	case "normal":
		if b.NormalUsed < 4 {
			return nil
		}
	case "extra":
		if b.ExtraUsed < 1 {
			return nil
		}
	}
	return ErrPerformanceBudgetExhausted
}

// CanPerformanceFallback never changes the original budget or converts sent /
// unknown execution to a new authorization. It is not a dispatch operation.
func CanPerformanceFallback(route PerformanceRouteV1, prior []PerformanceAttemptEvidence, budget DispatchBudget, kind string) error {
	if !validPerformanceRoute(route) || len(prior) == 0 || len(prior) >= 2 || uint64(len(prior)) >= route.KnownFailureMaxAttempts {
		return ErrPerformanceFallbackUnsafe
	}
	for _, attempt := range prior {
		if (attempt.ModelKey != route.PrimaryModelKey && !performanceContains(route.BackupModelKeys, attempt.ModelKey)) || attempt.PartialOutput || (attempt.Execution != "not_sent" && attempt.Execution != "rejected_not_executed") {
			return ErrPerformanceFallbackUnsafe
		}
	}
	return performanceBudgetAvailable(budget, kind)
}

// EvaluatePerformanceCircuit yields a future-routing decision only. A probe
// requires the caller to atomically claim/recheck the real Core lease before use.
func EvaluatePerformanceCircuit(route PerformanceRouteV1, h PerformanceModelHealth, now time.Time) (PerformanceCircuitDecision, error) {
	if !validPerformanceRoute(route) || now.IsZero() {
		return PerformanceCircuitDecision{}, ErrPerformancePolicyInvalid
	}
	if !h.Known {
		return PerformanceCircuitDecision{}, nil
	}
	if h.FailureCount > 9007199254740991 {
		return PerformanceCircuitDecision{}, ErrPerformancePolicyInvalid
	}
	if h.FailureCount > 0 && (h.WindowStartedAt.IsZero() || h.LastFailureAt.IsZero() || h.WindowStartedAt.After(h.LastFailureAt) || h.LastFailureAt.After(now)) {
		return PerformanceCircuitDecision{}, ErrPerformancePolicyInvalid
	}
	state, until := h.State, h.CooldownUntil
	switch state {
	case "closed":
		if h.FailureCount < route.FailureThreshold || now.Sub(h.WindowStartedAt) > time.Duration(route.FailureWindowSeconds)*time.Second {
			return PerformanceCircuitDecision{Allow: true, NextState: "closed"}, nil
		}
		state = "open"
		until = h.LastFailureAt.Add(time.Duration(route.CooldownSeconds) * time.Second)
	case "open":
		if until.IsZero() {
			return PerformanceCircuitDecision{}, ErrPerformancePolicyInvalid
		}
	case "half_open":
		if h.ProbeLeaseUntil.After(now) {
			return PerformanceCircuitDecision{NextState: "half_open"}, nil
		}
		return PerformanceCircuitDecision{Allow: true, ProbeRequired: true, NextState: "half_open"}, nil
	default:
		return PerformanceCircuitDecision{}, ErrPerformancePolicyInvalid
	}
	if state == "open" && now.Before(until) {
		return PerformanceCircuitDecision{NextState: "open", CooldownUntil: until}, nil
	}
	if h.ProbeLeaseUntil.After(now) {
		return PerformanceCircuitDecision{NextState: "half_open"}, nil
	}
	return PerformanceCircuitDecision{Allow: true, ProbeRequired: true, NextState: "half_open"}, nil
}

// SelectOfferRoute resolves a fixed logical offer to one physical model without
// I/O, clock reads, grants, quota reservation, cost booking or external calls.
func (p *PerformancePolicy) SelectOfferRoute(q PerformanceSelectionRequest) (PerformanceRouteDecision, error) {
	if p == nil || !validPerformanceCapability(q.Capability) || (q.Purpose != "customer" && q.Purpose != "internal") || q.StartedAt.IsZero() || q.Now.IsZero() || q.Deadline.IsZero() || q.Now.Before(q.StartedAt) {
		return PerformanceRouteDecision{}, ErrPerformancePolicyInvalid
	}
	if err := performanceBudgetAvailable(q.Budget, q.BudgetKind); err != nil {
		return PerformanceRouteDecision{}, err
	}
	if !performanceKeys(q.ActiveModeKeys, 3, validExperienceMode) {
		return PerformanceRouteDecision{}, ErrPerformanceModeUnavailable
	}
	var mode *ExperienceModeV1
	if q.ModeKey != nil {
		if !validExperienceMode(*q.ModeKey) || !performanceContains(q.ActiveModeKeys, *q.ModeKey) {
			return PerformanceRouteDecision{}, ErrPerformanceModeUnavailable
		}
		for i := range p.definition.Modes {
			m := &p.definition.Modes[i]
			if m.Key == *q.ModeKey && m.Enabled {
				mode = m
				break
			}
		}
		if mode == nil {
			return PerformanceRouteDecision{}, ErrPerformanceModeUnavailable
		}
	}
	if (q.Capability == PerformanceChatText || q.Capability == PerformanceChatTTS) && mode == nil {
		return PerformanceRouteDecision{}, ErrPerformanceModeUnavailable
	}
	key := q.OfferKey
	if key == "" && mode != nil {
		var def *string
		if q.Capability == PerformanceChatText {
			def = mode.DefaultTextOfferKey
		} else if q.Capability == PerformanceChatTTS {
			def = mode.DefaultTtsOfferKey
		}
		if def != nil {
			key = *def
		}
	}
	var offer *PerformanceOfferV1
	for i := range p.definition.Offers {
		if p.definition.Offers[i].Key == key {
			offer = &p.definition.Offers[i]
			break
		}
	}
	if offer == nil || !offer.Enabled || offer.Capability != q.Capability || (q.Purpose == "customer" && !offer.UserSelectable) {
		return PerformanceRouteDecision{}, ErrPerformanceOfferUnavailable
	}
	if mode != nil {
		if q.Capability == PerformanceChatText && !performanceContains(mode.TextOfferKeys, key) || q.Capability == PerformanceChatTTS && !performanceContains(mode.TtsOfferKeys, key) {
			return PerformanceRouteDecision{}, ErrPerformanceOfferUnavailable
		}
	}
	if len(offer.RequiredModeKeys) > 0 {
		allowed := false
		for _, m := range offer.RequiredModeKeys {
			if performanceContains(q.ActiveModeKeys, m) {
				for _, configured := range p.definition.Modes {
					if configured.Key == m && configured.Enabled {
						allowed = true
					}
				}
			}
		}
		if !allowed {
			return PerformanceRouteDecision{}, ErrPerformanceModeUnavailable
		}
	}
	var route PerformanceRouteV1
	for _, r := range p.definition.Routes {
		if r.Key == offer.RouteKey {
			route = r
			break
		}
	}
	deadline := q.StartedAt.Add(time.Duration(route.OperationDeadlineMs) * time.Millisecond)
	if q.Deadline.Before(deadline) {
		deadline = q.Deadline
	}
	if !q.Now.Before(deadline) {
		return PerformanceRouteDecision{}, ErrPerformanceRouteUnavailable
	}
	keys := append([]string{route.PrimaryModelKey}, route.BackupModelKeys...)
	used := map[string]bool{}
	if len(q.PriorAttempts) > 0 {
		if err := CanPerformanceFallback(route, q.PriorAttempts, q.Budget, q.BudgetKind); err != nil {
			return PerformanceRouteDecision{}, err
		}
		for _, attempt := range q.PriorAttempts {
			if used[attempt.ModelKey] || !performanceContains(keys, attempt.ModelKey) {
				return PerformanceRouteDecision{}, ErrPerformanceFallbackUnsafe
			}
			used[attempt.ModelKey] = true
		}
	}
	backoff := uint64(0)
	if len(q.PriorAttempts) > 0 {
		backoff = route.RetryBackoffMs
	}
	for _, modelKey := range keys {
		if used[modelKey] {
			continue
		}
		var model PerformanceModelV1
		for _, m := range p.definition.Models {
			if m.Key == modelKey {
				model = m
				break
			}
		}
		if !model.Enabled {
			continue
		}
		health, err := EvaluatePerformanceCircuit(route, q.Health[modelKey], q.Now)
		if err != nil || !health.Allow {
			continue
		}
		needed := time.Duration(backoff+model.RequestTimeoutMs) * time.Millisecond
		if needed > deadline.Sub(q.Now) {
			continue
		}
		quotas := []PerformanceQuotaPolicyV1{}
		for _, quotaKey := range offer.QuotaPolicyKeys {
			for _, policy := range p.definition.QuotaPolicies {
				if policy.Key == quotaKey && performanceQuotaApplies(policy, q.Capability, q.ModeKey, offer.Key) {
					quotas = append(quotas, clonePerformanceQuota(policy))
				}
			}
		}
		return PerformanceRouteDecision{ModeKey: clonePerformancePointer(q.ModeKey), Offer: clonePerformanceOffer(*offer), Route: clonePerformanceRoute(route), Model: model, QuotaPolicies: quotas, BudgetKind: q.BudgetKind, AttemptNumber: uint64(len(q.PriorAttempts)) + 1, BackoffMs: backoff, EffectiveDeadline: deadline, HalfOpenProbeRequired: health.ProbeRequired}, nil
	}
	return PerformanceRouteDecision{}, ErrPerformanceRouteUnavailable
}
