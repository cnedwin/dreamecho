package facade

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// These controlled edge tests prove send-permit behavior only. They are not
// PostgreSQL, merchant, writer-history or payment acceptance receipts.
type retailPermitUOW struct{ calls, unknownAt int }

func (u *retailPermitUOW) WithinRetail(ctx context.Context, _ domain.RetailActor, fn func(context.Context) error) (ports.RetailKnowledge, error) {
	u.calls++
	if e := fn(ctx); e != nil {
		return ports.RetailNotCommitted, e
	}
	if u.calls == u.unknownAt {
		return ports.RetailReconciling, nil
	}
	return ports.RetailCommitted, nil
}

type retailPermitStore struct {
	ports.RetailStore
	order           domain.RetailOrder
	begun, consumed bool
	dispatch        domain.RetailDispatch
	consumeCalls    int
}

func (s *retailPermitStore) Begin(context.Context, domain.RetailActor, string, string, domain.RetailCreateRequest) (domain.RetailOrder, bool, error) {
	fresh := !s.begun
	s.begun = true
	return domain.CloneRetailOrder(s.order), fresh, nil
}
func (s *retailPermitStore) Read(context.Context, domain.RetailActor, string) (domain.RetailOrder, error) {
	return domain.CloneRetailOrder(s.order), nil
}
func (s *retailPermitStore) Consume(_ context.Context, _ domain.RetailActor, _ string, d domain.RetailDispatch) (domain.RetailDispatch, bool, error) {
	s.consumeCalls++
	if s.consumed {
		return s.dispatch, false, nil
	}
	s.consumed = true
	s.dispatch = d
	s.order.State = "CONSUMED"
	return d, true, nil
}
func (s *retailPermitStore) MarkUnknown(context.Context, domain.RetailActor, string, string) error {
	s.order.State = "UNKNOWN"
	return nil
}

type retailPermitBridge struct {
	hash, id       string
	sends, lookups int
}

func (b *retailPermitBridge) ConfigurationHash() string { return b.hash }
func (b *retailPermitBridge) AuthorityID() string       { return b.id }
func (b *retailPermitBridge) SendOnce(context.Context, domain.RetailDispatch) (domain.VerifiedRetailEvidence, error) {
	b.sends++
	return domain.VerifiedRetailEvidence{}, errors.New("synthetic lost transport response")
}
func (b *retailPermitBridge) Lookup(context.Context, domain.RetailBinding) (domain.VerifiedRetailEvidence, error) {
	b.lookups++
	return domain.VerifiedRetailEvidence{}, domain.ErrRetailUnavailable
}
func (b *retailPermitBridge) Verify(domain.RetailBinding, []byte) (domain.VerifiedRetailEvidence, error) {
	return domain.VerifiedRetailEvidence{}, domain.ErrRetailInvalid
}
func retailPermitFixture(t *testing.T) (domain.RetailOrder, domain.RetailActor, domain.RetailCreateRequest) {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "RetailOrderV1.json"))
	if e != nil {
		t.Fatal(e)
	}
	var o domain.RetailOrder
	if json.Unmarshal(raw, &o) != nil {
		t.Fatal("retail order contract fixture")
	}
	o.State = "CREATED"
	o.PendingAction = ""
	o.CheckoutURL = ""
	a := domain.RetailActor{TenantID: o.Binding.TenantID, PrincipalID: o.Binding.OwnerPrincipalID, OwnerPrincipalID: o.Binding.OwnerPrincipalID, Region: o.Binding.Region, Role: "PLAYER", SessionEpoch: 1, AuthorizationVersion: 1}
	q := domain.RetailCreateRequest{SchemaVersion: "1", ProductKey: o.Binding.Product.ProductKey, PolicyTag: o.Binding.Product.PolicyTag, BenefitsHash: o.Binding.Product.BenefitsHash}
	return o, a, q
}
func TestRetailCheckoutUnknownCommitOrLostResponseNeverReconstructsSendPermission(t *testing.T) {
	for _, unknownConsume := range []bool{false, true} {
		t.Run(map[bool]string{false: "lost_external_response", true: "unknown_consumption_commit"}[unknownConsume], func(t *testing.T) {
			o, a, q := retailPermitFixture(t)
			store := &retailPermitStore{order: o}
			u := &retailPermitUOW{}
			if unknownConsume {
				u.unknownAt = 2
			}
			bridge := &retailPermitBridge{hash: o.Binding.Authority.ConfigurationHash, id: o.Binding.Authority.AuthorityID}
			service, e := NewRetailPurchaseService(RetailPurchaseConfig{Enabled: true, Store: store, UnitOfWork: u, Bridge: bridge, Authority: func(context.Context, domain.RetailActor, string) error { return nil }})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = service.Create(context.Background(), a, o.Binding.OriginalKey, q); !errors.Is(e, domain.ErrRetailUnknown) {
				t.Fatal("unknown edge was not classified original-only", e)
			}
			wanted := 1
			if unknownConsume {
				wanted = 0
			}
			if bridge.sends != wanted {
				t.Fatal("external send without fresh known commit")
			}
			if _, e = service.Create(context.Background(), a, o.Binding.OriginalKey, q); e != nil {
				t.Fatal(e)
			}
			if bridge.sends != wanted || store.consumeCalls != 1 {
				t.Fatal("original lookup recreated consumption/send permission")
			}
			_, _ = service.Reconcile(context.Background(), a, o.Binding.OrderID)
			if bridge.lookups != 1 || bridge.sends != wanted {
				t.Fatal("reconciliation was not a separate read-only lookup")
			}
		})
	}
}
func TestRetailUnsentExistingOrderIsOriginalOnlyAfterProcessReplacement(t *testing.T) {
	o, a, q := retailPermitFixture(t)
	store := &retailPermitStore{order: o, begun: true}
	bridge := &retailPermitBridge{hash: o.Binding.Authority.ConfigurationHash, id: o.Binding.Authority.AuthorityID}
	service, e := NewRetailPurchaseService(RetailPurchaseConfig{Enabled: true, Store: store, UnitOfWork: &retailPermitUOW{}, Bridge: bridge, Authority: func(context.Context, domain.RetailActor, string) error { return nil }})
	if e != nil {
		t.Fatal(e)
	}
	out, e := service.Create(context.Background(), a, o.Binding.OriginalKey, q)
	if e != nil || out.State != "CREATED" || store.consumeCalls != 0 || bridge.sends != 0 {
		t.Fatal("persisted original became a new checkout after replacement", e)
	}
}
