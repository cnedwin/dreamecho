package facade

import (
	"context"
	"crypto/ed25519"
	"dreamecho.local/core/internal/commerce/application/evidencecodec"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
)

type billingTestUnit struct{ calls, unknownAt int }

func (u *billingTestUnit) WithinBilling(ctx context.Context, _ domain.ProviderBillingScope, fn func(context.Context) error) (ports.ProviderBillingKnowledge, error) {
	u.calls++
	if e := fn(ctx); e != nil {
		return ports.ProviderBillingNotCommitted, e
	}
	if u.calls == u.unknownAt {
		return ports.ProviderBillingReconciling, errors.New("lost commit acknowledgement")
	}
	return ports.ProviderBillingCommitted, nil
}

type billingTestStore struct {
	command     ports.ProviderBillingCommand
	appendCalls int
}

func (s *billingTestStore) ListBillingWork(context.Context, domain.ProviderBillingScope, string, int) ([]domain.ProviderBillingWork, error) {
	return nil, nil
}
func (s *billingTestStore) BeginBillingCommand(_ context.Context, _ domain.ProviderBillingScope, _, _, id string) (ports.ProviderBillingCommand, error) {
	if s.command.CommandID == "" {
		s.command.CommandID = id
	}
	return s.command, nil
}
func (s *billingTestStore) ReadBillingCommand(context.Context, domain.ProviderBillingScope, string, string) (ports.ProviderBillingCommand, error) {
	return s.command, nil
}
func (s *billingTestStore) StageBillingEvidence(_ context.Context, _ domain.ProviderBillingScope, _ string, v domain.VerifiedProviderBillingEvidence) error {
	s.command.Phase = "STAGED"
	s.command.Envelope = v.Envelope()
	s.command.EvidenceHash = v.Hash()
	return nil
}
func (s *billingTestStore) ArmBillingApply(context.Context, domain.ProviderBillingScope, string) error {
	s.command.Phase = "APPLYING"
	return nil
}
func (s *billingTestStore) AppendBillingEvidence(_ context.Context, _ domain.ProviderBillingScope, _ string, v domain.VerifiedProviderBillingEvidence) (domain.ProviderBillingWriteResult, error) {
	s.appendCalls++
	r := domain.ProviderBillingWriteResult{ProviderCallID: s.command.Call.ProviderCallID, EvidenceHash: v.Hash(), State: "known"}
	s.command.Phase = "APPLIED"
	s.command.Result = &r
	return r, nil
}
func (s *billingTestStore) FailBillingFetch(context.Context, domain.ProviderBillingScope, string) error {
	s.command.Phase = "FETCH_FAILED"
	return nil
}

type billingTestSource struct {
	value   domain.VerifiedProviderBillingEvidence
	fetches int
}

func (s *billingTestSource) Fetch(context.Context, ProviderBillingAuthority, ProviderBillingCall) (domain.VerifiedProviderBillingEvidence, error) {
	s.fetches++
	return s.value, nil
}
func (s *billingTestSource) VerifyStored(ProviderBillingAuthority, ProviderBillingCall, []byte) (domain.VerifiedProviderBillingEvidence, error) {
	return s.value, nil
}
func billingServiceFixture(t *testing.T, unknown int) (*ProviderBillingService, *billingTestStore, *billingTestSource, ProviderBillingScope) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	key := ed25519.NewKeyFromSeed(make([]byte, 32))
	pub := key.Public().(ed25519.PublicKey)
	c := domain.ProviderBillingCall{SchemaVersion: "1", TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "test", Origin: "author", OperationID: "de_perfop_00000000000000000000000000", ProviderCallID: "de_providercall_00000000000000000000000000", ProviderIdentity: "http-text:" + strings.Repeat("a", 64), ProviderProfileKey: "test", ProviderModelKey: "test-model", ProviderIdempotencyKey: "once-test", RequestHash: "sha256:" + strings.Repeat("b", 64), SupplierCurrency: "USD", SupplierUpperBoundMinor: "5", ConsumedAt: now.Add(-time.Hour)}
	a := domain.ProviderBillingAuthority{AuthorityID: "de_billingauth_00000000000000000000000000", Revision: 1, Issuer: "fixture", Audience: domain.ProviderBillingAudience, KeyID: "fixture", PublicKeyHash: domain.BillingHash(pub), SupplierKey: "fixture", BillingAccountKey: "fixture", ProviderIdentity: c.ProviderIdentity, Currency: "USD", MinorExponent: 2, ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour)}
	e := domain.ProviderBillingEvidence{SchemaVersion: "1", Kind: domain.ProviderBillingKind, Issuer: a.Issuer, Audience: a.Audience, KeyID: a.KeyID, IssuedAt: now, ExpiresAt: now.Add(time.Minute), Binding: domain.ProviderBillingBinding{Call: c, SupplierKey: a.SupplierKey, BillingAccountKey: a.BillingAccountKey}, State: "final", Invoice: &domain.ProviderBillingInvoiceItem{InvoiceID: "fixture", ItemID: "fixture", DocumentHash: "sha256:" + strings.Repeat("c", 64), Currency: "USD", MinorExponent: 2, AmountMinor: "1", NoFurtherCost: true, BilledAt: now}}
	raw, _ := json.Marshal(e)
	raw, _ = domain.BillingCanonical(evidencecodec.New(), raw)
	sig := ed25519.Sign(key, append([]byte("dreamecho.supplier_cost.evidence.v1\n"), raw...))
	raw, _ = json.Marshal(domain.ProviderBillingEnvelope{SchemaVersion: "1", Evidence: raw, Signature: base64.RawURLEncoding.EncodeToString(sig)})
	raw, _ = domain.BillingCanonical(evidencecodec.New(), raw)
	v, err := domain.VerifyProviderBillingEvidence(evidencecodec.New(), raw, pub, a, c, now)
	if err != nil {
		t.Fatal(err)
	}
	store := &billingTestStore{command: ports.ProviderBillingCommand{Call: c, Authority: a, Phase: "FETCHING", CreatedAt: now}}
	source := &billingTestSource{value: v}
	s, err := NewProviderBillingService(ProviderBillingConfig{Enabled: true, UnitOfWork: &billingTestUnit{unknownAt: unknown}, Store: store, Source: source, AuthorityID: a.AuthorityID, Authority: func(context.Context, ProviderBillingScope) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	return s, store, source, c.Scope()
}
func TestProviderBillingUnknownArmNeverReconstructsApplyPermission(t *testing.T) {
	s, store, source, scope := billingServiceFixture(t, 3)
	ctx := context.Background()
	first, err := s.Reconcile(ctx, scope, store.command.Call.ProviderCallID)
	if !errors.Is(err, domain.ErrProviderBillingUnknownCommit) || first.CommandID == "" || store.appendCalls != 0 {
		t.Fatalf("unknown arm applied or lost original key: %v", err)
	}
	if _, err = s.Reconcile(ctx, scope, store.command.Call.ProviderCallID); err != nil {
		t.Fatal(err)
	}
	if store.appendCalls != 0 || source.fetches != 1 {
		t.Fatal("unknown arm reconstructed a write or supplier lookup")
	}
	original, err := s.Inspect(ctx, scope, first.CommandID)
	if err != nil || original.Phase != "APPLYING" {
		t.Fatalf("original recovery failed: %v", err)
	}
}
func TestProviderBillingUnknownAppendOnlyReturnsOriginal(t *testing.T) {
	s, store, source, scope := billingServiceFixture(t, 4)
	ctx := context.Background()
	first, err := s.Reconcile(ctx, scope, store.command.Call.ProviderCallID)
	if !errors.Is(err, domain.ErrProviderBillingUnknownCommit) || store.appendCalls != 1 {
		t.Fatal("missing unknown append")
	}
	original, err := s.Inspect(ctx, scope, first.CommandID)
	if err != nil || original.Phase != "APPLIED" || original.Result == nil {
		t.Fatalf("committed original missing: %v", err)
	}
	if _, err = s.Reconcile(ctx, scope, store.command.Call.ProviderCallID); err != nil {
		t.Fatal(err)
	}
	if store.appendCalls != 1 || source.fetches != 1 {
		t.Fatal("unknown append was replayed")
	}
}
