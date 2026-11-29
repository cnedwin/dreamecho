package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

// Implementations retain Content governance locks and validate current rights
// against the real saved head (AUTHOR) or actual admitted baseline (worker).
// No arbitrary historical source or transitive ancestor is a read grant.
type AuthorEditorProjectionStore interface {
	ReadAuthorEditorProjection(context.Context, domain.GenerationSourceActor, domain.AuthorEditorProjectionRequest) (domain.AuthorEditorProjection, error)
}
