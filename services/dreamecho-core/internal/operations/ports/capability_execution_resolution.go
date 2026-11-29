package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type CapabilityExecutionResolutionStore interface {
	ReadResolutionLookup(context.Context, domain.Scope, string) (domain.CapabilityExecutionResolutionLookup, error)
	RecordExecutionResolution(context.Context, domain.Scope, domain.VerifiedCapabilityExecutionResolution) error
}
type CapabilityExecutionResolutionReader interface {
	// No inference, generation, job poll or retry. The independent audit endpoint
	// returns a signed receipt for the exact already-consumed call.
	LookupExecutionResolution(context.Context, domain.CapabilityExecutionResolutionLookup) ([]byte, error)
}
