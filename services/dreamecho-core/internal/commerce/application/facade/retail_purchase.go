package facade

import (
	"context"
	"crypto/rand"
	"dreamecho.local/core/internal/commerce/application/evidencecodec"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	"encoding/base32"
	"errors"
	"time"
)

type RetailPurchaseConfig struct {
	Enabled    bool
	UnitOfWork ports.RetailUnitOfWork
	Store      ports.RetailStore
	Bridge     ports.RetailPaymentBridge
	// Independent writer/history and actual identity proof. For system work this
	// must also check a current sensitive retail finance grant, not an OPERATOR role alone.
	Authority func(context.Context, domain.RetailActor, string) error
	Now       func() time.Time
}
type RetailPurchaseService struct{ config RetailPurchaseConfig }

func NewRetailPurchaseService(c RetailPurchaseConfig) (*RetailPurchaseService, error) {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Enabled && (c.UnitOfWork == nil || c.Store == nil || c.Bridge == nil || c.Authority == nil) {
		return nil, domain.ErrRetailUnavailable
	}
	return &RetailPurchaseService{c}, nil
}
func retailID(kind string) (string, error) {
	var raw [16]byte
	if _, e := rand.Read(raw[:]); e != nil {
		return "", e
	}
	return "de_" + kind + "_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(raw[:]), nil
}
func (s *RetailPurchaseService) transaction(ctx context.Context, a domain.RetailActor, permission string, fn func(context.Context) error) (ports.RetailKnowledge, error) {
	if s == nil || !s.config.Enabled || !domain.ValidRetailActor(a) {
		return ports.RetailNotCommitted, domain.ErrRetailUnavailable
	}
	k, e := s.config.UnitOfWork.WithinRetail(ctx, a, func(tx context.Context) error {
		if e := s.config.Authority(tx, a, permission); e != nil {
			return e
		}
		if e := fn(tx); e != nil {
			return e
		}
		return s.config.Authority(tx, a, permission)
	})
	if k == ports.RetailReconciling {
		return k, errors.Join(domain.ErrRetailUnknown, e)
	}
	if e != nil {
		return k, e
	}
	if k != ports.RetailCommitted {
		return k, domain.ErrRetailUnavailable
	}
	return k, nil
}
func (s *RetailPurchaseService) Catalog(ctx context.Context, a domain.RetailActor) ([]domain.RetailProduct, error) {
	var out []domain.RetailProduct
	_, e := s.transaction(ctx, a, "read", func(tx context.Context) error {
		var e error
		out, e = s.config.Store.Catalog(tx, a, s.config.Bridge.AuthorityID())
		return e
	})
	return out, e
}
func (s *RetailPurchaseService) Read(ctx context.Context, a domain.RetailActor, id string) (domain.RetailOrder, error) {
	var out domain.RetailOrder
	_, e := s.transaction(ctx, a, "read", func(tx context.Context) error { var e error; out, e = s.config.Store.Read(tx, a, id); return e })
	return out, e
}
func (s *RetailPurchaseService) Original(ctx context.Context, a domain.RetailActor, key string) (domain.RetailOrder, error) {
	var out domain.RetailOrder
	if !domain.RetailOriginalKey.MatchString(key) {
		return out, domain.ErrRetailInvalid
	}
	_, e := s.transaction(ctx, a, "read", func(tx context.Context) error { var e error; out, e = s.config.Store.Original(tx, a, key); return e })
	return out, e
}
func (s *RetailPurchaseService) Create(ctx context.Context, a domain.RetailActor, key string, q domain.RetailCreateRequest) (domain.RetailOrder, error) {
	var out domain.RetailOrder
	if a.Role != "PLAYER" || !domain.RetailOriginalKey.MatchString(key) || !domain.ValidRetailCreateRequest(q) {
		return out, domain.ErrRetailInvalid
	}
	var e error
	var fresh bool
	_, e = s.transaction(ctx, a, "checkout", func(tx context.Context) error {
		var e error
		out, fresh, e = s.config.Store.Begin(tx, a, s.config.Bridge.AuthorityID(), key, q)
		return e
	})
	if e != nil {
		return out, e
	}
	if !fresh {
		return out, nil
	}
	return s.command(ctx, a, out, "checkout", key, "", "")
}
func (s *RetailPurchaseService) CancelRenewal(ctx context.Context, a domain.RetailActor, id, key string) (domain.RetailOrder, error) {
	if a.Role != "PLAYER" {
		return domain.RetailOrder{}, domain.ErrRetailInvalid
	}
	out, e := s.Read(ctx, a, id)
	if e != nil {
		return out, e
	}
	return s.command(ctx, a, out, "cancel", key, "", "")
}
func (s *RetailPurchaseService) Refund(ctx context.Context, a domain.RetailActor, id, key, invoice, reason string) (domain.RetailOrder, error) {
	if a.Role != "OPERATOR" || !domain.RetailKey.MatchString(invoice) || reason != "customer_request" && reason != "fraud" && reason != "provider_correction" {
		return domain.RetailOrder{}, domain.ErrRetailInvalid
	}
	out, e := s.Read(ctx, a, id)
	if e != nil {
		return out, e
	}
	return s.command(ctx, a, out, "refund", key, invoice, reason)
}
func (s *RetailPurchaseService) command(ctx context.Context, a domain.RetailActor, out domain.RetailOrder, kind, key, invoice, reason string) (domain.RetailOrder, error) {
	if !domain.RetailOriginalKey.MatchString(key) || !domain.ValidRetailBinding(evidencecodec.New(), out.Binding) {
		return out, domain.ErrRetailInvalid
	}
	id, e := retailID("purchasecommand")
	if e != nil {
		return out, e
	}
	dispatch := domain.RetailDispatch{SchemaVersion: "1", Kind: kind, CommandID: id, OriginalKey: key, Binding: out.Binding, InvoiceID: invoice, Reason: reason}
	raw, e := domain.RetailCanonical(evidencecodec.New(), dispatch)
	if e != nil {
		return out, e
	}
	dispatch.PayloadHash = domain.BillingHash(raw)
	var fresh bool
	_, e = s.transaction(ctx, a, kind, func(tx context.Context) error {
		var e error
		dispatch, fresh, e = s.config.Store.Consume(tx, a, out.Binding.OrderID, dispatch)
		return e
	})
	if e != nil {
		return out, e
	}
	if !fresh {
		return s.Read(ctx, a, out.Binding.OrderID)
	}
	// This stack alone holds the known-committed consumption permit. It is never
	// reconstructed from a consumed row after restart, timeout or unknown COMMIT.
	verified, e := s.config.Bridge.SendOnce(ctx, dispatch)
	if e != nil || verified.Evidence.CommandID != dispatch.CommandID {
		_, _ = s.transaction(ctx, a, kind, func(tx context.Context) error {
			return s.config.Store.MarkUnknown(tx, a, out.Binding.OrderID, dispatch.CommandID)
		})
		return out, errors.Join(domain.ErrRetailUnknown, e)
	}
	return s.observe(ctx, a, out.Binding.OrderID, verified, kind)
}
func (s *RetailPurchaseService) observe(ctx context.Context, a domain.RetailActor, id string, v domain.VerifiedRetailEvidence, permission string) (domain.RetailOrder, error) {
	var out domain.RetailOrder
	_, e := s.transaction(ctx, a, permission, func(tx context.Context) error { var e error; out, e = s.config.Store.Observe(tx, a, id, v); return e })
	return out, e
}
func (s *RetailPurchaseService) Reconcile(ctx context.Context, a domain.RetailActor, id string) (domain.RetailOrder, error) {
	var out domain.RetailOrder
	_, e := s.transaction(ctx, a, "reconcile", func(tx context.Context) error { var e error; out, e = s.config.Store.Read(tx, a, id); return e })
	if e != nil {
		return out, e
	}
	v, e := s.config.Bridge.Lookup(ctx, out.Binding)
	if e != nil {
		return out, e
	}
	return s.observe(ctx, a, id, v, "reconcile")
}
func (s *RetailPurchaseService) Ingest(ctx context.Context, a domain.RetailActor, id string, raw []byte) (domain.RetailOrder, error) {
	if a.Role != "OPERATOR" {
		return domain.RetailOrder{}, domain.ErrRetailUnavailable
	}
	out, e := s.Read(ctx, a, id)
	if e != nil {
		return out, e
	}
	v, e := s.config.Bridge.Verify(out.Binding, raw)
	if e != nil {
		return out, e
	}
	return s.observe(ctx, a, id, v, "reconcile")
}

func (s *RetailPurchaseService) List(ctx context.Context, a domain.RetailActor) ([]domain.RetailOrder, error) {
	var out []domain.RetailOrder
	_, e := s.transaction(ctx, a, "read", func(tx context.Context) error { var e error; out, e = s.config.Store.List(tx, a); return e })
	return out, e
}
