//go:build integration

package postgres_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/adapters/billinghttp"
	commercepg "dreamecho.local/core/internal/commerce/adapters/postgres"
	"dreamecho.local/core/internal/commerce/application/evidencecodec"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	billing "dreamecho.local/core/internal/commerce/domain"
	commerceports "dreamecho.local/core/internal/commerce/ports"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Real Postgres supplier ledger and independent signed loopback receipt; the
// completed AUTHOR generation itself uses the existing local synthetic sender.
func TestAuthorCapabilityInitialSeparateSignedSupplierBilling(t *testing.T) {
	for _, amount := range []string{"0", "1"} {
		t.Run("minor_"+amount, func(t *testing.T) {
			authorCapabilityInitialWithHTTPAndAfter(t, true, nil, nil, func(reg *productionAuthorRegistryFixture) {
				var callID string
				f := reg.execution
				err := f.admin.QueryRow(context.Background(), `SELECT provider_call_id FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&callID)
				if err != nil {
					t.Fatal(err)
				}
				assertAuthorSupplierReceipt(t, reg, callID, "author", amount)
			})
		})
	}
}

type authorSupplierReceiptOptions struct {
	mutateEvidence   func(*billing.ProviderBillingEvidence)
	mutateAfterFirst func(*billing.ProviderBillingEvidence)
	tamperSignature  bool
	expectRejection  bool
	expectCollision  bool
	unitOfWork       func(*pgxpool.Pool, commerceports.ProviderBillingUnitOfWork) commerceports.ProviderBillingUnitOfWork
	scenario         func(*commerce.ProviderBillingService, commerce.ProviderBillingScope, *atomic.Int32)
}

func assertAuthorSupplierReceipt(t *testing.T, reg *productionAuthorRegistryFixture, callID, expectedOrigin, expectedAmount string) {
	assertAuthorSupplierReceiptWithOptions(t, reg, callID, expectedOrigin, expectedAmount, authorSupplierReceiptOptions{})
}

func assertAuthorSupplierReceiptWithOptions(t *testing.T, reg *productionAuthorRegistryFixture, callID, expectedOrigin, expectedAmount string, options authorSupplierReceiptOptions) {
	t.Helper()
	f := reg.execution
	ctx := context.Background()
	var provider string
	err := f.admin.QueryRow(ctx, `SELECT provider_identity FROM dreamecho_commerce.provider_billable_calls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND provider_call_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, callID).Scan(&provider)
	if err != nil {
		t.Fatal(err)
	}
	var beforeHeld, beforeCaptured string
	var beforeTerminals int
	err = f.admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1), (SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1), (SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1)`, f.scope.TenantID).Scan(&beforeTerminals, &beforeHeld, &beforeCaptured)
	if err != nil || beforeTerminals != 1 {
		t.Fatalf("original user settlement: %v", err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestNumber := requests.Add(1)
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer fixture-supplier-secret" {
			http.Error(w, "bad request", 400)
			return
		}
		raw, e := io.ReadAll(io.LimitReader(r.Body, 16385))
		if e != nil {
			http.Error(w, "bad body", 400)
			return
		}
		var lookup billing.ProviderBillingLookup
		if json.Unmarshal(raw, &lookup) != nil || lookup.Binding.Call.ProviderCallID != callID || lookup.Binding.Call.Origin != expectedOrigin {
			http.Error(w, "bad binding", 400)
			return
		}
		now := time.Now().UTC()
		evidence := billing.ProviderBillingEvidence{SchemaVersion: "1", Kind: billing.ProviderBillingKind, Issuer: "fixture_supplier", Audience: billing.ProviderBillingAudience, KeyID: "fixture_key", IssuedAt: now, ExpiresAt: now.Add(time.Minute), Binding: lookup.Binding, State: "final", Invoice: &billing.ProviderBillingInvoiceItem{InvoiceID: "invoice-" + strings.TrimPrefix(digest(callID), "sha256:")[:16], ItemID: "item-fixture", DocumentHash: digest("independent supplier invoice"), Currency: "USD", AmountMinor: expectedAmount, MinorExponent: 2, NoFurtherCost: true, BilledAt: now}}
		if options.mutateEvidence != nil {
			options.mutateEvidence(&evidence)
		}
		if requestNumber > 1 && options.mutateAfterFirst != nil {
			options.mutateAfterFirst(&evidence)
		}
		encoded, e := json.Marshal(evidence)
		if e != nil {
			http.Error(w, "marshal", 500)
			return
		}
		signed, e := billing.BillingCanonical(evidencecodec.New(), encoded)
		if e != nil {
			http.Error(w, "canonical", 500)
			return
		}
		signature := ed25519.Sign(priv, append([]byte("dreamecho.supplier_cost.evidence.v1\n"), signed...))
		if options.tamperSignature {
			signature[0] ^= 1
		}
		envelope, e := json.Marshal(billing.ProviderBillingEnvelope{SchemaVersion: "1", Evidence: signed, Signature: base64.RawURLEncoding.EncodeToString(signature)})
		if e != nil {
			http.Error(w, "envelope", 500)
			return
		}
		envelope, e = billing.BillingCanonical(evidencecodec.New(), envelope)
		if e != nil {
			http.Error(w, "canonical", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(envelope)
	}))
	defer server.Close()
	authID := typed("billingauth", t.Name()+callID)
	config := billinghttp.Config{AuthorityID: authID, Endpoint: server.URL + "/receipt", Issuer: "fixture_supplier", KeyID: "fixture_key", SupplierKey: "fixture_supplier", BillingAccountKey: "fixture_account", ProviderIdentity: provider, Currency: "USD", MinorExponent: 2, CredentialReference: "fixture/supplier", CredentialGeneration: 1, PublicKey: pub, DevelopmentLoopback: true}
	source, err := billinghttp.New(config, func(context.Context, string, uint64) (string, error) { return "fixture-supplier-secret", nil })
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	login := "de_bill_" + strings.TrimPrefix(digest(t.Name()+callID), "sha256:")[:14]
	ident := pgx.Identifier{login}.Sanitize()
	password := fixtureLoginPassword(t)
	if _, err = f.admin.Exec(ctx, "CREATE ROLE "+ident+" LOGIN NOINHERIT NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, e := f.admin.Exec(ctx, "DROP ROLE "+ident); e != nil {
			t.Error(e)
		}
	})
	if _, err = f.admin.Exec(ctx, "GRANT dreamecho_core TO "+ident); err != nil {
		t.Fatal(err)
	}
	cfg := f.admin.Config().Copy()
	cfg.ConnConfig.User = login
	cfg.ConnConfig.Password = password
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	manager, err := platform.NewManager(pool, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.admin.Exec(ctx, `INSERT INTO dreamecho_commerce.provider_billing_authorities(tenant_id,region,authority_id,revision,billing_login,is_current,active,protocol,configuration_hash,endpoint_binding_hash,issuer,audience,key_id,public_key_hash,supplier_key,billing_account_key,provider_identity,currency,minor_exponent,origins,valid_from,valid_until,approval_operation_id,approval_hash) VALUES($1,$2,$3,1,$4,true,true,'signed_cost_lookup_v1',$5,$6,$7,$8,$9,$10,$11,$12,$13,'USD',2,ARRAY[$16],clock_timestamp()-interval '1 minute',clock_timestamp()+interval '1 hour',$14,$15)`, f.scope.TenantID, f.scope.Region, authID, login, source.ConfigurationHash(), source.EndpointBindingHash(), config.Issuer, billing.ProviderBillingAudience, config.KeyID, billing.BillingHash(pub), config.SupplierKey, config.BillingAccountKey, provider, typed("auditop", t.Name()+callID), digest("supplier authority approval"), expectedOrigin)
	if err != nil {
		t.Fatal(err)
	}
	unit := commerceports.ProviderBillingUnitOfWork(commercepg.NewProviderBillingUnitOfWork(manager))
	if options.unitOfWork != nil {
		unit = options.unitOfWork(pool, unit)
	}
	service, err := commerce.NewProviderBillingService(commerce.ProviderBillingConfig{Enabled: true, UnitOfWork: unit, Store: commercepg.NewProviderBillingStore(), Source: source, AuthorityID: authID, Authority: func(ctx context.Context, v commerce.ProviderBillingScope) error {
		return core.New(reg.operator.config).CheckInspectionAuthority(ctx, core.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region})
	}})
	if err != nil {
		t.Fatal(err)
	}
	scope := commerce.ProviderBillingScope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}
	if options.scenario != nil {
		options.scenario(service, scope, &requests)
		return
	}
	first, err := service.Reconcile(ctx, scope, callID)
	if options.expectRejection {
		if !errors.Is(err, billing.ErrProviderBillingInvalid) || first.Phase != "FETCHING" || first.Result != nil || requests.Load() != 1 {
			t.Fatalf("supplier rejection phase=%s result=%+v requests=%d error=%v", first.Phase, first.Result, requests.Load(), err)
		}
		return
	}
	expectedState := "known"
	if options.expectCollision {
		expectedState = "disputed"
	}
	if err != nil || first.Phase != "APPLIED" || first.Result == nil || first.Result.State != expectedState || first.Call.Origin != expectedOrigin || first.Call.ProviderCallID != callID || first.Call.SupplierCurrency != "USD" {
		t.Fatalf("supplier reconcile phase=%s result=%+v error=%v", first.Phase, first.Result, err)
	}
	repeat, err := service.Reconcile(ctx, scope, callID)
	if err != nil || repeat.CommandID != first.CommandID || repeat.Result == nil || repeat.Result.State != expectedState || requests.Load() != 1 {
		t.Fatalf("supplier duplicate phase=%s requests=%d error=%v", repeat.Phase, requests.Load(), err)
	}
	if options.expectCollision {
		var receipts, disputes, terminals int
		var held, captured string
		err = f.admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),(SELECT count(*) FROM dreamecho_commerce.cost_disputes WHERE tenant_id=$1 AND disputed_provider_call_id=$2 AND dispute_kind='invoice_item_collision' AND resolution_state='OPEN'),(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1)`, f.scope.TenantID, callID).Scan(&receipts, &disputes, &terminals, &held, &captured)
		if err != nil || receipts != 0 || disputes != 1 || terminals != beforeTerminals || held != beforeHeld || captured != beforeCaptured {
			t.Fatalf("supplier collision receipts=%d disputes=%d terminals=%d held=%s captured=%s error=%v", receipts, disputes, terminals, held, captured, err)
		}
		return
	}
	var receipts, terminals int
	var amount, currency, origin, held, captured string
	err = f.admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT amount_units::text FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),(SELECT currency FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),(SELECT call_origin FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1)`, f.scope.TenantID, callID).Scan(&receipts, &terminals, &amount, &currency, &origin, &held, &captured)
	if err != nil || receipts != 1 || terminals != beforeTerminals || amount != expectedAmount || currency != "USD" || origin != expectedOrigin || held != beforeHeld || captured != beforeCaptured {
		t.Fatalf("separate ledgers receipts=%d terminals=%d amount=%s currency=%s origin=%s held=%s captured=%s error=%v", receipts, terminals, amount, currency, origin, held, captured, err)
	}
}
