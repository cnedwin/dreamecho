package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type LearningSettingsRepository interface {
	ReadLearningSettings(context.Context, domain.Scope) (domain.LearningSettings, error)
	InspectLearningSettings(context.Context, domain.Scope, string, string) (domain.LearningSettingsReceipt, error)
	SetLearningSettings(context.Context, domain.Scope, domain.LearningSettingsCommand) (domain.LearningSettingsReceipt, error)
}
