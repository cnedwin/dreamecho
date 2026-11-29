//go:build integration

package postgres

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"dreamecho.local/core/internal/commerce/application/evidencecodec"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"strings"
	"testing"
	"time"
)

// Real PostgreSQL, actual safe Core login and FORCE RLS. The signing merchant is
// an owned synthetic key; these tests do not claim a live merchant transaction
// or independent writer/history acceptance beyond this storage component.
type retailPGFixture struct {
	f         *performanceAccountFixture
	store     *RetailPurchaseStore
	actor     domain.RetailActor
	authority domain.RetailAuthority
	private   ed25519.PrivateKey
	seq       int
}

func newRetailPGFixture(t *testing.T) *retailPGFixture {
	t.Helper()
	f := newPerformanceAccountFixture(t, false)
	f.seedPolicy()
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	h := "sha256:" + strings.Repeat("a", 64)
	a := domain.RetailAuthority{AuthorityID: StableID("paymentauth", f.nonce), Revision: 1, ConfigurationHash: h, EndpointBindingHash: h, MerchantID: "owned-test-merchant", MerchantAccount: "owned-test-account", Issuer: "owned-test-issuer", KeyID: "owned-test-key", PublicKeyHash: domain.BillingHash(pub), Currency: f.approved.Benefits.Subscription.Price.Currency, CheckoutOrigin: "https://checkout.example.invalid"}
	raw, _ := domain.RetailCanonical(evidencecodec.New(), a)
	if _, e = f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.retail_payment_authorities_v1(tenant_id,region,authority_id,revision,service_login,active,is_current,authority_json,valid_from,valid_until,approval_operation_id,approval_hash)VALUES($1,$2,$3,1,$4,true,true,$5::jsonb,clock_timestamp()-interval '1 minute',clock_timestamp()+interval '1 hour',$6,$7)`, f.player.TenantID, f.player.Region, a.AuthorityID, f.core.Config().ConnConfig.User, raw, StableID("operation", f.nonce, "retail-registry"), h); e != nil {
		t.Fatal(e)
	}
	return &retailPGFixture{f: f, store: NewRetailPurchaseStore(), authority: a, private: priv, actor: domain.RetailActor{TenantID: f.player.TenantID, PrincipalID: f.player.PrincipalID, OwnerPrincipalID: f.player.PrincipalID, Region: f.player.Region, Role: "PLAYER", SessionEpoch: 1, AuthorizationVersion: 1}}
}
func (x *retailPGFixture) begin(productKey string) (domain.RetailOrder, domain.RetailDispatch) {
	x.f.t.Helper()
	var products []domain.RetailProduct
	x.f.commit(x.f.player, func(ctx context.Context) error {
		var e error
		products, e = x.store.Catalog(ctx, x.actor, x.authority.AuthorityID)
		return e
	})
	var product *domain.RetailProduct
	for i := range products {
		if products[i].ProductKey == productKey {
			product = &products[i]
			break
		}
	}
	if product == nil {
		x.f.t.Fatal("actual enabled product missing")
	}
	x.seq++
	key := fmt.Sprintf("owned_retail_original_%03d_%s", x.seq, x.f.nonce)
	var order domain.RetailOrder
	x.f.commit(x.f.player, func(ctx context.Context) error {
		var e error
		var fresh bool
		order, fresh, e = x.store.Begin(ctx, x.actor, x.authority.AuthorityID, key, domain.RetailCreateRequest{SchemaVersion: "1", ProductKey: product.ProductKey, PolicyTag: product.PolicyTag, BenefitsHash: product.BenefitsHash})
		if e == nil && !fresh {
			x.f.t.Fatal("new original was not fresh")
		}
		return e
	})
	d := domain.RetailDispatch{SchemaVersion: "1", Kind: "checkout", CommandID: StableID("purchasecommand", key), OriginalKey: key, Binding: order.Binding}
	raw, _ := domain.RetailCanonical(evidencecodec.New(), d)
	d.PayloadHash = domain.BillingHash(raw)
	x.f.commit(x.f.player, func(ctx context.Context) error {
		var e error
		var fresh bool
		d, fresh, e = x.store.Consume(ctx, x.actor, order.Binding.OrderID, d)
		if e == nil && !fresh {
			x.f.t.Fatal("new command was not actually consumed")
		}
		return e
	})
	return order, d
}
func (x *retailPGFixture) evidence(order domain.RetailOrder, kind, invoice, original string, from, until time.Time) domain.VerifiedRetailEvidence {
	x.f.t.Helper()
	x.seq++
	now := time.Now().UTC()
	p := domain.RetailEvidence{SchemaVersion: "1", Kind: kind, Issuer: x.authority.Issuer, KeyID: x.authority.KeyID, Binding: order.Binding, EventID: fmt.Sprintf("owned-event-%d-%s", x.seq, x.f.nonce), InvoiceID: invoice, OriginalInvoiceID: original, AmountMinor: order.Binding.Product.AmountMinor, IssuedAt: now, ExpiresAt: now.Add(time.Minute)}
	if kind == "invoice_paid" && order.Binding.Product.Kind == "subscription" {
		p.SubscriptionID = "owned-test-subscription"
		p.PeriodStart = from.UTC().Format(time.RFC3339Nano)
		p.PeriodEnd = until.UTC().Format(time.RFC3339Nano)
	}
	if kind == "refund" {
		p.RefundID = "owned-refund-" + invoice
	}
	if kind == "checkout" {
		p.CommandID = StableID("purchasecommand", order.Binding.OriginalKey)
		p.CheckoutURL = "https://checkout.example.invalid/owned-order"
		p.CheckoutExpiresAt = now.Add(time.Hour).Format(time.RFC3339Nano)
	}
	payload, _ := domain.RetailCanonical(evidencecodec.New(), p)
	raw, _ := domain.RetailCanonical(evidencecodec.New(), domain.RetailEnvelope{Payload: p, Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(x.private, append([]byte("dreamecho.retail.receipt.v1\n"), payload...)))})
	v, e := domain.VerifyRetailEnvelope(evidencecodec.New(), raw, x.private.Public().(ed25519.PublicKey), order.Binding, now)
	if e != nil {
		x.f.t.Fatal(e)
	}
	return v
}
func (x *retailPGFixture) observe(o domain.RetailOrder, v domain.VerifiedRetailEvidence) domain.RetailOrder {
	x.f.t.Helper()
	var out domain.RetailOrder
	x.f.commit(x.f.player, func(ctx context.Context) error {
		var e error
		out, e = x.store.Observe(ctx, x.actor, o.Binding.OrderID, v)
		return e
	})
	return out
}
func TestRetailPurchaseRealPGPaidPeriodsUseExistingClockAndOriginalOnlyConsumption(t *testing.T) {
	x := newRetailPGFixture(t)
	o, d := x.begin(x.f.approved.Benefits.Subscription.Key)
	x.f.commit(x.f.player, func(ctx context.Context) error {
		_, fresh, e := x.store.Consume(ctx, x.actor, o.Binding.OrderID, d)
		if e == nil && fresh {
			t.Fatal("committed consumption became another send permit")
		}
		return e
	})
	now := time.Now().UTC().Truncate(time.Microsecond)
	paid := x.evidence(o, "invoice_paid", "owned-invoice-1", "", now.Add(-time.Second), now.AddDate(0, 1, 0))
	out := x.observe(o, paid)
	if out.State != "PAID" {
		t.Fatal("actual verified invoice did not activate")
	}
	x.observe(o, paid)
	x.f.commit(x.f.player, func(ctx context.Context) error {
		inputs, e := x.f.service.ReadOwnInputs(ctx, x.f.player)
		if e != nil {
			return e
		}
		if inputs.EntitlementRevision != 1 || len(inputs.Periods) != 1 || inputs.Periods[0].Origin != "verified_payment" {
			t.Fatal("paid invoice used another clock/origin")
		}
		tx, _ := platform.Session(ctx)
		var worlds int
		if e = tx.QueryRow(ctx, `SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region).Scan(&worlds); e != nil {
			return e
		}
		if worlds != 0 {
			t.Fatal("account payment manufactured a World turn")
		}
		return nil
	})
	// The actual next invoice has a different ID and real adjacent provider dates.
	renewal := x.evidence(o, "invoice_paid", "owned-invoice-2", "", now.AddDate(0, 1, 0), now.AddDate(0, 2, 0))
	x.observe(o, renewal)
	x.f.commit(x.f.player, func(ctx context.Context) error {
		rows, e := x.f.store.ReadAccount(ctx, x.f.player, x.f.player.PrincipalID)
		if e != nil {
			return e
		}
		if rows.Control.EntitlementRevision != 2 || len(rows.Periods) != 2 {
			t.Fatal("renewal did not append a distinct immutable cycle")
		}
		for _, period := range rows.Periods {
			if period.Grant.BenefitsHash != o.Binding.Product.BenefitsHash {
				t.Fatal("historical benefits changed with a later cycle")
			}
		}
		return nil
	})
	// Another key cannot create a second checkout against a still live subscription.
	k, e := x.f.within(x.f.player, func(ctx context.Context) error {
		_, _, e := x.store.Begin(ctx, x.actor, x.authority.AuthorityID, "different_purchase_original_key", domain.RetailCreateRequest{SchemaVersion: "1", ProductKey: o.Binding.Product.ProductKey, PolicyTag: o.Binding.Product.PolicyTag, BenefitsHash: o.Binding.Product.BenefitsHash})
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("another key bypassed unresolved/live original subscription")
	}
}
func TestRetailPurchaseRealPGOutOfOrderRefundWaitsForActualInvoiceThenRevokesOnce(t *testing.T) {
	x := newRetailPGFixture(t)
	o, _ := x.begin(x.f.approved.Benefits.Subscription.Key)
	now := time.Now().UTC().Truncate(time.Microsecond)
	refund := x.evidence(o, "refund", "owned-refund-invoice", "owned-paid-invoice", time.Time{}, time.Time{})
	pending := x.observe(o, refund)
	if pending.State == "PAID" || pending.PendingAction != "reconciliation_required" {
		t.Fatal("out-of-order refund fabricated a paid source")
	}
	paid := x.evidence(o, "invoice_paid", "owned-paid-invoice", "", now.Add(-time.Second), now.AddDate(0, 1, 0))
	out := x.observe(o, paid)
	if out.State != "REFUNDED" {
		t.Fatal("actual paid dependency did not close its stored signed refund")
	}
	x.observe(o, refund)
	x.f.commit(x.f.player, func(ctx context.Context) error {
		input, e := x.f.service.ReadOwnInputs(ctx, x.f.player)
		if e != nil {
			return e
		}
		if input.EntitlementRevision != 2 || len(input.GrantedModeKeys) != 0 {
			t.Fatal("refund replay duplicated effects or restored benefits")
		}
		return nil
	})
}
func TestRetailPurchaseRealPGSupportRevocationAndRefundDoNotRewriteHistory(t *testing.T) {
	x := newRetailPGFixture(t)
	o, _ := x.begin(x.f.approved.Benefits.Subscription.Key)
	now := time.Now().UTC().Truncate(time.Microsecond)
	x.observe(o, x.evidence(o, "invoice_paid", "owned-support-invoice", "", now.Add(-time.Second), now.AddDate(0, 1, 0)))
	var period string
	x.f.commit(x.f.player, func(ctx context.Context) error {
		rows, e := x.f.store.ReadAccount(ctx, x.f.player, x.f.player.PrincipalID)
		if e == nil {
			period = rows.Periods[0].Grant.PeriodID
		}
		return e
	})
	x.f.commit(x.f.issuer, func(ctx context.Context) error {
		scope, _ := performanceScope(x.f.issuer, x.f.issuer.PrincipalID)
		q := domain.RevokeAccountEntitlementRequest{TargetPrincipalID: x.f.player.PrincipalID, Reason: "support_request", IssuerScopeHash: scope}
		command, e := x.f.service.DecodeRevoke(performanceTestCanonical(t, q), period, "owned_support_revoke_original")
		if e != nil {
			return e
		}
		_, e = x.f.service.Revoke(ctx, x.f.issuer, command)
		return e
	})
	out := x.observe(o, x.evidence(o, "refund", "owned-support-refund", "owned-support-invoice", time.Time{}, time.Time{}))
	if out.State != "REFUNDED" {
		t.Fatal("actual refund disappeared behind earlier support revocation")
	}
	x.f.commit(x.f.player, func(ctx context.Context) error {
		rows, e := x.f.store.ReadAccount(ctx, x.f.player, x.f.player.PrincipalID)
		if e == nil && rows.Control.EntitlementRevision != 2 {
			t.Fatal("refund advanced an already revoked entitlement twice")
		}
		return e
	})
}
func TestRetailPurchaseRealPGRechargeRefundRecordsDebtWithoutNegativeWallet(t *testing.T) {
	x := newRetailPGFixture(t)
	scope := ports.Scope{TenantID: x.actor.TenantID, PrincipalID: x.actor.PrincipalID, Region: x.actor.Region}
	x.f.commit(x.f.player, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return ensureAccounts(ctx, tx, scope, "CREDIT")
	})
	h := "sha256:" + strings.Repeat("b", 64)
	if _, e := x.f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.retail_credit_skus_v1(tenant_id,region,sku_key,revision,enabled,label_json,currency,amount_minor,credit_units,approval_hash)VALUES($1,$2,'owned_credit_sku',1,true,'{"en":"Owned test SKU","zh":"真实存储测试商品"}'::jsonb,$3,1,10,$4)`, x.actor.TenantID, x.actor.Region, x.authority.Currency, h); e != nil {
		t.Fatal(e)
	}
	if _, e := x.f.admin.Exec(context.Background(), `UPDATE dreamecho_commerce.retail_credit_skus_v1 SET amount_minor=2 WHERE(tenant_id,region,sku_key,revision)=($1,$2,'owned_credit_sku',1)`, x.actor.TenantID, x.actor.Region); e == nil {
		t.Fatal("approved credit SKU revision was rewritten instead of appended")
	}
	o, _ := x.begin("owned_credit_sku")
	x.observe(o, x.evidence(o, "invoice_paid", "owned-credit-paid", "", time.Time{}, time.Time{}))
	// Spend eight through the existing sole balanced ledger; this is an actual
	// ledger effect, not a fake mutable wallet snapshot or another wallet table.
	x.f.commit(x.f.player, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		user, clearing := accountIDs(scope, "CREDIT")
		ledger, e := domain.NewLedger(StableID("ledger", x.f.nonce, "owned-spend"), "CREDIT", []domain.LedgerEntry{{EntryID: StableID("ledgerentry", x.f.nonce, "spend-user"), AccountID: user, Currency: "CREDIT", Direction: domain.Debit, Units: 8}, {EntryID: StableID("ledgerentry", x.f.nonce, "spend-clearing"), AccountID: clearing, Currency: "CREDIT", Direction: domain.Credit, Units: 8}})
		if e != nil {
			return e
		}
		return postLedger(ctx, tx, scope, ledger, "owned-test-spend")
	})
	out := x.observe(o, x.evidence(o, "refund", "owned-credit-refund", "owned-credit-paid", time.Time{}, time.Time{}))
	if out.CreditDebt != "8" {
		t.Fatal("spent credit refund did not produce exact real debt", out.CreditDebt)
	}
	x.f.commit(x.f.player, func(ctx context.Context) error {
		wallet, e := wallet(ctx, mustRetailSession(ctx), scope, "CREDIT")
		if e != nil {
			return e
		}
		if wallet.Balance != 0 || wallet.Held != 0 {
			t.Fatal("refund created negative balance or stole funds")
		}
		return nil
	})
	// A new actually paid SKU purchase settles the real debt before issuing the
	// remaining two credits. No old held/unknown operation is released or rebought.
	next, _ := x.begin("owned_credit_sku")
	paid := x.evidence(next, "invoice_paid", "owned-credit-next-paid", "", time.Time{}, time.Time{})
	// An exact signed new invoice cannot skip repayment of the existing eight
	// credits of debt even through the narrow direct storage INSERT capability.
	k, forged := x.f.within(x.f.player, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		ev := paid.Evidence
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.retail_receipts_v1(tenant_id,principal_id,region,order_id,authority_id,event_id,event_kind,invoice_id,original_invoice_id,refund_id,envelope_json,evidence_hash,actor_principal_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$2)`, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region, next.Binding.OrderID, x.authority.AuthorityID, ev.EventID, ev.Kind, ev.InvoiceID, ev.OriginalInvoiceID, ev.RefundID, string(paid.CanonicalEnvelope), paid.EvidenceHash)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.retail_credit_effects_v1(tenant_id,principal_id,region,authority_id,event_id,nominal_units,wallet_delta,debt_delta,ledger_id)VALUES($1,$2,$3,$4,$5,10,10,0,$6)`, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region, x.authority.AuthorityID, ev.EventID, StableID("ledger", x.f.nonce, "attempt-skip-real-debt"))
		return e
	})
	var guard *pgconn.PgError
	if forged == nil || k != platform.KnownNotCommitted || !errors.As(forged, &guard) || !strings.Contains(guard.Message, "Exact current sole-wallet balance/holds/debt repayment") {
		t.Fatal("direct credit effect bypassed actual debt repayment guard", forged)
	}
	out = x.observe(next, paid)
	if out.CreditDebt != "0" {
		t.Fatal("new real paid credit did not repay debt first")
	}
	x.f.commit(x.f.player, func(ctx context.Context) error {
		w, e := wallet(ctx, mustRetailSession(ctx), scope, "CREDIT")
		if e == nil && w.Balance != 2 {
			t.Fatal("debt repayment credited the full SKU again")
		}
		return e
	})
}
func mustRetailSession(ctx context.Context) platform.Executor {
	tx, _ := platform.Session(ctx)
	return tx
}
