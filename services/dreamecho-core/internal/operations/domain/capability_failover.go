package domain

import (
	"errors"
	"strings"
	"time"
)

var ErrCapabilityProcurementInvalid = errors.New("invalid frozen capability procurement")
var ErrCapabilityProcurementExhausted = errors.New("frozen capability procurement budget exhausted")
var ErrCapabilityFallbackUnproven = errors.New("capability fallback requires current independent evidence")

const capabilityMaxCounter uint64 = 9007199254740991

// These values are immutable procurement limits, never actual supplier costs,
// wallet balances, financial receipts or permission to send a provider request.
type CapabilityProcurementPool struct {
	Currency                    string `json:"currency"`
	MinorExponent               uint32 `json:"minorExponent"`
	UpperBoundMinor             uint64 `json:"upperBoundMinor"`
	MaxUnknownLiabilityMinor    uint64 `json:"maxUnknownLiabilityMinor"`
	NormalCallLimit             uint32 `json:"normalCallLimit"`
	ExtraCallLimit              uint32 `json:"extraCallLimit"`
	ExplicitBackupConsent       bool   `json:"explicitBackupConsent"`
	NoAdditionalUserCharge      bool   `json:"noAdditionalUserCharge"`
	ReadOnlyPollCallLimit       uint32 `json:"readOnlyPollCallLimit"`
	ReadOnlyPollUpperBoundMinor uint64 `json:"readOnlyPollUpperBoundMinor"`
}
type CapabilityProcurementModel struct {
	LogicalModelKey          string    `json:"logicalModelKey"`
	ProviderIdentity         string    `json:"providerIdentity"`
	ProviderProfileKey       string    `json:"providerProfileKey"`
	ProviderModelKey         string    `json:"providerModelKey"`
	DeploymentID             string    `json:"deploymentId"`
	DeploymentRevision       uint64    `json:"deploymentRevision"`
	ConfigurationHash        string    `json:"configurationHash"`
	PhysicalBindingHash      string    `json:"physicalBindingHash"`
	UpperBoundMinor          uint64    `json:"upperBoundMinor"`
	SupplierCurrency         string    `json:"supplierCurrency"`
	MinorExponent            uint32    `json:"minorExponent"`
	OutputRightsEvidenceHash string    `json:"outputRightsEvidenceHash"`
	ValidUntil               time.Time `json:"validUntil"`
}
type CapabilityProcurementPlan struct {
	SchemaVersion           string                       `json:"schemaVersion"`
	QuoteID                 string                       `json:"quoteId"`
	QuoteContentHash        string                       `json:"quoteContentHash"`
	OwnerScopeHash          string                       `json:"ownerScopeHash"`
	InputHash               string                       `json:"inputHash"`
	Capability              string                       `json:"capability"`
	RequiredRole            string                       `json:"requiredRole"`
	PolicyHash              string                       `json:"policyHash"`
	CircuitPolicy           PerformanceRouteV1           `json:"circuitPolicy"`
	UserChargeUnits         string                       `json:"userChargeUnits"`
	Pool                    CapabilityProcurementPool    `json:"pool"`
	Models                  []CapabilityProcurementModel `json:"models"`
	KnownFailureMaxAttempts uint32                       `json:"knownFailureMaxAttempts"`
	RetryBackoffMs          uint32                       `json:"retryBackoffMs"`
	DeadlineAt              time.Time                    `json:"deadlineAt"`
	ValidUntil              time.Time                    `json:"validUntil"`
}

// Evidence is reconstructed from the same original operation and immutable
// dispatch/observation. A timeout or a model result cannot mint this proof.
type CapabilityAttemptHistory struct {
	AttemptID                string
	DispatchID               string
	ProviderCallID           string
	ProviderIdempotencyKey   string
	RequestHash              string
	PlanHash                 string
	ModelIndex               uint32
	BudgetKind               string
	Execution                string // not_sent, rejected_not_executed, complete, unknown
	OutputState              string // none, partial, complete
	EvidenceHash             string
	IndependentExclusionHash string
	UpperBoundMinor          uint64
	ConsumedAt               time.Time
	RecordedAt               time.Time
}
type CapabilityFallbackDecision struct {
	ModelIndex                      uint32
	BudgetKind                      string
	AttemptNumber                   uint32
	ReservedSupplierUpperBoundMinor uint64
	RetainedUnknownLiabilityMinor   uint64
	NotBefore                       time.Time
}

func validCapabilityProcurementKey(value string) bool {
	if len(value) < 1 || len(value) > 64 || value[0] < 'a' || value[0] > 'z' {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}
func validCapabilityProcurementHash(value string) bool {
	if len(value) != 71 || !strings.HasPrefix(value, "sha256:") {
		return false
	}
	for _, c := range value[7:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func validCapabilityProcurementCurrency(value string) bool {
	if len(value) < 3 || len(value) > 8 {
		return false
	}
	for _, c := range value {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}
func (p CapabilityProcurementPlan) Validate() error {
	if p.SchemaVersion != "2" || !ValidPerformancePolicyID(p.QuoteID, "perfquote") || !validCapabilityProcurementHash(p.QuoteContentHash) || !validCapabilityProcurementHash(p.OwnerScopeHash) || !validCapabilityProcurementHash(p.InputHash) || !validCapabilityProcurementHash(p.PolicyHash) || p.UserChargeUnits == "" || len(p.UserChargeUnits) > 18 || p.UserChargeUnits != "0" && p.UserChargeUnits[0] == '0' {
		return ErrCapabilityProcurementInvalid
	}
	for _, c := range p.UserChargeUnits {
		if c < '0' || c > '9' {
			return ErrCapabilityProcurementInvalid
		}
	}
	switch p.Capability {
	case "chat_text", "chat_tts", "story_image", "story_video":
		if p.RequiredRole != "PLAYER" {
			return ErrCapabilityProcurementInvalid
		}
	case "ugc_text", "ugc_tags", "ugc_image", "ugc_video":
		if p.RequiredRole != "AUTHOR" {
			return ErrCapabilityProcurementInvalid
		}
	default:
		return ErrCapabilityProcurementInvalid
	}
	pool := p.Pool
	if !validPerformanceRoute(p.CircuitPolicy) || string(p.CircuitPolicy.Capability) != p.Capability || p.KnownFailureMaxAttempts != uint32(p.CircuitPolicy.KnownFailureMaxAttempts) || p.RetryBackoffMs != uint32(p.CircuitPolicy.RetryBackoffMs) || len(p.Models) > len(p.CircuitPolicy.BackupModelKeys)+1 {
		return ErrCapabilityProcurementInvalid
	}
	if !pool.NoAdditionalUserCharge || !validCapabilityProcurementCurrency(pool.Currency) || pool.MinorExponent > 9 || pool.UpperBoundMinor < 1 || pool.UpperBoundMinor > capabilityMaxCounter || pool.MaxUnknownLiabilityMinor > pool.UpperBoundMinor || pool.NormalCallLimit < 1 || pool.NormalCallLimit > 4 || pool.ExtraCallLimit > 1 || pool.ReadOnlyPollCallLimit > 32 || pool.ReadOnlyPollUpperBoundMinor > pool.UpperBoundMinor || p.KnownFailureMaxAttempts < 1 || p.KnownFailureMaxAttempts > 2 || p.RetryBackoffMs > 30000 || len(p.Models) < 1 || len(p.Models) > 3 || p.ValidUntil.IsZero() || p.DeadlineAt.IsZero() {
		return ErrCapabilityProcurementInvalid
	}
	if pool.ReadOnlyPollCallLimit == 0 && pool.ReadOnlyPollUpperBoundMinor != 0 || pool.ReadOnlyPollCallLimit > 0 && pool.ReadOnlyPollUpperBoundMinor == 0 {
		return ErrCapabilityProcurementInvalid
	}
	if pool.ReadOnlyPollUpperBoundMinor > capabilityMaxCounter/uint64(max(pool.ReadOnlyPollCallLimit, 1)) {
		return ErrCapabilityProcurementInvalid
	}
	pollAllowance := uint64(pool.ReadOnlyPollCallLimit) * pool.ReadOnlyPollUpperBoundMinor
	if pollAllowance > pool.UpperBoundMinor || pollAllowance > pool.MaxUnknownLiabilityMinor {
		return ErrCapabilityProcurementInvalid
	}
	if !pool.ExplicitBackupConsent && (len(p.Models) != 1 || pool.NormalCallLimit != 1 || pool.ExtraCallLimit != 0 || p.Models[0].UpperBoundMinor > capabilityMaxCounter-pollAllowance || pool.MaxUnknownLiabilityMinor != p.Models[0].UpperBoundMinor+pollAllowance) {
		return ErrCapabilityProcurementInvalid
	}
	if pool.ExtraCallLimit > 0 && pool.MaxUnknownLiabilityMinor < 1 {
		return ErrCapabilityProcurementInvalid
	}
	seen := map[string]bool{}
	actualModels := map[string]bool{}
	for index, m := range p.Models {
		actualKey := m.ProviderIdentity + "\x00" + m.ProviderProfileKey + "\x00" + m.ProviderModelKey
		if index == 0 && m.LogicalModelKey != p.CircuitPolicy.PrimaryModelKey || index > 0 && m.LogicalModelKey != p.CircuitPolicy.BackupModelKeys[index-1] || actualModels[actualKey] {
			return ErrCapabilityProcurementInvalid
		}
		actualModels[actualKey] = true
		if !validCapabilityProcurementKey(m.LogicalModelKey) || !validCapabilityProcurementKey(m.ProviderProfileKey) || len(m.ProviderIdentity) < 1 || len(m.ProviderIdentity) > 256 || len(m.ProviderModelKey) < 1 || len(m.ProviderModelKey) > 256 || strings.ContainsAny(m.ProviderModelKey, "\r\n\x00") || !ValidPerformancePolicyID(m.DeploymentID, "deployment") || m.DeploymentRevision < 1 || m.DeploymentRevision > capabilityMaxCounter || !validCapabilityProcurementHash(m.ConfigurationHash) || !validCapabilityProcurementHash(m.PhysicalBindingHash) || m.UpperBoundMinor < 1 || m.UpperBoundMinor > pool.UpperBoundMinor || m.ValidUntil.IsZero() || seen[m.LogicalModelKey] {
			return ErrCapabilityProcurementInvalid
		}
		if m.SupplierCurrency != pool.Currency || m.MinorExponent != pool.MinorExponent || !validCapabilityProcurementHash(m.OutputRightsEvidenceHash) {
			return ErrCapabilityProcurementInvalid
		}
		seen[m.LogicalModelKey] = true
	}
	return nil
}

// A consumed half-open probe is never recycled from its wall-clock expiry.
// The store must resolve it with actual evidence and advance the row generation.
type CapabilityCircuitWitness struct {
	ModelIndex    uint32
	Revision      uint64
	Generation    uint64
	State         string
	CooldownUntil time.Time
	ProbeID       string
}

func DecideCapabilityProcurementWithHealth(p CapabilityProcurementPlan, planHash string, history []CapabilityAttemptHistory, health []CapabilityCircuitWitness, now time.Time) (CapabilityFallbackDecision, error) {
	if len(health) != len(p.Models) {
		return CapabilityFallbackDecision{}, ErrCapabilityFallbackUnproven
	}
	eligible := map[uint32]bool{}
	seen := map[uint32]bool{}
	for _, state := range health {
		if int(state.ModelIndex) >= len(p.Models) || state.Revision < 1 || state.Revision > capabilityMaxCounter || state.Generation < 1 || state.Generation > capabilityMaxCounter || seen[state.ModelIndex] {
			return CapabilityFallbackDecision{}, ErrCapabilityFallbackUnproven
		}
		seen[state.ModelIndex] = true
		switch state.State {
		case "closed":
			if state.ProbeID != "" {
				return CapabilityFallbackDecision{}, ErrCapabilityFallbackUnproven
			}
			eligible[state.ModelIndex] = true
		case "open":
			if state.CooldownUntil.IsZero() || state.ProbeID != "" {
				return CapabilityFallbackDecision{}, ErrCapabilityFallbackUnproven
			}
			eligible[state.ModelIndex] = !now.Before(state.CooldownUntil)
		case "half_open", "probe_resolution_pending":
			eligible[state.ModelIndex] = false
		default:
			return CapabilityFallbackDecision{}, ErrCapabilityFallbackUnproven
		}
	}
	return decideCapabilityProcurement(p, planHash, history, eligible, now)
}

// DecideCapabilityProcurement is pure policy evaluation. Callers must atomically
// lock the actual original, current source/writer, pool, health, rate and root
// capacity, independently verify every proof, then consume a fresh dispatch.
// No return value from this function is a send authorization.
func DecideCapabilityProcurement(p CapabilityProcurementPlan, planHash string, history []CapabilityAttemptHistory, now time.Time) (CapabilityFallbackDecision, error) {
	return decideCapabilityProcurement(p, planHash, history, nil, now)
}
func decideCapabilityProcurement(p CapabilityProcurementPlan, planHash string, history []CapabilityAttemptHistory, eligible map[uint32]bool, now time.Time) (CapabilityFallbackDecision, error) {
	var out CapabilityFallbackDecision
	if p.Validate() != nil || !validCapabilityProcurementHash(planHash) || now.IsZero() || !now.Before(p.ValidUntil) || !now.Before(p.DeadlineAt) {
		return out, ErrCapabilityProcurementInvalid
	}
	if len(history) > 5 {
		return out, ErrCapabilityProcurementInvalid
	}
	var normal, extra uint32
	var liability, unknown uint64
	seenAttempt, seenDispatch, seenCall, seenKey := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	attemptsByModel := map[uint32]uint32{}
	notBefore := now
	unknownSeen := false
	for _, a := range history {
		if !ValidPerformancePolicyID(a.AttemptID, "routeattempt") || !ValidPerformancePolicyID(a.DispatchID, "dispatch") || !ValidPerformancePolicyID(a.ProviderCallID, "providercall") || a.ProviderIdempotencyKey == "" || len(a.ProviderIdempotencyKey) > 128 || !validCapabilityProcurementHash(a.RequestHash) || a.PlanHash != planHash || !validCapabilityProcurementHash(a.EvidenceHash) || int(a.ModelIndex) >= len(p.Models) || seenAttempt[a.AttemptID] || seenDispatch[a.DispatchID] || seenCall[a.ProviderCallID] || seenKey[a.ProviderIdempotencyKey] || a.UpperBoundMinor != p.Models[a.ModelIndex].UpperBoundMinor || a.ConsumedAt.IsZero() || a.RecordedAt.Before(a.ConsumedAt) || a.RecordedAt.After(now) {
			return out, ErrCapabilityFallbackUnproven
		}
		seenAttempt[a.AttemptID] = true
		seenDispatch[a.DispatchID] = true
		seenCall[a.ProviderCallID] = true
		seenKey[a.ProviderIdempotencyKey] = true
		attemptsByModel[a.ModelIndex]++
		switch a.BudgetKind {
		case "normal":
			normal++
		case "extra":
			extra++
		default:
			return out, ErrCapabilityFallbackUnproven
		}
		if liability > capabilityMaxCounter-a.UpperBoundMinor {
			return out, ErrCapabilityProcurementExhausted
		}
		liability += a.UpperBoundMinor
		switch a.Execution {
		case "not_sent", "rejected_not_executed":
			if a.OutputState != "none" || !validCapabilityProcurementHash(a.IndependentExclusionHash) {
				return out, ErrCapabilityFallbackUnproven
			}
		case "unknown":
			if a.IndependentExclusionHash != "" || (a.OutputState != "none" && a.OutputState != "partial") {
				return out, ErrCapabilityFallbackUnproven
			}
			unknownSeen = true
			unknown += a.UpperBoundMinor
		case "complete":
			return out, ErrCapabilityFallbackUnproven // existing output is recovered, never repurchased
		default:
			return out, ErrCapabilityFallbackUnproven
		}
		next := a.RecordedAt.Add(time.Duration(p.RetryBackoffMs) * time.Millisecond)
		if next.After(notBefore) {
			notBefore = next
		}
	}
	if normal > p.Pool.NormalCallLimit || extra > p.Pool.ExtraCallLimit || liability > p.Pool.UpperBoundMinor || unknown > p.Pool.MaxUnknownLiabilityMinor && len(history) > 0 {
		return out, ErrCapabilityProcurementExhausted
	}
	kind := "normal"
	if unknownSeen {
		kind = "extra"
		if !p.Pool.ExplicitBackupConsent || extra >= p.Pool.ExtraCallLimit {
			return out, ErrCapabilityFallbackUnproven
		}
	} else if normal >= p.Pool.NormalCallLimit {
		return out, ErrCapabilityProcurementExhausted
	}
	if len(history) > 0 && !p.Pool.ExplicitBackupConsent {
		return out, ErrCapabilityFallbackUnproven
	}
	if now.Before(notBefore) {
		return out, ErrRoutingDeadlineElapsed
	}
	for index, m := range p.Models {
		if eligible != nil && !eligible[uint32(index)] {
			continue
		}
		if !now.Before(m.ValidUntil) || attemptsByModel[uint32(index)] >= p.KnownFailureMaxAttempts {
			continue
		}
		if unknownSeen {
			used := false
			for _, a := range history {
				if a.ModelIndex == uint32(index) {
					used = true
				}
			}
			if used {
				continue
			}
		}
		if liability > p.Pool.UpperBoundMinor-m.UpperBoundMinor {
			continue
		}
		// Every newly sent call may itself become unknown. Freeze its maximum
		// responsibility before sending, while retaining all earlier uncertainty.
		if m.UpperBoundMinor > p.Pool.MaxUnknownLiabilityMinor-unknown {
			continue
		}
		return CapabilityFallbackDecision{ModelIndex: uint32(index), BudgetKind: kind, AttemptNumber: uint32(len(history)) + 1, ReservedSupplierUpperBoundMinor: liability + m.UpperBoundMinor, RetainedUnknownLiabilityMinor: unknown, NotBefore: notBefore}, nil
	}
	return out, ErrCapabilityProcurementExhausted
}
