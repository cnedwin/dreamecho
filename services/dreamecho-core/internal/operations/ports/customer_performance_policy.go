package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// Caller owns the guarded actor transaction. The shared source barrier is the
// same namespace used by policy publication, before any target-account lock.
type CustomerPerformancePolicyStore interface {
	LockPublishedPolicyRead(context.Context, domain.Scope) error
	GetCurrent(context.Context, domain.Scope) (domain.PerformancePolicySnapshot, error)
}
