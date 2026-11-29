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
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestRetailPurchaseRealPGRetainsAtMost128PeriodsWithoutTruncation(t *testing.T) {
	x := newRetailPGFixture(t)
	for i := 0; i < 127; i++ {
		x.f.grant("operations_grant", fmt.Sprintf("owned_retail_capacity_%03d", i), time.Hour)
	}
	o, _ := x.begin(x.f.approved.Benefits.Subscription.Key)
	now := time.Now().UTC().Truncate(time.Microsecond)
	x.observe(o, x.evidence(o, "invoice_paid", "owned-capacity-cycle-1", "", now.Add(-time.Second), now.AddDate(0, 1, 0)))
	next := x.evidence(o, "invoice_paid", "owned-capacity-cycle-2", "", now.AddDate(0, 1, 0), now.AddDate(0, 2, 0))
	k, e := x.f.within(x.f.player, func(ctx context.Context) error {
		_, e := x.store.Observe(ctx, x.actor, o.Binding.OrderID, next)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("129th live period truncated/adopted instead of rejected")
	}
	x.f.commit(x.f.player, func(ctx context.Context) error {
		rows, e := x.f.store.ReadAccount(ctx, x.f.player, x.f.player.PrincipalID)
		if e == nil && (len(rows.Periods) != 128 || rows.Control.EntitlementRevision != 128) {
			t.Fatal("capacity rejection changed the original retained entitlement state")
		}
		return e
	})
}
func TestRetailPurchaseRealPGCancelFutureRenewalPreservesPaidPeriod(t *testing.T) {
	x := newRetailPGFixture(t)
	o, _ := x.begin(x.f.approved.Benefits.Subscription.Key)
	now := time.Now().UTC().Truncate(time.Microsecond)
	x.observe(o, x.evidence(o, "invoice_paid", "owned-cancel-paid", "", now.Add(-time.Second), now.AddDate(0, 1, 0)))
	cancel := domain.RetailDispatch{SchemaVersion: "1", Kind: "cancel", CommandID: StableID("purchasecommand", x.f.nonce, "cancel"), OriginalKey: "owned_cancel_renewal_original", Binding: o.Binding}
	raw, _ := domain.RetailCanonical(evidencecodec.New(), cancel)
	cancel.PayloadHash = domain.BillingHash(raw)
	x.f.commit(x.f.player, func(ctx context.Context) error {
		_, fresh, e := x.store.Consume(ctx, x.actor, o.Binding.OrderID, cancel)
		if e == nil && !fresh {
			t.Fatal("new cancellation was not fresh")
		}
		return e
	})
	v := x.evidence(o, "cancelled", "", "", time.Time{}, time.Time{})
	out := x.observe(o, v)
	if out.Cancellation != "cancelled" || out.State != "PAID" {
		t.Fatal("cancel future renewal revoked a paid period")
	}
	x.f.commit(x.f.player, func(ctx context.Context) error {
		inputs, e := x.f.service.ReadOwnInputs(ctx, x.f.player)
		if e == nil && (inputs.EntitlementRevision != 1 || len(inputs.GrantedModeKeys) == 0) {
			t.Fatal("renewal cancellation rewrote historical paid benefits")
		}
		return e
	})
}
func TestRetailPurchaseRealPGConcurrentOriginalKeyHasOneOrderAndConsumption(t *testing.T) {
	x := newRetailPGFixture(t)
	var products []domain.RetailProduct
	x.f.commit(x.f.player, func(ctx context.Context) error {
		var e error
		products, e = x.store.Catalog(ctx, x.actor, x.authority.AuthorityID)
		return e
	})
	if len(products) == 0 {
		t.Fatal("actual product unavailable")
	}
	product := products[0]
	q := domain.RetailCreateRequest{SchemaVersion: "1", ProductKey: product.ProductKey, PolicyTag: product.PolicyTag, BenefitsHash: product.BenefitsHash}
	type result struct {
		order domain.RetailOrder
		fresh bool
		pid   uint32
		err   error
		k     platform.CommitKnowledge
	}
	ready := make(chan struct{})
	entered := make(chan uint32, 2)
	compete := make(chan struct{})
	results := make(chan result, 2)
	for range 2 {
		go func() {
			<-ready
			var value result
			value.k, value.err = x.f.within(x.f.player, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				if e := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&value.pid); e != nil {
					entered <- 0
					return e
				}
				entered <- value.pid
				<-compete
				var e error
				value.order, value.fresh, e = x.store.Begin(ctx, x.actor, x.authority.AuthorityID, "owned_concurrent_original_key", q)
				return e
			})
			results <- value
		}()
	}
	close(ready)
	firstPID, secondPID := <-entered, <-entered
	close(compete)
	a, b := <-results, <-results
	if firstPID == 0 || secondPID == 0 || firstPID == secondPID {
		t.Fatal("actual overlapping transactions need two real PostgreSQL backends")
	}
	if a.err != nil || b.err != nil || a.k != platform.Committed || b.k != platform.Committed || a.order.Binding.OrderID != b.order.Binding.OrderID || a.fresh == b.fresh {
		t.Fatal("original purchase was not atomic across actual transactions", a.err, b.err)
	}
	t.Log("actual PostgreSQL purchase contender PIDs", a.pid, b.pid)
}
func TestRetailPurchaseRealPGWrongPriceWorldContextAndRuntimeAuthorityAreRejected(t *testing.T) {
	x := newRetailPGFixture(t)
	var p []domain.RetailProduct
	x.f.commit(x.f.player, func(ctx context.Context) error {
		var e error
		p, e = x.store.Catalog(ctx, x.actor, x.authority.AuthorityID)
		return e
	})
	if len(p) == 0 {
		t.Fatal("actual catalog missing")
	}
	q := domain.RetailCreateRequest{SchemaVersion: "1", ProductKey: p[0].ProductKey, PolicyTag: p[0].PolicyTag, BenefitsHash: "sha256:" + strings.Repeat("b", 64)}
	k, e := x.f.within(x.f.player, func(ctx context.Context) error {
		_, _, e := x.store.Begin(ctx, x.actor, x.authority.AuthorityID, "owned_wrong_product_price_key", q)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("unapproved product snapshot became an order")
	}
	k, e = x.f.within(x.f.player, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `SELECT set_config('dreamecho.instance_id',$1,true),set_config('dreamecho.branch_id',$2,true)`, StableID("instance", x.f.nonce), StableID("branch", x.f.nonce)); e != nil {
			return e
		}
		_, e := x.store.Catalog(ctx, x.actor, x.authority.AuthorityID)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("a World context was repurposed for account payment")
	}
	for _, role := range []string{"dreamecho_runtime", "dreamecho_job_discovery"} {
		var leaked bool
		if e = x.f.admin.QueryRow(context.Background(), `SELECT has_function_privilege($1,'dreamecho_commerce.retail_observe_v1(text,text,text,text,text,text)','EXECUTE')OR has_table_privilege($1,'dreamecho_commerce.retail_receipts_v1','SELECT,INSERT,UPDATE,DELETE')`, role).Scan(&leaked); e != nil || leaked {
			t.Fatal("runtime acquired retail financial authority", role, e)
		}
	}
}
func TestRetailPurchaseRealPGRefundLeavesActualAcceptedReservationIntact(t *testing.T) {
	operation := operationActualFixture(t, 8, nil)
	f := operation.f
	buyer := domain.PerformanceActor{TenantID: operation.actor.TenantID, PrincipalID: operation.actor.PrincipalID, Region: operation.actor.Region, RequiredRole: "PLAYER", SessionEpoch: 1, AuthorizationVersion: 1}
	if _, e := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'PLAYER',1,clock_timestamp()+interval '1 hour')`, buyer.TenantID, buyer.PrincipalID, buyer.Region, performanceTestID(t, "membership")); e != nil {
		t.Fatal(e)
	}
	f.player = buyer
	pub, private, _ := ed25519.GenerateKey(rand.Reader)
	h := "sha256:" + strings.Repeat("c", 64)
	authority := domain.RetailAuthority{AuthorityID: StableID("paymentauth", f.nonce, "held"), Revision: 1, ConfigurationHash: h, EndpointBindingHash: h, MerchantID: "owned-held-merchant", MerchantAccount: "owned-held-account", Issuer: "owned-held-issuer", KeyID: "owned-held-key", PublicKeyHash: domain.BillingHash(pub), Currency: "USD", CheckoutOrigin: "https://checkout.example.invalid"}
	raw, _ := domain.RetailCanonical(evidencecodec.New(), authority)
	if _, e := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.retail_payment_authorities_v1(tenant_id,region,authority_id,revision,service_login,active,is_current,authority_json,valid_from,valid_until,approval_operation_id,approval_hash)VALUES($1,$2,$3,1,$4,true,true,$5::jsonb,clock_timestamp()-interval '1 minute',clock_timestamp()+interval '1 hour',$6,$7)`, buyer.TenantID, buyer.Region, authority.AuthorityID, f.core.Config().ConnConfig.User, raw, StableID("operation", f.nonce, "held-registry"), h); e != nil {
		t.Fatal(e)
	}
	x := &retailPGFixture{f: f, store: NewRetailPurchaseStore(), authority: authority, private: private, actor: domain.RetailActor{TenantID: buyer.TenantID, PrincipalID: buyer.PrincipalID, OwnerPrincipalID: buyer.PrincipalID, Region: buyer.Region, Role: "PLAYER", SessionEpoch: 1, AuthorizationVersion: 1}}
	scope := ports.Scope{TenantID: buyer.TenantID, PrincipalID: buyer.PrincipalID, Region: buyer.Region}
	f.commit(buyer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return ensureAccounts(ctx, tx, scope, "CREDIT")
	})
	if _, e := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.retail_credit_skus_v1(tenant_id,region,sku_key,revision,enabled,label_json,currency,amount_minor,credit_units,approval_hash)VALUES($1,$2,'owned_held_credit_sku',1,true,'{"en":"Owned held-funds test","zh":"已预留资金测试"}'::jsonb,'USD',1,10,$3)`, buyer.TenantID, buyer.Region, h); e != nil {
		t.Fatal(e)
	}
	order, _ := x.begin("owned_held_credit_sku")
	x.observe(order, x.evidence(order, "invoice_paid", "owned-held-credit-invoice", "", time.Time{}, time.Time{}))
	operationAdmit(t, operation)
	out := x.observe(order, x.evidence(order, "refund", "owned-held-credit-refund", "owned-held-credit-invoice", time.Time{}, time.Time{}))
	if out.CreditDebt != "8" {
		t.Fatal("refund did not leave exact reserved-credit debt")
	}
	f.commit(buyer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		wallet, e := wallet(ctx, tx, scope, "CREDIT")
		if e != nil {
			return e
		}
		if wallet.Balance != 8 || wallet.Held != 8 || wallet.Available != 0 {
			t.Fatal("refund stole/released an actual accepted reservation")
		}
		var held string
		if e = tx.QueryRow(ctx, `SELECT held_units::text FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND reservation_id=$4`, buyer.TenantID, buyer.PrincipalID, buyer.Region, operation.approved.ReservationID).Scan(&held); e == nil && held != "8" {
			t.Fatal("original account_holds aggregate changed")
		}
		return e
	})
}
