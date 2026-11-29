//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
)

type quotePolicyFixture struct {
	ref     domain.PerformancePolicyReference
	tag     string
	catalog []byte
	base    domain.CreditUnits
	rules   []domain.PerformanceQuotaSnapshot
}

func quoteSeedPolicy(t *testing.T, f *performanceAccountFixture) quotePolicyFixture {
	return quoteSeedPolicyWithQuota(t, f, 0, []domain.PerformanceQuotaSnapshot{})
}

func quoteSeedPolicyWithQuota(t *testing.T, f *performanceAccountFixture, base domain.CreditUnits, rules []domain.PerformanceQuotaSnapshot) quotePolicyFixture {
	return quoteSeedPolicyDefinition(t, f, base, rules, nil)
}

func quoteSeedPolicyDefinition(t *testing.T, f *performanceAccountFixture, base domain.CreditUnits, rules []domain.PerformanceQuotaSnapshot, change func(map[string]any)) quotePolicyFixture {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/PerformancePolicyDefinitionV1.json"))
	if e != nil {
		t.Fatal(e)
	}
	var d map[string]any
	if json.Unmarshal(raw, &d) != nil {
		t.Fatal("source policy")
	}
	clone := func(v any) map[string]any {
		b, _ := json.Marshal(v)
		var m map[string]any
		if json.Unmarshal(b, &m) != nil {
			t.Fatal("clone")
		}
		return m
	}
	model := clone(d["models"].([]any)[0])
	model["key"] = "quote_ugc_model"
	model["capability"] = "ugc_text"
	model["enabled"] = false
	route := clone(d["routes"].([]any)[0])
	route["key"] = "quote_ugc_route"
	route["capability"] = "ugc_text"
	route["primaryModelKey"] = "quote_ugc_model"
	route["backupModelKeys"] = []any{}
	offer := clone(d["offers"].([]any)[0])
	offer["key"] = "quote_ugc"
	offer["capability"] = "ugc_text"
	offer["routeKey"] = "quote_ugc_route"
	offer["enabled"] = true
	offer["userSelectable"] = true
	offer["fixedDiamondUnits"] = strconv.FormatInt(int64(base), 10)
	offer["requiredModeKeys"] = []any{}
	keys := []string{}
	for _, rule := range rules {
		keys = append(keys, rule.Key)
		d["quotaPolicies"] = append(d["quotaPolicies"].([]any), rule)
	}
	offer["quotaPolicyKeys"] = keys
	d["models"] = append(d["models"].([]any), model)
	d["routes"] = append(d["routes"].([]any), route)
	d["offers"] = append(d["offers"].([]any), offer)
	if change != nil {
		change(d)
	}
	body := performanceTestCanonical(t, d)
	f.policyJSON = body
	if e = f.validator.Validate("#/$defs/PerformancePolicyDefinitionV1", body); e != nil {
		t.Fatal(e)
	}
	p := quotePolicyFixture{ref: domain.PerformancePolicyReference{PolicyID: performanceTestID(t, "policy"), Revision: 1, ContentHash: performanceRawHash(body)}, base: base, rules: rules}
	f.commit(f.issuer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		at, e := f.store.ReadClock(ctx)
		if e != nil {
			return e
		}
		id := performanceTestID(t, "operation")
		if e = tx.QueryRow(ctx, `SELECT dreamecho_operations.performance_policy_entity_tag($1,1,$2)`, p.ref.PolicyID, p.ref.ContentHash).Scan(&p.tag); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_bodies VALUES($1,$2,$3,$4)`, f.issuer.TenantID, f.issuer.Region, p.ref.ContentHash, string(body)); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_revisions VALUES($1,$2,$3,1,$4,$5,$6,$7,$8,'performance_policy.create')`, f.issuer.TenantID, f.issuer.Region, p.ref.PolicyID, p.ref.ContentHash, p.tag, f.issuer.PrincipalID, at, id); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_commands(tenant_id,region,principal_id,operation_id,operation_kind,idempotency_key,request_fingerprint,policy_id,revision,accepted_session_epoch,accepted_authorization_version,published_at)VALUES($1,$2,$3,$4,'performance_policy.create',$5,dreamecho_operations.performance_policy_fingerprint('performance_policy.create',$6,NULL,$7),$6,1,1,1,$8)`, f.issuer.TenantID, f.issuer.Region, f.issuer.PrincipalID, id, "quote_policy_"+f.nonce, p.ref.PolicyID, string(body), at); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_heads VALUES($1,$2,$3,1,$4)`, f.issuer.TenantID, f.issuer.Region, p.ref.PolicyID, id)
		return e
	})
	public := map[string]any{"kind": "configured", "schemaVersion": "1", "availability": map[string]any{"execution": "not_configured", "payments": "not_configured", "quotaEnforcement": "not_configured"}, "modes": d["modes"], "offers": []any{}, "subscriptions": []any{}}
	for _, v := range d["offers"].([]any) {
		o := v.(map[string]any)
		if o["enabled"] == true && o["userSelectable"] == true {
			public["offers"] = append(public["offers"].([]any), map[string]any{"key": o["key"], "capability": o["capability"], "label": o["label"], "fixedDiamondUnits": o["fixedDiamondUnits"], "requiredModeKeys": o["requiredModeKeys"]})
		}
	}
	for _, v := range d["subscriptions"].([]any) {
		s := v.(map[string]any)
		if s["enabled"] == true {
			public["subscriptions"] = append(public["subscriptions"].([]any), map[string]any{"key": s["key"], "label": s["label"], "grantedModeKeys": s["grantedModeKeys"], "price": s["price"]})
		}
	}
	p.catalog = performanceTestCanonical(t, public)
	if e = f.validator.Validate("#/$defs/CustomerPerformanceCatalogDefinitionV1", p.catalog); e != nil {
		t.Fatal(e)
	}
	return p
}

func quoteIssueInputs(t *testing.T, f *performanceAccountFixture, a domain.PerformanceChargeActor, p quotePolicyFixture, s *facade.PerformanceQuoteService, ctx context.Context, key string) (domain.PerformanceQuoteCommand, domain.ApprovedPerformanceQuote) {
	t.Helper()
	funding, e := s.ReadFundingInputs(ctx, a)
	if e != nil {
		t.Fatal(e)
	}
	tag := `"dreamecho-capability-catalog-` + performanceRawHash(p.catalog)[7:] + `"`
	selection := domain.PerformanceOfferSelection{Capability: "ugc_text", OfferKey: "quote_ugc"}
	request := domain.PerformanceQuoteRequest{OwnerScopeHash: funding.Account.OwnerScopeHash, CatalogTag: tag, PreferenceTag: funding.Account.Preferences.Metadata.ETag, EntitlementRevision: funding.Account.EntitlementRevision, Task: domain.PerformanceQuoteTask{Purpose: json.RawMessage(`{"kind":"account_generation","editor":{"kind":"scratch","editorDraftKey":"quote_storage_scratch_01","editGeneration":0,"contentHash":"sha256:` + strings.Repeat("b", 64) + `"},"locale":"en"}`), Selection: selection, Quantity: 1, InputHash: "sha256:" + strings.Repeat("b", 64), InputCanonicalBytes: 2, Parameters: json.RawMessage(`{"kind":"text","maxOutputTokens":512}`)}}
	c, e := s.DecodeCreate(performanceTestCanonical(t, request), key, "authoring_performance_quote.create")
	if e != nil {
		t.Fatal(e)
	}
	keys := []string{}
	for _, rule := range p.rules {
		keys = append(keys, rule.Key)
	}
	approval := domain.ApprovedPerformanceQuote{OwnerScopeHash: funding.Account.OwnerScopeHash, CatalogTag: tag, PreferenceTag: funding.Account.Preferences.Metadata.ETag, PreferenceRevision: funding.Account.Preferences.Metadata.Revision, EntitlementRevision: funding.Account.EntitlementRevision, SourcePolicy: p.ref, PolicyETag: p.tag, Selection: selection, RetailBaseUnits: p.base, OfferQuotaPolicyKeys: keys, CurrentQuotaPolicies: p.rules, Funding: funding, RequiredModeKeys: []string{}, SupportingPeriods: []domain.CurrentPerformanceEntitlementPeriod{}, CanonicalCatalogJSON: p.catalog, AuthorityGeneration: 1, AuthorityEvidenceHash: "sha256:" + strings.Repeat("a", 64)}
	return c, approval
}

func TestPerformanceQuoteStorageActualAuthorQuoteIsImmutableAndNoFunding(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	a.Intent = "quote_create"
	a.PurposeKind = "account_generation"
	p := quoteSeedPolicy(t, f)
	store := NewPerformanceQuoteStore()
	s := facade.NewPerformanceQuoteService(store, f.validator, facade.PerformanceQuoteOptions{})
	var c domain.PerformanceQuoteCommand
	var out domain.PerformanceQuoteWrite
	quoteCommit(t, f, a, func(ctx context.Context) error {
		var approval domain.ApprovedPerformanceQuote
		c, approval = quoteIssueInputs(t, f, a, p, s, ctx, "quote_author_lifecycle_01")
		var e error
		out, e = s.IssueQuote(ctx, a, c, approval)
		return e
	})
	if out.Quote.Terms.Price.ChargeKind != "retail_zero" || out.Quote.Terms.Price.ChargeUnits != 0 || len(out.CanonicalResponseJSON) == 0 {
		t.Fatal("retail zero proof")
	}
	q := domain.PerformanceQuoteOriginalQuery{OperationType: c.OperationType, TargetID: c.TargetID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, OwnerScopeHash: c.Request.OwnerScopeHash}
	originalActor := a
	originalActor.Intent = "quote_original"
	originalActor.PurposeKind = ""
	quoteCommit(t, f, originalActor, func(ctx context.Context) error {
		original, e := s.InspectOriginal(ctx, originalActor, q)
		if e != nil {
			return e
		}
		if !original.Located || string(original.Record.CanonicalResponseJSON) != string(out.CanonicalResponseJSON) {
			t.Fatal("immutable exact original")
		}
		return nil
	})
	var quotes, commands, wallets, usage, holds, turns int
	e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_retail_quote_commands WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.accounts WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.account_holds WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_interaction.turns WHERE tenant_id=$1)`, a.TenantID).Scan(&quotes, &commands, &wallets, &usage, &holds, &turns)
	if e != nil || quotes != 1 || commands != 1 || wallets+usage+holds+turns != 0 {
		t.Fatalf("quote-only effects %d/%d funding%d/%d/%d turn%d %v", quotes, commands, wallets, usage, holds, turns, e)
	}
}

func TestPerformanceQuoteStorageOriginalRecoveryNeedsOnlyCurrentOwnerAndImmutableRows(t *testing.T) {
	performanceIsolateSchemaMutation(t)
	f, a := quoteAuthorFixture(t)
	a.Intent, a.PurposeKind = "quote_create", "account_generation"
	p := quoteSeedPolicy(t, f)
	s := facade.NewPerformanceQuoteService(NewPerformanceQuoteStore(), f.validator, facade.PerformanceQuoteOptions{})
	var c domain.PerformanceQuoteCommand
	var out domain.PerformanceQuoteWrite
	quoteCommit(t, f, a, func(ctx context.Context) error {
		var approval domain.ApprovedPerformanceQuote
		c, approval = quoteIssueInputs(t, f, a, p, s, ctx, "quote_original_current_owner_01")
		var e error
		out, e = s.IssueQuote(ctx, a, c, approval)
		return e
	})
	if _, e := f.admin.Exec(context.Background(), `ALTER TABLE dreamecho_commerce.performance_quota_buckets RENAME TO performance_quota_buckets_original_probe`); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, e := f.admin.Exec(context.Background(), `ALTER TABLE dreamecho_commerce.performance_quota_buckets_original_probe RENAME TO performance_quota_buckets`); e != nil {
			t.Error(e)
		}
	}()
	// Exact recovery also bypasses the new fresh source gate itself. Missing
	// live policy/account-control relations cannot turn an original into work.
	for _, table := range []string{"dreamecho_operations.performance_policy_heads", "dreamecho_commerce.performance_account_controls"} {
		name := strings.Split(table, ".")[1]
		if _, e := f.admin.Exec(context.Background(), "ALTER TABLE "+table+" RENAME TO "+name+"_original_probe"); e != nil {
			t.Fatal(e)
		}
		defer func(table, name string) {
			if _, e := f.admin.Exec(context.Background(), "ALTER TABLE "+strings.Split(table, ".")[0]+"."+name+"_original_probe RENAME TO "+name); e != nil {
				t.Error(e)
			}
		}(table, name)
	}
	q := domain.PerformanceQuoteOriginalQuery{OperationType: c.OperationType, TargetID: c.TargetID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, OwnerScopeHash: c.Request.OwnerScopeHash}
	originalActor := a
	originalActor.Intent, originalActor.PurposeKind = "quote_original", ""
	quoteCommit(t, f, originalActor, func(ctx context.Context) error {
		old, e := s.InspectOriginal(ctx, originalActor, q)
		if e == nil && (!old.Located || string(old.Record.CanonicalResponseJSON) != string(out.CanonicalResponseJSON)) {
			t.Fatal("actual missing quota table blocked exact immutable original")
		}
		return e
	})
	quoteCommit(t, f, a, func(ctx context.Context) error {
		// Exact replay must win before fresh source/usage approval. An empty
		// approval is intentionally unusable for every new quote.
		old, e := s.IssueQuote(ctx, a, c, domain.ApprovedPerformanceQuote{})
		if e == nil && string(old.CanonicalResponseJSON) != string(out.CanonicalResponseJSON) {
			t.Fatal("replay rebuilt the original")
		}
		return e
	})
	for _, otherTenant := range []bool{false, true} {
		other := originalActor
		other.Region = "quote-another-region"
		if otherTenant {
			other.Region = a.Region
			other.TenantID = performanceTestID(t, "tenant")
		}
		f.seedActor(domain.PerformanceActor{TenantID: other.TenantID, PrincipalID: other.PrincipalID, Region: other.Region, RequiredRole: "AUTHOR", SessionEpoch: 1, AuthorizationVersion: 1})
		k, e := quoteWithin(f, other, func(ctx context.Context) error { _, e := s.InspectOriginal(ctx, other, q); return e })
		if k != platform.KnownNotCommitted || !errors.Is(e, domain.ErrPerformanceQuoteInvalid) {
			t.Fatalf("copied same-principal cross-realm manual reference accepted: %s %v", k, e)
		}
		ownQuery := q
		ownQuery.OwnerScopeHash, e = quoteScope(other)
		if e != nil {
			t.Fatal(e)
		}
		quoteCommit(t, f, other, func(ctx context.Context) error {
			old, e := s.InspectOriginal(ctx, other, ownQuery)
			if e == nil && old.Located {
				t.Fatal("same principal/key/fingerprint located another realm's quote")
			}
			return e
		})
	}
	var quotes, commands int
	if e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE principal_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_retail_quote_commands WHERE principal_id=$1)`, a.PrincipalID).Scan(&quotes, &commands); e != nil || quotes != 1 || commands != 1 {
		t.Fatalf("read/replay seeded another realm or duplicated quote: %d/%d %v", quotes, commands, e)
	}
}
