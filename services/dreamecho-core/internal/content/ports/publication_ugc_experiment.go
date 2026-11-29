package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"encoding/json"
)

type ApprovedExperimentCompiler interface {
	CompileApprovedExperiment(domain.ApprovedExperimentPublication) (domain.ApprovedExperimentCompiled, error)
}
type ApprovedExperimentStore interface {
	ReadPublicationForExperiment(context.Context, domain.Scope, domain.PublicationUGCActor, string, string, string) (domain.ApprovedExperimentPublication, error)
	CreateApprovedExperimentGrant(context.Context, domain.Scope, domain.ApprovedExperimentGrantCommand) (domain.ApprovedExperimentAdmitted, error)
	ReadApprovedExperimentGrant(context.Context, domain.Scope, string, string, string) (domain.ApprovedExperimentAdmitted, error)
	RunPublicationRehearsalProbe(context.Context, domain.Scope, domain.PublicationRehearsalProbeCommand) (json.RawMessage, error)
	ReadPublicationRehearsalProbeOriginal(context.Context, domain.Scope, string, string, string) (json.RawMessage, error)
}
