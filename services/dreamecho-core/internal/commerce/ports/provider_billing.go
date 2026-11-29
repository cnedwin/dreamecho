package ports

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"time"
)

type ProviderBillingKnowledge string

const (
	ProviderBillingCommitted    ProviderBillingKnowledge = "COMMITTED"
	ProviderBillingNotCommitted ProviderBillingKnowledge = "KNOWN_NOT_COMMITTED"
	ProviderBillingReconciling  ProviderBillingKnowledge = "RECONCILING"
)

type ProviderBillingUnitOfWork interface {
	WithinBilling(context.Context, domain.ProviderBillingScope, func(context.Context) error) (ProviderBillingKnowledge, error)
}
type ProviderBillingCommand struct {
	CommandID    string
	Call         domain.ProviderBillingCall
	Authority    domain.ProviderBillingAuthority
	Phase        string
	Envelope     []byte
	EvidenceHash string
	Result       *domain.ProviderBillingWriteResult
	CreatedAt    time.Time
}

// Narrow metadata-only functions bind the current registered service login and
// exact original call. There is no direct table DML grant for new evidence.
type ProviderBillingStore interface {
	ListBillingWork(context.Context, domain.ProviderBillingScope, string, int) ([]domain.ProviderBillingWork, error)
	BeginBillingCommand(context.Context, domain.ProviderBillingScope, string, string, string) (ProviderBillingCommand, error)
	ReadBillingCommand(context.Context, domain.ProviderBillingScope, string, string) (ProviderBillingCommand, error)
	StageBillingEvidence(context.Context, domain.ProviderBillingScope, string, domain.VerifiedProviderBillingEvidence) error
	ArmBillingApply(context.Context, domain.ProviderBillingScope, string) error
	AppendBillingEvidence(context.Context, domain.ProviderBillingScope, string, domain.VerifiedProviderBillingEvidence) (domain.ProviderBillingWriteResult, error)
	FailBillingFetch(context.Context, domain.ProviderBillingScope, string) error
}
