package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"time"
)

// Every method uses the current caller-owned UOW. Fresh/current source reads
// verify actual AUTHOR context; worker paths validate assigned operation proof
// without reintroducing the user's live session into terminal financial work.
type GenerationSourceStore interface {
	LockGenerationGovernance(context.Context, domain.GenerationSourceActor, domain.GenerationGovernanceLock) (domain.GenerationGovernance, error)
	ReadGenerationClock(context.Context) (time.Time, error)
	ReadGenerationSource(context.Context, domain.GenerationSourceActor, domain.GenerationSourceReference) (domain.GenerationSourceRecord, error)
	WriteGenerationSource(context.Context, domain.GenerationSourceActor, domain.GenerationSourceWrite) (domain.GenerationSourceRecord, error)
	EraseGenerationSource(context.Context, domain.GenerationSourceActor, domain.GenerationSourceErase) (domain.GenerationSourceRecord, error)
}
type GenerationSourceValidator interface{ Validate(string, []byte) error }
