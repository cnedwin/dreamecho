//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func quotePeerSourcePolicyUpdate(t *testing.T, f *performanceAccountFixture, p quotePolicyFixture, ctx context.Context) error {
	t.Helper()
	var body map[string]any
	if json.Unmarshal(f.policyJSON, &body) != nil {
		t.Fatal("policy decode")
	}
	body["models"].([]any)[0].(map[string]any)["label"].(map[string]any)["en"] = "independent raw source barrier peer update"
	raw := performanceTestCanonical(t, body)
	tx, _ := platform.Session(ctx)
	at, e := f.store.ReadClock(ctx)
	if e != nil {
		return e
	}
	id := performanceTestID(t, "operation")
	h := performanceRawHash(raw)
	var tag string
	if e = tx.QueryRow(ctx, `SELECT dreamecho_operations.performance_policy_entity_tag($1,2,$2)`, p.ref.PolicyID, h).Scan(&tag); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_bodies VALUES($1,$2,$3,$4)`, f.issuer.TenantID, f.issuer.Region, h, string(raw)); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_revisions VALUES($1,$2,$3,2,$4,$5,$6,$7,$8,'performance_policy.update')`, f.issuer.TenantID, f.issuer.Region, p.ref.PolicyID, h, tag, f.issuer.PrincipalID, at, id); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_commands(tenant_id,region,principal_id,operation_id,operation_kind,idempotency_key,request_fingerprint,policy_id,previous_revision,previous_etag,revision,accepted_session_epoch,accepted_authorization_version,published_at)VALUES($1,$2,$3,$4,'performance_policy.update',$5,dreamecho_operations.performance_policy_fingerprint('performance_policy.update',$6,$7,$8),$6,1,$7,2,1,1,$9)`, f.issuer.TenantID, f.issuer.Region, f.issuer.PrincipalID, id, "quote_raw_review_update_"+f.nonce, p.ref.PolicyID, p.tag, string(raw), at); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.performance_policy_heads SET revision=2,operation_id=$3 WHERE tenant_id=$1 AND region=$2`, f.issuer.TenantID, f.issuer.Region, id)
	return e
}
func quotePeerSourceGrant(t *testing.T, f *performanceAccountFixture, a domain.PerformanceChargeActor, p quotePolicyFixture, ctx context.Context) error {
	t.Helper()
	var body struct {
		Subscriptions []domain.PerformanceSubscriptionSnapshot `json:"subscriptions"`
		QuotaPolicies []domain.PerformanceQuotaSnapshot        `json:"quotaPolicies"`
	}
	if json.Unmarshal(f.policyJSON, &body) != nil || len(body.Subscriptions) == 0 {
		t.Fatal("subscription decode")
	}
	b := domain.PerformanceBenefitSnapshot{SchemaVersion: "1", SourcePolicy: p.ref, Subscription: body.Subscriptions[0], QuotaPolicies: []domain.PerformanceQuotaSnapshot{}}
	for _, key := range b.Subscription.QuotaPolicyKeys {
		for _, r := range body.QuotaPolicies {
			if r.Key == key {
				b.QuotaPolicies = append(b.QuotaPolicies, r)
			}
		}
	}
	raw := performanceTestCanonical(t, b)
	approved := domain.ApprovedSubscriptionSnapshot{SourcePolicy: p.ref, PolicyETag: p.tag, Benefits: b, CanonicalBenefitsJSON: raw, BenefitsHash: performanceRawHash(raw)}
	at, e := f.store.ReadClock(ctx)
	if e != nil {
		return e
	}
	scope, e := performanceScope(f.issuer, f.issuer.PrincipalID)
	if e != nil {
		return e
	}
	request := domain.GrantAccountEntitlementRequest{TargetPrincipalID: a.PrincipalID, SubscriptionOfferKey: b.Subscription.Key, ValidFrom: at.Format(time.RFC3339Nano), ValidUntil: at.Add(time.Hour).Format(time.RFC3339Nano), Origin: "operations_grant", IssuerScopeHash: scope}
	c, e := f.service.DecodeGrant(performanceTestCanonical(t, request), "quote_raw_review_grant_01", p.tag)
	if e != nil {
		return e
	}
	_, e = f.service.Grant(ctx, f.issuer, c, approved)
	return e
}
func TestPerformanceQuoteStorageRawSourceLocksBlockRealPeerMutations(t *testing.T) {
	for _, kind := range []string{"raw-catalog-update", "raw-account-grant", "append-catalog-update", "append-account-grant"} {
		t.Run(kind, func(t *testing.T) {
			f, a := quoteAuthorFixture(t)
			a.Intent, a.PurposeKind = "quote_create", "account_generation"
			p := quoteSeedPolicy(t, f)
			r := quotePrepared(t, f, a, p, "quote_raw_review_barrier_01")
			var pk platform.CommitKnowledge
			var peerError error
			rollback := errors.New("independent raw quote lock probe rollback")
			k, e := quoteWithin(f, a, func(ctx context.Context) error {
				if strings.HasPrefix(kind, "append-") {
					if _, e := NewPerformanceQuoteStore().AppendPerformanceQuote(ctx, a, r); e != nil {
						return e
					}
				} else if e := quoteRawRows(ctx, r, true, true); e != nil {
					return e
				}
				pk, peerError = f.within(f.issuer, func(peer context.Context) error {
					tx, _ := platform.Session(peer)
					if _, e := tx.Exec(peer, `SET LOCAL lock_timeout='100ms'`); e != nil {
						return e
					}
					if strings.HasSuffix(kind, "catalog-update") {
						return quotePeerSourcePolicyUpdate(t, f, p, peer)
					}
					return quotePeerSourceGrant(t, f, a, p, peer)
				})
				t.Logf("rawQuoteInserted=true peer=%s knowledge=%s error=%v", kind, pk, peerError)
				return rollback
			})
			if k != platform.KnownNotCommitted || !errors.Is(e, rollback) {
				t.Fatalf("raw probe unexpected outcome %s %v", k, e)
			}
			var pe *pgconn.PgError
			if pk != platform.KnownNotCommitted || !errors.As(peerError, &pe) || pe.Code != "55P03" {
				t.Fatalf("raw quote omitted shared source gate; real peer mutation was not blocked: %s %v", pk, peerError)
			}
		})
	}
}
