//go:build integration

package postgres

import (
	"context"
	"dreamecho.local/core/internal/commerce/application/evidencecodec"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
)

// Genuine PostgreSQL storage/RLS coverage; no actual payment provider is called.
func TestRetailPurchaseRealPGDisplayClipsSubjectAndActualCheckoutExpiry(t *testing.T) {
	x := newRetailPGFixture(t)
	o, _ := x.begin(x.f.approved.Benefits.Subscription.Key)
	x.observe(o, x.evidence(o, "checkout", "", "", time.Time{}, time.Time{}))
	subjectUntil := time.Now().UTC().Add(2 * time.Second)
	x.f.commit(x.f.player, func(ctx context.Context) error {
		lease, e := x.store.DisplayLease(ctx, x.actor, subjectUntil, []string{o.Binding.OrderID})
		if e == nil && (lease.MaxAgeMs > 2000 || lease.ExpiresAt.After(subjectUntil) || len(lease.Checkouts) != 1 || !lease.Checkouts[0].Available || lease.Checkouts[0].ExpiresAt == nil || !lease.Checkouts[0].ExpiresAt.After(lease.ExpiresAt)) {
			t.Fatal("display extended the subject or replaced the independent provider expiry")
		}
		return e
	})
	if _, e := x.f.admin.Exec(context.Background(), `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '2 seconds' WHERE(tenant_id,principal_id,region)=($1,$2,$3)`, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region); e != nil {
		t.Fatal(e)
	}
	x.f.commit(x.f.player, func(ctx context.Context) error {
		lease, e := x.store.DisplayLease(ctx, x.actor, time.Now().Add(time.Hour), []string{o.Binding.OrderID})
		if e == nil && lease.MaxAgeMs > 2000 {
			t.Fatal("display outlived the actual current membership")
		}
		return e
	})
}

func TestRetailPurchaseRealPGFinanceDisplayNeedsIndependentCurrentReadGrant(t *testing.T) {
	x := newRetailPGFixture(t)
	o, _ := x.begin(x.f.approved.Benefits.Subscription.Key)
	a := x.actor
	a.PrincipalID, a.Role = x.f.issuer.PrincipalID, "OPERATOR"
	until := time.Now().UTC().Add(3 * time.Second)
	grant := StableID("grant", x.f.nonce, "retail-display")
	if _, e := x.f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.retail_finance_grants_v1(tenant_id,region,finance_principal_id,owner_principal_id,grant_id,permission,service_login,valid_until,approval_operation_id,approval_hash)VALUES($1,$2,$3,$4,$5,'read',$6,$7,$8,$9)`, a.TenantID, a.Region, a.PrincipalID, a.OwnerPrincipalID, grant, x.f.core.Config().ConnConfig.User, until, StableID("operation", x.f.nonce, "display-grant"), x.authority.ConfigurationHash); e != nil {
		t.Fatal(e)
	}
	x.f.commit(x.f.issuer, func(ctx context.Context) error {
		lease, e := x.store.DisplayLease(ctx, a, time.Now().Add(time.Hour), []string{o.Binding.OrderID})
		if e == nil && (lease.ExpiresAt.After(until) || lease.MaxAgeMs > 3000) {
			t.Fatal("finance display outlived its read grant")
		}
		return e
	})
	if _, e := x.f.admin.Exec(context.Background(), `UPDATE dreamecho_commerce.retail_finance_grants_v1 SET revoked_at=clock_timestamp() WHERE(tenant_id,region,grant_id)=($1,$2,$3)`, a.TenantID, a.Region, grant); e != nil {
		t.Fatal(e)
	}
	k, e := x.f.within(x.f.issuer, func(ctx context.Context) error {
		_, e := x.store.DisplayLease(ctx, a, time.Now().Add(time.Hour), []string{o.Binding.OrderID})
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("revoked finance grant authorized a new financial display")
	}
}

func TestRetailPurchaseRealPGAlreadyRefundedInvoiceCannotConsumeAnotherProviderRequest(t *testing.T) {
	x := newRetailPGFixture(t)
	o, _ := x.begin(x.f.approved.Benefits.Subscription.Key)
	now := time.Now().UTC()
	x.observe(o, x.evidence(o, "invoice_paid", "owned-refund-once-invoice", "", now.Add(-time.Second), now.AddDate(0, 1, 0)))
	x.observe(o, x.evidence(o, "refund", "owned-refund-once-reversal", "owned-refund-once-invoice", time.Time{}, time.Time{}))
	a := x.actor
	a.PrincipalID, a.Role = x.f.issuer.PrincipalID, "OPERATOR"
	if _, e := x.f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.retail_finance_grants_v1(tenant_id,region,finance_principal_id,owner_principal_id,grant_id,permission,service_login,valid_until,approval_operation_id,approval_hash)VALUES($1,$2,$3,$4,$5,'refund',$6,clock_timestamp()+interval '1 hour',$7,$8)`, a.TenantID, a.Region, a.PrincipalID, a.OwnerPrincipalID, StableID("grant", x.f.nonce, "refund-once"), x.f.core.Config().ConnConfig.User, StableID("operation", x.f.nonce, "refund-once-grant"), x.authority.ConfigurationHash); e != nil {
		t.Fatal(e)
	}
	d := domain.RetailDispatch{SchemaVersion: "1", Kind: "refund", CommandID: StableID("purchasecommand", x.f.nonce, "refund-after-actual"), OriginalKey: "owned_different_refund_original", Binding: o.Binding, InvoiceID: "owned-refund-once-invoice", Reason: "customer_request"}
	raw, _ := domain.RetailCanonical(evidencecodec.New(), d)
	d.PayloadHash = domain.BillingHash(raw)
	k, e := x.f.within(x.f.issuer, func(ctx context.Context) error { _, _, e := x.store.Consume(ctx, a, o.Binding.OrderID, d); return e })
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("already reversed invoice produced a second outbound refund permit")
	}
}
