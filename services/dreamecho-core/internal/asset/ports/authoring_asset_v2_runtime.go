package ports

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
)

type AuthoringRuntimeRepository interface {
	AuthoringPresentationMedia(context.Context, domain.Scope, string) ([]domain.PresentationMedia, error)
	AuthoringPlanManifest(context.Context, domain.Scope, domain.Plan, domain.Reference) (bool, error)
}
