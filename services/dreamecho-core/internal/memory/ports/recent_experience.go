package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type RecentExperienceRepository interface {
	SummarizeCommittedExperienceProjections(context.Context, domain.Scope, []domain.CommittedExperienceCertificate) (domain.CommittedExperienceProjectionSummary, error)
	AdmitCommittedRecentExperience(context.Context, domain.Scope, string, domain.CommittedExperienceCertificate) (domain.RecentExperienceResult, error)
	ProjectCommittedExperience(context.Context, domain.Scope, string, domain.CommittedExperienceCertificate) (domain.CommittedExperienceProjectionResult, error)
}
