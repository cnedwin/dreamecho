package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type Repository interface {
	InitializeGovernance(context.Context, domain.Scope) error
	LockGovernance(context.Context, domain.Scope) (domain.Governance, error)
	LockGovernanceMetadata(context.Context, domain.Scope) (domain.Governance, error)
	CreateInputSource(context.Context, domain.Scope, domain.InputSource) (domain.SourceRef, error)
	ReadSource(context.Context, domain.Scope, string) (domain.SourceRef, error)
	ReadSourceBody(context.Context, domain.Scope, string) (domain.SourceContent, error)
	SealManifest(context.Context, domain.Scope, domain.ManifestCommand) (domain.SourceManifest, error)
	ReadManifest(context.Context, domain.Scope, string) (domain.ManifestRecord, error)
	RecordAcquisition(context.Context, domain.Scope, domain.Acquisition) error
	GrantSource(context.Context, domain.Scope, domain.SourceGrant) error
	GrantDisclosure(context.Context, domain.Scope, domain.DisclosureGrant) error
	PutEvidenceGroup(context.Context, domain.Scope, domain.EvidenceGroup) error
	AppendEvidence(context.Context, domain.Scope, string, domain.EvidenceComponent) error
	PutMemoryRecord(context.Context, domain.Scope, domain.MemoryRecord) error
	PutStoryProfileFact(context.Context, domain.Scope, domain.StoryProfileFact) error
	AddDependency(context.Context, domain.Scope, string, string) error
	EraseSource(context.Context, domain.Scope, string) error
	Compile(context.Context, domain.Scope, domain.CompileCommand) (domain.CompiledContext, error)
	SetAccountPreference(context.Context, domain.AccountScope, domain.AccountPreference) error
	ReadAccountPreferences(context.Context, domain.AccountScope, string) ([]domain.AccountFact, error)
	SuppressAccountPreference(context.Context, domain.AccountScope, domain.AccountSuppression) error
}

// ReadLineageRepository serializes multi-source read transactions against
// lineage writers without requiring generation readiness.
type ReadLineageRepository interface {
	LockReadLineage(context.Context, domain.Scope) (domain.Governance, error)
}
