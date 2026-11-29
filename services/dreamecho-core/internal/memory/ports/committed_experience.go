package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

// Uses the existing actual Core transaction; no worker opens a hidden UOW.
type CommittedExperienceRepository interface {
	StoreCommittedExperience(context.Context, domain.Scope, string, domain.CommittedExperienceCertificate) (domain.CommittedExperienceResult, error)
}
