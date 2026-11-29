package ports

import (
	"context"
"time"
	"dreamecho.local/core/internal/commerce/domain"
)

type RetailKnowledge string

const (
	RetailCommitted    RetailKnowledge = "COMMITTED"
	RetailNotCommitted RetailKnowledge = "KNOWN_NOT_COMMITTED"
	RetailReconciling  RetailKnowledge = "RECONCILING"
)

type RetailUnitOfWork interface {
	WithinRetail(context.Context, domain.RetailActor, func(context.Context) error) (RetailKnowledge, error)
}
type RetailStore interface {
 DisplayLease(context.Context,domain.RetailActor,time.Time,[]string)(domain.RetailDisplayLease,error)
	List(context.Context, domain.RetailActor) ([]domain.RetailOrder, error)
	Catalog(context.Context, domain.RetailActor, string) ([]domain.RetailProduct, error)
	Begin(context.Context, domain.RetailActor, string, string, domain.RetailCreateRequest) (domain.RetailOrder, bool, error)
	Read(context.Context, domain.RetailActor, string) (domain.RetailOrder, error)
	Original(context.Context, domain.RetailActor, string) (domain.RetailOrder, error)
	Consume(context.Context, domain.RetailActor, string, domain.RetailDispatch) (domain.RetailDispatch, bool, error)
	Observe(context.Context, domain.RetailActor, string, domain.VerifiedRetailEvidence) (domain.RetailOrder, error)
	MarkUnknown(context.Context, domain.RetailActor, string, string) error
}
type RetailPaymentBridge interface {
	ConfigurationHash() string
	AuthorityID() string
	SendOnce(context.Context, domain.RetailDispatch) (domain.VerifiedRetailEvidence, error)
	Lookup(context.Context, domain.RetailBinding) (domain.VerifiedRetailEvidence, error)
	Verify(domain.RetailBinding, []byte) (domain.VerifiedRetailEvidence, error)
}
