package domain

import (
	"errors"
	"strings"
	"time"
)

var ErrBudgetExhausted = errors.New("turn-wide dispatch budget exhausted")
var ErrDispatchConsumed = errors.New("dispatch authorization already consumed")

type DispatchPool string

const (
	NormalPool DispatchPool = "normal"
	ExtraPool  DispatchPool = "extra"
)

type BudgetSnapshot struct {
	Identity                                                        Identity
	NormalLimit, ExtraLimit, NormalConsumed, ExtraConsumed, Version uint64
}
type Budget struct{ value BudgetSnapshot }

func NewBudget(identity Identity, normalLimit, extraLimit uint64) (Budget, error) {
	return RestoreBudget(BudgetSnapshot{Identity: identity, NormalLimit: normalLimit, ExtraLimit: extraLimit})
}
func RestoreBudget(v BudgetSnapshot) (Budget, error) {
	if v.Identity.Validate() != nil || v.NormalLimit > 4 || v.ExtraLimit > 1 || v.NormalConsumed > v.NormalLimit || v.ExtraConsumed > v.ExtraLimit || !bounded(v.Version) {
		return Budget{}, ErrInvalid
	}
	return Budget{v}, nil
}
func (b Budget) Snapshot() BudgetSnapshot { return b.value }
func (b Budget) consume(pool DispatchPool) (Budget, error) {
	if _, e := RestoreBudget(b.value); e != nil {
		return Budget{}, e
	}
	v := b.value
	switch pool {
	case NormalPool:
		if v.NormalConsumed >= v.NormalLimit {
			return Budget{}, ErrBudgetExhausted
		}
		v.NormalConsumed++
	case ExtraPool:
		if v.ExtraConsumed >= v.ExtraLimit {
			return Budget{}, ErrBudgetExhausted
		}
		v.ExtraConsumed++
	default:
		return Budget{}, ErrInvalid
	}
	if v.Version == MaxSafeCounter {
		return Budget{}, ErrOverflow
	}
	v.Version++
	return Budget{v}, nil
}

type DispatchStatus string

const (
	DispatchAuthorized DispatchStatus = "authorized"
	DispatchSent       DispatchStatus = "sent"
	DispatchUnknown    DispatchStatus = "unknown"
	DispatchSucceeded  DispatchStatus = "succeeded"
	DispatchFailed     DispatchStatus = "failed"
)

type SendBoundary struct {
	ConsumptionOperationID, ConsumptionProofHash, ConsumedAtUTC string
	ConsumedFence, ConsumedAuthorityGeneration                  uint64
}

func (b SendBoundary) Validate() error {
	if !validID(b.ConsumptionOperationID, "operation") || !validHash(b.ConsumptionProofHash) || !bounded(b.ConsumedFence) || !bounded(b.ConsumedAuthorityGeneration) || !strings.HasSuffix(b.ConsumedAtUTC, "Z") {
		return ErrInvalid
	}
	// Parsing only; the domain never reads the clock.
	if _, e := time.Parse(time.RFC3339Nano, b.ConsumedAtUTC); e != nil {
		return ErrInvalid
	}
	return nil
}

type DispatchSnapshot struct {
	Identity                   Identity
	DispatchID, ProviderCallID string
	Pool                       DispatchPool
	Fence, AuthorityGeneration uint64
	Status                     DispatchStatus
	Boundary                   SendBoundary
	HasBoundary                bool
}
type Dispatch struct{ value DispatchSnapshot }

func NewDispatch(identity Identity, dispatchID, providerCallID string, pool DispatchPool, fence, authorityGeneration uint64) (Dispatch, error) {
	return RestoreDispatch(DispatchSnapshot{Identity: identity, DispatchID: dispatchID, ProviderCallID: providerCallID, Pool: pool, Fence: fence, AuthorityGeneration: authorityGeneration, Status: DispatchAuthorized})
}
func RestoreDispatch(v DispatchSnapshot) (Dispatch, error) {
	if v.Identity.Validate() != nil || !validID(v.DispatchID, "dispatch") || !validID(v.ProviderCallID, "providercall") || (v.Pool != NormalPool && v.Pool != ExtraPool) || !bounded(v.Fence) || !bounded(v.AuthorityGeneration) {
		return Dispatch{}, ErrInvalid
	}
	switch v.Status {
	case DispatchAuthorized:
		if v.HasBoundary || v.Boundary != (SendBoundary{}) {
			return Dispatch{}, ErrInvalid
		}
	case DispatchSent, DispatchUnknown, DispatchSucceeded, DispatchFailed:
		if !v.HasBoundary || v.Boundary.Validate() != nil || v.Boundary.ConsumedFence != v.Fence || v.Boundary.ConsumedAuthorityGeneration != v.AuthorityGeneration {
			return Dispatch{}, ErrInvalid
		}
	default:
		return Dispatch{}, ErrInvalid
	}
	return Dispatch{v}, nil
}
func (d Dispatch) Snapshot() DispatchSnapshot { return d.value }
func (d Dispatch) Status() DispatchStatus     { return d.value.Status }

// Consume produces the atomic pair an adapter must persist before sending.
// This in-memory value function does not coordinate concurrent database writers.
func (d Dispatch) Consume(s State, b Budget, boundary SendBoundary) (Dispatch, Budget, error) {
	if d.value.Status != DispatchAuthorized {
		return Dispatch{}, Budget{}, ErrDispatchConsumed
	}
	if _, e := RestoreDispatch(d.value); e != nil {
		return Dispatch{}, Budget{}, e
	}
	if s.Outcome() != Open {
		return Dispatch{}, Budget{}, ErrTerminal
	}
	if s.Execution() == Reconciling || s.value.NoFurtherDispatch {
		return Dispatch{}, Budget{}, ErrProofRequired
	}
	if d.value.Identity != s.Identity() || b.value.Identity != s.Identity() {
		return Dispatch{}, Budget{}, ErrReceiptMismatch
	}
	if d.value.Fence != s.Fence() || d.value.AuthorityGeneration != s.AuthorityGeneration() || boundary.ConsumedFence != s.Fence() || boundary.ConsumedAuthorityGeneration != s.AuthorityGeneration() {
		return Dispatch{}, Budget{}, ErrStaleFence
	}
	if e := boundary.Validate(); e != nil {
		return Dispatch{}, Budget{}, e
	}
	used, e := b.consume(d.value.Pool)
	if e != nil {
		return Dispatch{}, Budget{}, e
	}
	v := d.value
	v.Status = DispatchSent
	v.Boundary = boundary
	v.HasBoundary = true
	return Dispatch{v}, used, nil
}
func (d Dispatch) RecordOutcome(status DispatchStatus) (Dispatch, error) {
	if _, e := RestoreDispatch(d.value); e != nil {
		return Dispatch{}, e
	}
	if d.value.Status == DispatchAuthorized {
		return Dispatch{}, ErrInvalid
	}
	if d.value.Status == status {
		return d, nil
	}
	if d.value.Status == DispatchSucceeded || d.value.Status == DispatchFailed {
		return Dispatch{}, ErrTerminal
	}
	if status != DispatchUnknown && status != DispatchSucceeded && status != DispatchFailed {
		return Dispatch{}, ErrInvalid
	}
	v := d.value
	v.Status = status
	return Dispatch{v}, nil
}
