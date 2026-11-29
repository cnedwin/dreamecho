package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
)

type InteractionEvidenceStore interface {
	RegisterInteractionEvidenceFact(context.Context, domain.Scope, domain.Identity, domain.InteractionEvidenceFact) error
	ListInteractionEvidence(context.Context, domain.InspectionOperator, domain.InteractionEvidenceQuery) (domain.InteractionEvidencePage, error)
	ReadInteractionEvidence(context.Context, domain.InspectionOperator, string) (json.RawMessage, error)
}
