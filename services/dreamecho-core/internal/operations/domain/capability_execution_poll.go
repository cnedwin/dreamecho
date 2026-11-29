package domain

import "time"

func validCapabilityProviderJobID(v string) bool {
	if len(v) < 16 || len(v) > 128 {
		return false
	}
	for _, c := range v {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// ProviderJob is written only from an observed create response. It cannot be
// synthesized from a timeout, URL, client input or an unsuccessful COMMIT.
type CapabilityProviderJob struct {
	OperationID            string    `json:"operationId"`
	PlanHash               string    `json:"planHash"`
	ModelIndex             uint32    `json:"modelIndex"`
	OriginalProviderCallID string    `json:"originalProviderCallId"`
	OriginalRequestHash    string    `json:"originalRequestHash"`
	ProviderJobID          string    `json:"providerJobId"`
	ObservationHash        string    `json:"observationHash"`
	RecordedAt             time.Time `json:"recordedAt"`
	MinIntervalMs          uint64    `json:"minIntervalMs"`
	Terminal               bool      `json:"terminal"`
}
type CapabilityPollHistory struct {
	ProviderCallID         string    `json:"providerCallId"`
	DispatchID             string    `json:"dispatchId"`
	ProviderIdempotencyKey string    `json:"providerIdempotencyKey"`
	RequestHash            string    `json:"requestHash"`
	OriginalProviderCallID string    `json:"originalProviderCallId"`
	ProviderJobID          string    `json:"providerJobId"`
	Sequence               uint32    `json:"sequence"`
	UpperBoundMinor        uint64    `json:"upperBoundMinor"`
	Execution              string    `json:"execution"` // consumed, unknown, observed, excluded
	EvidenceHash           string    `json:"evidenceHash,omitempty"`
	ConsumedAt             time.Time `json:"consumedAt"`
}
type CapabilityPollDecision struct {
	Sequence                        uint32
	ReservedSupplierUpperBoundMinor uint64
	RetainedUnknownLiabilityMinor   uint64
	NotBefore                       time.Time
}

// A poll is a separately billable actual call. It never authorizes a second
// creation, swaps provider/job/model, or consumes the fallback generation lane.
func DecideCapabilityPoll(p CapabilityProcurementPlan, planHash string, job CapabilityProviderJob, generation []CapabilityAttemptHistory, polls []CapabilityPollHistory, now time.Time) (CapabilityPollDecision, error) {
	var out CapabilityPollDecision
	if p.Validate() != nil || !validCapabilityProcurementHash(planHash) || job.PlanHash != planHash || !ValidPerformancePolicyID(job.OperationID, "perfop") || !ValidPerformancePolicyID(job.OriginalProviderCallID, "providercall") || !validCapabilityProcurementHash(job.OriginalRequestHash) || !validCapabilityProcurementHash(job.ObservationHash) || int(job.ModelIndex) >= len(p.Models) || !validCapabilityProviderJobID(job.ProviderJobID) || job.Terminal || job.RecordedAt.IsZero() || job.RecordedAt.After(now) || job.MinIntervalMs < 250 || job.MinIntervalMs > 60000 || !now.Before(p.DeadlineAt) || !now.Before(p.Models[job.ModelIndex].ValidUntil) {
		return out, ErrCapabilityFallbackUnproven
	}
	if len(generation) < 1 || len(generation) > 5 || p.Pool.ReadOnlyPollCallLimit == 0 || len(polls) >= int(p.Pool.ReadOnlyPollCallLimit) {
		return out, ErrCapabilityProcurementExhausted
	}
	calls, dispatches, keys := map[string]bool{}, map[string]bool{}, map[string]bool{}
	var spent, unknown uint64
	found := false
	for _, g := range generation {
		if !ValidPerformancePolicyID(g.ProviderCallID, "providercall") || !ValidPerformancePolicyID(g.DispatchID, "dispatch") || g.PlanHash != planHash || !validCapabilityProcurementHash(g.RequestHash) || !validCapabilityProcurementHash(g.EvidenceHash) || int(g.ModelIndex) >= len(p.Models) || calls[g.ProviderCallID] || dispatches[g.DispatchID] || keys[g.ProviderIdempotencyKey] || g.ProviderIdempotencyKey == "" || g.UpperBoundMinor != p.Models[g.ModelIndex].UpperBoundMinor || g.ConsumedAt.IsZero() || g.RecordedAt.Before(g.ConsumedAt) || g.RecordedAt.After(now) {
			return out, ErrCapabilityFallbackUnproven
		}
		calls[g.ProviderCallID] = true
		dispatches[g.DispatchID] = true
		keys[g.ProviderIdempotencyKey] = true
		if spent > p.Pool.UpperBoundMinor-g.UpperBoundMinor {
			return out, ErrCapabilityProcurementExhausted
		}
		spent += g.UpperBoundMinor
		switch g.Execution {
		case "complete":
			if g.ProviderCallID != job.OriginalProviderCallID || g.RequestHash != job.OriginalRequestHash || g.ModelIndex != job.ModelIndex || g.OutputState != "pending" || g.RecordedAt.After(job.RecordedAt) {
				return out, ErrCapabilityFallbackUnproven
			}
			found = true
			// Provider execution remains live until a terminal job observation; its
			// entire liability and physical slot remain reserved during polling.
			unknown += g.UpperBoundMinor
		case "unknown":
			unknown += g.UpperBoundMinor
		case "not_sent", "rejected_not_executed":
			if !validCapabilityProcurementHash(g.IndependentExclusionHash) || g.OutputState != "none" {
				return out, ErrCapabilityFallbackUnproven
			}
		default:
			return out, ErrCapabilityFallbackUnproven
		}
	}
	if !found {
		return out, ErrCapabilityFallbackUnproven
	}
	next := job.RecordedAt.Add(time.Duration(job.MinIntervalMs) * time.Millisecond)
	for i, poll := range polls {
		if !ValidPerformancePolicyID(poll.ProviderCallID, "providercall") || !ValidPerformancePolicyID(poll.DispatchID, "dispatch") || !validCapabilityProcurementHash(poll.RequestHash) || poll.ProviderIdempotencyKey == "" || calls[poll.ProviderCallID] || dispatches[poll.DispatchID] || keys[poll.ProviderIdempotencyKey] || poll.OriginalProviderCallID != job.OriginalProviderCallID || poll.ProviderJobID != job.ProviderJobID || poll.Sequence != uint32(i+1) || poll.UpperBoundMinor != p.Pool.ReadOnlyPollUpperBoundMinor || poll.ConsumedAt.Before(next) || poll.ConsumedAt.After(now) {
			return out, ErrCapabilityFallbackUnproven
		}
		calls[poll.ProviderCallID] = true
		dispatches[poll.DispatchID] = true
		keys[poll.ProviderIdempotencyKey] = true
		if spent > p.Pool.UpperBoundMinor-poll.UpperBoundMinor {
			return out, ErrCapabilityProcurementExhausted
		}
		spent += poll.UpperBoundMinor
		switch poll.Execution {
		case "consumed", "unknown":
			unknown += poll.UpperBoundMinor
		case "observed", "excluded":
			if !validCapabilityProcurementHash(poll.EvidenceHash) {
				return out, ErrCapabilityFallbackUnproven
			}
		default:
			return out, ErrCapabilityFallbackUnproven
		}
		next = poll.ConsumedAt.Add(time.Duration(job.MinIntervalMs) * time.Millisecond)
	}
	price := p.Pool.ReadOnlyPollUpperBoundMinor
	if spent > p.Pool.UpperBoundMinor-price || unknown > p.Pool.MaxUnknownLiabilityMinor || price > p.Pool.MaxUnknownLiabilityMinor-unknown {
		return out, ErrCapabilityProcurementExhausted
	}
	if now.Before(next) {
		return out, ErrRoutingDeadlineElapsed
	}
	return CapabilityPollDecision{Sequence: uint32(len(polls) + 1), ReservedSupplierUpperBoundMinor: spent + price, RetainedUnknownLiabilityMinor: unknown, NotBefore: next}, nil
}
