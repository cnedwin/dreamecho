package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

// All methods use the caller's UOW. No method commits or touches funding.
type GenerationAdoptionStore interface {
	LockGenerationAdoptionKey(context.Context, domain.Scope, string) error
	// Retains actual Content governance then the source operation advisory.
	// Call before any mutable Commerce control read; it grants no body or write.
	LockGenerationAdoptionSource(context.Context, domain.GenerationSourceActor, domain.GenerationAdoptionSourceQuery) error
	InspectGenerationAdoption(context.Context, domain.Scope, domain.GenerationAdoptionOriginalQuery) (domain.StoredGenerationAdoption, error)
	PrepareGenerationAdoption(context.Context, domain.PreparedGenerationAdoption) error
	AppendGenerationAdoption(context.Context, domain.Scope, domain.GenerationAdoptionReceipt) (domain.StoredGenerationAdoption, error)
}
