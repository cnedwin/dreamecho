//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Capture only replaces the final write. All real actor, source, account,
// clock and quota reads, plus the facade's exact response proof, still run.
type quoteCaptureStore struct {
	*PerformanceQuoteStore
	record domain.PersistPerformanceQuote
}

func (s *quoteCaptureStore) AppendPerformanceQuote(_ context.Context, _ domain.PerformanceChargeActor, r domain.PersistPerformanceQuote) (domain.PerformanceQuoteOriginal, error) {
	s.record = r
	return domain.PerformanceQuoteOriginal{Located: true, Record: r}, nil
}

func quotePrepared(t *testing.T, f *performanceAccountFixture, a domain.PerformanceChargeActor, p quotePolicyFixture, key string) domain.PersistPerformanceQuote {
	t.Helper()
	s := &quoteCaptureStore{PerformanceQuoteStore: NewPerformanceQuoteStore()}
	service := facade.NewPerformanceQuoteService(s, f.validator, facade.PerformanceQuoteOptions{})
	quoteCommit(t, f, a, func(ctx context.Context) error {
		c, approval := quoteIssueInputs(t, f, a, p, service, ctx, key)
		_, e := service.IssueQuote(ctx, a, c, approval)
		return e
	})
	return s.record
}

func quoteRehashResponse(t *testing.T, r *domain.PersistPerformanceQuote) {
	t.Helper()
	r.CanonicalResponseJSON = performanceTestCanonical(t, r.Result)
	r.ResponseHash = performanceRawHash(r.CanonicalResponseJSON)
}

func quoteRehashTerms(t *testing.T, f *performanceAccountFixture, r *domain.PersistPerformanceQuote) {
	t.Helper()
	r.CanonicalTermsJSON = performanceTestCanonical(t, r.Result.Quote.Terms)
	r.TermsHash = performanceRawHash(r.CanonicalTermsJSON)
	m := &r.Result.Quote.Metadata
	m.ContentHash = r.TermsHash
	r.Result.Receipt.QuoteContentHash = r.TermsHash
	if e := f.admin.QueryRow(context.Background(), `SELECT dreamecho_commerce.performance_quote_etag($1,$2,$3,$4)`, m.QuoteID, r.TermsHash, m.IssuedAt, m.ExpiresAt).Scan(&m.ETag); e != nil {
		t.Fatal(e)
	}
	quoteRehashResponse(t, r)
}

// These deliberately bypass the Go store/facade. The real non-owner Core
// connection must reject malformed rows or a missing half at COMMIT.
func quoteRawRows(ctx context.Context, r domain.PersistPerformanceQuote, quote, command bool) error {
	tx, _ := platform.Session(ctx)
	a, m := r.Actor, r.Result.Quote.Metadata
	if quote {
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_retail_quotes(tenant_id,principal_id,region,quote_id,operation_id,required_role,purpose_kind,instance_id,branch_id,owner_scope_hash,source_policy_id,source_policy_revision,source_policy_hash,source_policy_etag,entitlement_revision,preference_revision,preference_tag,catalog_tag,accepted_session_epoch,accepted_authorization_version,terms_json,terms_hash,private_json,private_hash,issued_at_text,expires_at_text,etag,allow_development_fixture_benefits)VALUES($1,$2,$3,$4,$5,$6,$7,nullif($8,''),nullif($9,''),$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28)`, a.TenantID, a.PrincipalID, a.Region, m.QuoteID, r.Result.Receipt.OperationID, a.RequiredRole, a.PurposeKind, a.InstanceID, a.BranchID, r.Command.Request.OwnerScopeHash, r.Approval.SourcePolicy.PolicyID, r.Approval.SourcePolicy.Revision, r.Approval.SourcePolicy.ContentHash, r.Approval.PolicyETag, r.Approval.EntitlementRevision, r.Approval.PreferenceRevision, r.Approval.PreferenceTag, r.Approval.CatalogTag, a.SessionEpoch, a.AuthorizationVersion, string(r.CanonicalTermsJSON), r.TermsHash, string(r.CanonicalPrivateJSON), r.PrivateHash, m.IssuedAt, m.ExpiresAt, m.ETag, r.Approval.AllowDevelopmentFixtureBenefits)
		if e != nil {
			return e
		}
	}
	if command {
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_retail_quote_commands(tenant_id,principal_id,region,operation_id,operation_type,target_id,idempotency_key,request_fingerprint,quote_id,request_json,response_json,response_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, a.TenantID, a.PrincipalID, a.Region, r.Result.Receipt.OperationID, r.Command.OperationType, r.Command.TargetID, r.Command.IdempotencyKey, r.Command.RequestFingerprint, m.QuoteID, string(r.Command.CanonicalRequestJSON), string(r.CanonicalResponseJSON), r.ResponseHash)
		return e
	}
	return nil
}

func quoteNoRows(t *testing.T, f *performanceAccountFixture) {
	t.Helper()
	var quotes, commands int
	if e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_retail_quote_commands WHERE tenant_id=$1)`, f.player.TenantID).Scan(&quotes, &commands); e != nil || quotes+commands != 0 {
		t.Fatalf("failed write left partial quote/original %d/%d: %v", quotes, commands, e)
	}
}

func TestPerformanceQuoteStorageRawClosureAndCalendarProjection(t *testing.T) {
	for _, kind := range []string{"quote-only", "command-only", "wrong-source-etag", "wrong-fingerprint", "wrong-receipt", "wrong-private-owner", "private-source-hash", "public-day-start", "public-month-end", "quota-evaluated-at"} {
		t.Run(kind, func(t *testing.T) {
			f, a := quoteAuthorFixture(t)
			a.Intent, a.PurposeKind = "quote_create", "account_generation"
			p := quoteSeedPolicy(t, f)
			r := quotePrepared(t, f, a, p, "quote_raw_guard_"+strings.ReplaceAll(kind, "-", "_"))
			switch kind {
			case "wrong-source-etag":
				r.Approval.PolicyETag = `"dreamecho-performance-policy-` + strings.Repeat("0", 64) + `"`
			case "wrong-fingerprint":
				r.Command.RequestFingerprint = "sha256:" + strings.Repeat("0", 64)
			case "wrong-receipt":
				r.Result.Receipt.TargetID = "performance-quotes"
				quoteRehashResponse(t, &r)
			case "wrong-private-owner", "private-source-hash":
				var private map[string]any
				if json.Unmarshal(r.CanonicalPrivateJSON, &private) != nil {
					t.Fatal("private decode")
				}
				if kind == "wrong-private-owner" {
					private["actor"].(map[string]any)["principalId"] = f.player.PrincipalID
				} else {
					private["approval"].(map[string]any)["sourcePolicy"].(map[string]any)["contentHash"] = "sha256:" + strings.Repeat("0", 64)
				}
				r.CanonicalPrivateJSON = performanceTestCanonical(t, private)
				r.PrivateHash = performanceRawHash(r.CanonicalPrivateJSON)
			case "public-day-start":
				r.Result.Quote.Terms.Quota.Windows[0].StartsAt = "2000-01-01T00:00:00Z"
				quoteRehashTerms(t, f, &r)
			case "public-month-end":
				r.Result.Quote.Terms.Quota.Windows[1].EndsAt = "2000-02-01T00:00:00Z"
				quoteRehashTerms(t, f, &r)
			case "quota-evaluated-at":
				r.Result.Quote.Terms.Quota.EvaluatedAt = "2000-01-01T00:00:00Z"
				quoteRehashTerms(t, f, &r)
			}
			k, e := quoteWithin(f, a, func(ctx context.Context) error {
				return quoteRawRows(ctx, r, kind != "command-only", kind != "quote-only")
			})
			var pe *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" && pe.Code != "23503" {
				t.Fatalf("raw malformed %s committed or wrong rejection: %s %v", kind, k, e)
			}
			quoteNoRows(t, f)
		})
	}
}

func TestPerformanceQuoteStorageLiveCapacityIncludes64AndSerializesLastSlot(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	a.Intent, a.PurposeKind = "quote_create", "account_generation"
	p := quoteSeedPolicy(t, f)
	s := facade.NewPerformanceQuoteService(NewPerformanceQuoteStore(), f.validator, facade.PerformanceQuoteOptions{})
	var expiredCommand domain.PerformanceQuoteCommand
	quoteCommit(t, f, a, func(ctx context.Context) error {
		c, approval := quoteIssueInputs(t, f, a, p, s, ctx, "quote_expiring_receipt_01")
		expiredCommand = c
		at, e := NewPerformanceQuoteStore().ReadPerformanceQuoteClock(ctx)
		if e != nil {
			return e
		}
		until := at.Add(time.Second)
		approval.AdmissionValidUntil = &until
		_, e = s.IssueQuote(ctx, a, c, approval)
		return e
	})
	// A real short-lived quote expires without mutation or cleanup of its receipt.
	if _, e := f.admin.Exec(context.Background(), `SELECT pg_sleep(1.01)`); e != nil {
		t.Fatal(e)
	}
	quoteCommit(t, f, a, func(ctx context.Context) error {
		for i := 0; i < 63; i++ {
			c, approval := quoteIssueInputs(t, f, a, p, s, ctx, fmt.Sprintf("quote_capacity_%04d", i))
			if _, e := s.IssueQuote(ctx, a, c, approval); e != nil {
				return e
			}
		}
		return nil
	})
	type outcome struct {
		key string
		k   platform.CommitKnowledge
		e   error
	}
	results := make(chan outcome, 2)
	var start sync.WaitGroup
	start.Add(1)
	for i := 0; i < 2; i++ {
		go func(i int) {
			start.Wait()
			key := fmt.Sprintf("quote_last_slot_%04d", i)
			k, e := quoteWithin(f, a, func(ctx context.Context) error {
				c, approval := quoteIssueInputs(t, f, a, p, s, ctx, key)
				_, e := s.IssueQuote(ctx, a, c, approval)
				return e
			})
			results <- outcome{key: key, k: k, e: e}
		}(i)
	}
	start.Done()
	winner := ""
	for i := 0; i < 2; i++ {
		r := <-results
		if r.e == nil && r.k == platform.Committed {
			if winner != "" {
				t.Fatal("two writers exceeded the last live slot")
			}
			winner = r.key
		} else if r.k != platform.KnownNotCommitted || !errors.Is(r.e, domain.ErrPerformanceQuotaUnsupported) {
			t.Fatalf("capacity rejection did not preserve finite service error: %s %v", r.k, r.e)
		}
	}
	if winner == "" {
		t.Fatal("inclusive 64th slot rejected both writers")
	}
	quoteCommit(t, f, a, func(ctx context.Context) error {
		c, approval := quoteIssueInputs(t, f, a, p, s, ctx, winner)
		_, e := s.IssueQuote(ctx, a, c, approval)
		return e
	})
	originalActor := a
	originalActor.Intent, originalActor.PurposeKind = "quote_original", ""
	quoteCommit(t, f, originalActor, func(ctx context.Context) error {
		q := domain.PerformanceQuoteOriginalQuery{OperationType: expiredCommand.OperationType, TargetID: expiredCommand.TargetID, IdempotencyKey: expiredCommand.IdempotencyKey, RequestFingerprint: expiredCommand.RequestFingerprint, OwnerScopeHash: expiredCommand.Request.OwnerScopeHash}
		old, e := s.InspectOriginal(ctx, originalActor, q)
		if e == nil && !old.Located {
			t.Fatal("expired immutable receipt not located")
		}
		return e
	})
	var all, live, commands int
	if e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1 AND expires_at_ns>extract(epoch FROM clock_timestamp())*1000000000),(SELECT count(*) FROM dreamecho_commerce.performance_retail_quote_commands WHERE tenant_id=$1)`, a.TenantID).Scan(&all, &live, &commands); e != nil || all != 65 || live != 64 || commands != 65 {
		t.Fatalf("expired immutable original/live capacity %d/%d/%d %v", all, live, commands, e)
	}
}

func quoteQuotaRule() domain.PerformanceQuotaSnapshot {
	hardDay, hardMonth, freeDay := uint64(10), uint64(100), uint64(1)
	offer := "quote_ugc"
	return domain.PerformanceQuotaSnapshot{Key: "quote_shared_limit", Capability: "ugc_text", Scope: "account_offer", OfferKey: &offer, DailyHardLimit: &hardDay, MonthlyHardLimit: &hardMonth, DailyFreeLimit: &freeDay}
}

func quoteSeedUsedAllowance(t *testing.T, f *performanceAccountFixture, a domain.PerformanceChargeActor, key string) {
	t.Helper()
	for _, w := range quoteWindows(time.Now().UTC(), key) {
		if _, e := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end,hard_used,free_used)VALUES($1,$2,$3,$4,$5,$6::date,$7::date,1,1)`, a.TenantID, a.PrincipalID, a.Region, key, w.Kind, w.StartsAt.Format("2006-01-02"), w.EndsAt.Format("2006-01-02")); e != nil {
			t.Fatal(e)
		}
	}
}

func TestPerformanceQuoteStorageActualFreeAndExhaustedPaidKeepCandidate(t *testing.T) {
	for _, exhausted := range []bool{false, true} {
		t.Run(fmt.Sprint(exhausted), func(t *testing.T) {
			f, a := quoteAuthorFixture(t)
			a.Intent, a.PurposeKind = "quote_create", "account_generation"
			rule := quoteQuotaRule()
			p := quoteSeedPolicyWithQuota(t, f, 7, []domain.PerformanceQuotaSnapshot{rule})
			if exhausted {
				quoteSeedUsedAllowance(t, f, a, rule.Key)
			}
			s := facade.NewPerformanceQuoteService(NewPerformanceQuoteStore(), f.validator, facade.PerformanceQuoteOptions{})
			quoteCommit(t, f, a, func(ctx context.Context) error {
				c, approval := quoteIssueInputs(t, f, a, p, s, ctx, "quote_actual_free_candidate_01")
				out, e := s.IssueQuote(ctx, a, c, approval)
				if e != nil {
					return e
				}
				q := out.Quote.Terms.Quota
				wantKind, wantUnits, wantFree := "free_allowance", domain.CreditUnits(0), uint64(1)
				if exhausted {
					wantKind, wantUnits, wantFree = "diamonds", 7, 0
				}
				if out.Quote.Terms.Price.ChargeKind != wantKind || out.Quote.Terms.Price.ChargeUnits != wantUnits || q.FreeBasisVersion == nil || q.Windows[0].FreeRemaining == nil || *q.Windows[0].FreeRemaining != wantFree || q.Windows[1].FreeRemaining != nil {
					t.Fatalf("whole selected free candidate disappeared or mixed: %+v/%+v", out.Quote.Terms.Price, q)
				}
				return nil
			})
			var hard, free, wallets int
			if e := f.admin.QueryRow(context.Background(), `SELECT coalesce((SELECT sum(hard_used+hard_reserved) FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1),0),coalesce((SELECT sum(free_used+free_reserved) FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1),0),(SELECT count(*) FROM dreamecho_commerce.accounts WHERE tenant_id=$1)`, a.TenantID).Scan(&hard, &free, &wallets); e != nil || wallets != 0 || exhausted && (hard != 2 || free != 2) || !exhausted && hard+free != 0 {
				t.Fatalf("quote mutated allowance/money: %d/%d/%d %v", hard, free, wallets, e)
			}
		})
	}
}

func TestPerformanceQuoteStorageRawFreeBasisVersionCannotBeDiscardedOrInvented(t *testing.T) {
	for _, kind := range []string{"free-null", "paid-null", "paid-wrong", "zero-nonnull", "no-candidate-nonnull"} {
		t.Run(kind, func(t *testing.T) {
			f, a := quoteAuthorFixture(t)
			a.Intent, a.PurposeKind = "quote_create", "account_generation"
			rules := []domain.PerformanceQuotaSnapshot{quoteQuotaRule()}
			base := domain.CreditUnits(7)
			if kind == "zero-nonnull" {
				base = 0
			}
			if kind == "no-candidate-nonnull" {
				rules = []domain.PerformanceQuotaSnapshot{}
			}
			p := quoteSeedPolicyWithQuota(t, f, base, rules)
			if strings.HasPrefix(kind, "paid-") {
				quoteSeedUsedAllowance(t, f, a, rules[0].Key)
			}
			r := quotePrepared(t, f, a, p, "quote_basis_"+strings.ReplaceAll(kind, "-", "_"))
			if strings.HasSuffix(kind, "null") && kind != "zero-nonnull" && kind != "no-candidate-nonnull" {
				r.Result.Quote.Terms.Quota.FreeBasisVersion = nil
			} else {
				h := "sha256:" + strings.Repeat("0", 64)
				r.Result.Quote.Terms.Quota.FreeBasisVersion = &h
			}
			quoteRehashTerms(t, f, &r)
			k, e := quoteWithin(f, a, func(ctx context.Context) error { return quoteRawRows(ctx, r, true, true) })
			var pe *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
				t.Fatalf("raw selected-candidate version mismatch committed: %s %v", k, e)
			}
			quoteNoRows(t, f)
		})
	}
}

func TestPerformanceQuoteStorageDeferredActorAndWriterChangesRollbackBothRows(t *testing.T) {
	for _, kind := range []string{"authorization", "inactive", "epoch", "writer", "writer-generation", "membership-expiry", "writer-expiry", "quote-expiry"} {
		t.Run(kind, func(t *testing.T) {
			f, a := quoteAuthorFixture(t)
			a.Intent, a.PurposeKind = "quote_create", "account_generation"
			p := quoteSeedPolicy(t, f)
			r := quotePrepared(t, f, a, p, "quote_tail_"+strings.ReplaceAll(kind, "-", "_"))
			if kind == "membership-expiry" || kind == "writer-expiry" {
				sql := `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '0.25 seconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				if kind == "writer-expiry" {
					sql = `UPDATE dreamecho_operations.authority_continuity SET proof_expires_at=clock_timestamp()+interval '0.25 seconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				}
				if _, e := f.admin.Exec(context.Background(), sql, a.TenantID, a.PrincipalID, a.Region); e != nil {
					t.Fatal(e)
				}
			}
			if kind == "quote-expiry" {
				r.Result.Quote.Metadata.ExpiresAt = time.Now().UTC().Add(250 * time.Millisecond).Format(time.RFC3339Nano)
				quoteRehashTerms(t, f, &r)
			}
			accepted := false
			k, e := quoteWithin(f, a, func(ctx context.Context) error {
				if e := quoteRawRows(ctx, r, true, true); e != nil {
					return e
				}
				accepted = true
				tx, _ := platform.Session(ctx)
				sql := `UPDATE dreamecho_identity.session_controls SET authorization_version=authorization_version+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				switch kind {
				case "inactive":
					sql = `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				case "epoch":
					sql = `UPDATE dreamecho_identity.session_controls SET session_epoch=session_epoch+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				case "writer":
					sql = `UPDATE dreamecho_operations.authority_continuity SET ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				case "writer-generation":
					sql = `INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,old_writer_fenced,ready)SELECT tenant_id,principal_id,region,generation+1,cluster_identity,database_identity,writer_identity,'RECOVERED_HISTORY_UNPROVEN',false,false FROM dreamecho_operations.authority_continuity WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 ORDER BY generation DESC LIMIT 1`
				case "membership-expiry", "writer-expiry", "quote-expiry":
					_, e := tx.Exec(ctx, `SELECT pg_sleep(0.27)`)
					return e
				}
				_, e := tx.Exec(ctx, sql, a.TenantID, a.PrincipalID, a.Region)
				return e
			})
			var pe *pgconn.PgError
			if !accepted || k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "42501" && pe.Code != "23514" {
				t.Fatalf("accepted row tail %s was not rolled back: accepted%v %s %v", kind, accepted, k, e)
			}
			quoteNoRows(t, f)
		})
	}
}

func TestPerformanceQuoteStorageDisabledHistoricalModeCannotSatisfyOfferOR(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	a.Intent, a.PurposeKind = "quote_create", "account_generation"
	p := quoteSeedPolicyDefinition(t, f, 0, []domain.PerformanceQuotaSnapshot{}, func(d map[string]any) {
		for _, mode := range d["modes"].([]any) {
			if mode.(map[string]any)["key"] == "quick_chat" {
				mode.(map[string]any)["enabled"] = false
			}
		}
		for _, offer := range d["offers"].([]any) {
			if offer.(map[string]any)["key"] == "quote_ugc" {
				offer.(map[string]any)["requiredModeKeys"] = []string{"quick_chat"}
			}
		}
	})
	var source struct {
		Subscriptions []domain.PerformanceSubscriptionSnapshot `json:"subscriptions"`
		QuotaPolicies []domain.PerformanceQuotaSnapshot        `json:"quotaPolicies"`
	}
	if json.Unmarshal(f.policyJSON, &source) != nil || len(source.Subscriptions) == 0 {
		t.Fatal("source subscription")
	}
	benefits := domain.PerformanceBenefitSnapshot{SchemaVersion: "1", SourcePolicy: p.ref, Subscription: source.Subscriptions[0], QuotaPolicies: []domain.PerformanceQuotaSnapshot{}}
	for _, key := range benefits.Subscription.QuotaPolicyKeys {
		for _, rule := range source.QuotaPolicies {
			if rule.Key == key {
				benefits.QuotaPolicies = append(benefits.QuotaPolicies, rule)
			}
		}
	}
	br := performanceTestCanonical(t, benefits)
	approved := domain.ApprovedSubscriptionSnapshot{SourcePolicy: p.ref, PolicyETag: p.tag, Benefits: benefits, CanonicalBenefitsJSON: br, BenefitsHash: performanceRawHash(br)}
	f.commit(f.issuer, func(ctx context.Context) error {
		at, e := f.store.ReadClock(ctx)
		if e != nil {
			return e
		}
		scope, e := performanceScope(f.issuer, f.issuer.PrincipalID)
		if e != nil {
			return e
		}
		req := domain.GrantAccountEntitlementRequest{TargetPrincipalID: a.PrincipalID, SubscriptionOfferKey: benefits.Subscription.Key, ValidFrom: at.Format(time.RFC3339Nano), ValidUntil: at.Add(time.Hour).Format(time.RFC3339Nano), Origin: "operations_grant", IssuerScopeHash: scope}
		c, e := f.service.DecodeGrant(performanceTestCanonical(t, req), "quote_disabled_mode_historical_grant", p.tag)
		if e != nil {
			return e
		}
		_, e = f.service.Grant(ctx, f.issuer, c, approved)
		return e
	})
	// The raw-Core guard must independently reject an incorrect mapper's empty
	// mode witness. A real historical grant still contains Quick, but Quick is
	// disabled in the current policy and cannot satisfy this offer's OR set.
	r := quotePrepared(t, f, a, p, "quote_disabled_mode_raw_01")
	k, e := quoteWithin(f, a, func(ctx context.Context) error { return quoteRawRows(ctx, r, true, true) })
	var pe *pgconn.PgError
	if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
		t.Fatalf("disabled historical mode granted current quote eligibility: %s %v", k, e)
	}
	quoteNoRows(t, f)
}
