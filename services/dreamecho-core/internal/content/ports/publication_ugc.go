package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"encoding/json"
)

type PublicationUGCHasher = domain.PublicationUGCHasher

// The public API can only read reports. A real configured execution login owns
// registration; submitting or approving a draft never manufactures a PASS.
type PublicationUGCStore interface {
	ReadPublicationUGCPolicy(context.Context, domain.Scope) (domain.PublicationUGCPolicy, error)
	PublicationUGCDependencyHash(context.Context, domain.Scope, domain.PublicationUGCTarget) (string, error)
	ReadPublicationUGCValidation(context.Context, domain.Scope, domain.PublicationUGCBinding) (domain.PublicationUGCValidation, error)
	WritePublicationUGC(context.Context, domain.Scope, domain.PublicationUGCCommand, *domain.PreparedPublicationUGC) (json.RawMessage, error)
	ReadPublicationUGCSubmission(context.Context, domain.Scope, domain.PublicationUGCActor, string, string) (json.RawMessage, error)
	ReadPublicationUGCOriginal(context.Context, domain.Scope, domain.PublicationUGCOriginalQuery) (json.RawMessage, error)
	ReadPublicationUGC(context.Context, domain.Scope, domain.PublicationUGCActor, string, string, string) (json.RawMessage, error)
}

// A trusted validation adapter receives the complete current input and must
// persist real executed evidence under its independent deployment authorization.
// This port has no public report-upload operation and dispatches no model itself.
type PublicationUGCValidationExecutor interface {
	ValidatePublication(context.Context, domain.Scope, domain.PreparedPublicationUGC) (domain.PublicationUGCValidation, error)
}
