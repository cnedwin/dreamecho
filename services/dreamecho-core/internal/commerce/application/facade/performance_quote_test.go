package facade

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type quoteMemory struct {
	rows             domain.PerformanceAccountRows
	original         domain.PerformanceQuoteOriginal
	now              time.Time
	calls            []string
	usageUnavailable bool
	tamper           bool
	clockHook        func()
}

func (m *quoteMemory) ReadFundingInputs(context.Context, ChargeActor) (domain.PerformanceAccountRows, error) {
	m.calls = append(m.calls, "funding")
	return m.rows, nil
}
func (m *quoteMemory) InspectOriginalPerformanceQuote(_ context.Context, _ ChargeActor, q PerformanceQuoteOriginalQuery) (domain.PerformanceQuoteOriginal, error) {
	m.calls = append(m.calls, "original")
	if m.original.Located && m.original.Record.Command.IdempotencyKey != q.IdempotencyKey {
		return domain.PerformanceQuoteOriginal{}, nil
	}
	return m.original, nil
}
func (m *quoteMemory) LockPerformanceQuoteOwner(context.Context, ChargeActor) error {
	m.calls = append(m.calls, "owner")
	return nil
}
func (m *quoteMemory) ReadPerformanceQuoteClock(context.Context) (time.Time, error) {
	m.calls = append(m.calls, "clock")
	if m.clockHook != nil {
		m.clockHook()
	}
	return m.now, nil
}
func (m *quoteMemory) ReadPerformanceQuotaUsage(_ context.Context, _ ChargeActor, keys []PerformanceQuotaWindowKey) ([]PerformanceQuotaUsage, error) {
	m.calls = append(m.calls, "usage")
	if m.usageUnavailable {
		return nil, ErrPerformanceQuoteUnavailable
	}
	v := []PerformanceQuotaUsage{}
	for _, k := range keys {
		v = append(v, PerformanceQuotaUsage{Window: k})
	}
	return v, nil
}
func (m *quoteMemory) AppendPerformanceQuote(_ context.Context, _ ChargeActor, r PersistPerformanceQuote) (domain.PerformanceQuoteOriginal, error) {
	m.calls = append(m.calls, "append")
	m.original = domain.PerformanceQuoteOriginal{Located: true, Record: r}
	if m.tamper {
		m.original.Record.Result.Quote.Terms.Price.ChargeUnits = 99
	}
	return m.original, nil
}

func quoteUnit(t *testing.T) (*PerformanceQuoteService, *quoteMemory, ChargeActor, PerformanceQuoteCommand, ApprovedPerformanceQuote) {
	t.Helper()
	account, _, old := accountUnit(t)
	m := &quoteMemory{now: time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)}
	s := NewPerformanceQuoteService(m, account.validator, PerformanceQuoteOptions{NewID: func(k string) string { return "de_" + k + "_33333333333333333333333333" }})
	a := ChargeActor{TenantID: old.TenantID, PrincipalID: old.PrincipalID, Region: old.Region, RequiredRole: "AUTHOR", SessionEpoch: 0, AuthorizationVersion: 1, Intent: "quote_create", PurposeKind: "account_generation"}
	f, e := s.ReadFundingInputs(context.Background(), a)
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	raw, e := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/PerformanceRetailQuoteWriteResultV1AuthorZero.json"))
	if e != nil {
		t.Fatal(e)
	}
	var golden domain.PerformanceQuoteWrite
	if json.Unmarshal(raw, &golden) != nil {
		t.Fatal("bad fixture")
	}
	catalog, e := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/CustomerPerformanceCatalogDefinitionV1.json"))
	if e != nil {
		t.Fatal(e)
	}
	catalog, e = accountCanonicalRaw(catalog)
	if e != nil {
		t.Fatal(e)
	}
	tag := `"dreamecho-capability-catalog-` + accountHashBytes(catalog)[7:] + `"`
	req := PerformanceQuoteRequest{OwnerScopeHash: f.Rows.OwnerScopeHash, CatalogTag: tag, PreferenceTag: f.Account.Preferences.Metadata.ETag, EntitlementRevision: f.Account.EntitlementRevision, Task: golden.Quote.Terms.Task}
	if e = s.validator.Validate("#/$defs/CreatePerformanceRetailQuoteRequest", accountJSON(req)); e != nil {
		t.Fatalf("fixture schema: %v %s", e, accountJSON(req))
	}
	if e = domain.ValidatePerformanceQuoteTask(req.Task, "AUTHOR"); e != nil {
		t.Fatalf("fixture task: %v %s", e, accountJSON(req.Task))
	}
	cmd, e := s.DecodeCreate(accountJSON(req), "quote_key_123456789", "authoring_performance_quote.create")
	if e != nil {
		t.Fatal(e)
	}
	policy := PerformancePolicyReference{PolicyID: "de_policy_00000000000000000000000000", Revision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
	praw, _ := accountCanonical(policy)
	ap := ApprovedPerformanceQuote{OwnerScopeHash: req.OwnerScopeHash, CatalogTag: tag, PreferenceTag: req.PreferenceTag, EntitlementRevision: 0, SourcePolicy: policy, PolicyETag: `"dreamecho-performance-policy-` + accountHashBytes(praw)[7:] + `"`, Selection: req.Task.Selection, RetailBaseUnits: 0, OfferQuotaPolicyKeys: []string{}, CurrentQuotaPolicies: []PerformanceQuotaSnapshot{}, Funding: f, RequiredModeKeys: []string{}, SupportingPeriods: []CurrentPerformanceEntitlementPeriod{}, CanonicalCatalogJSON: catalog, AuthorityGeneration: 1, AuthorityEvidenceHash: "sha256:" + strings.Repeat("b", 64)}
	m.calls = nil
	return s, m, a, cmd, ap
}
func TestPerformanceQuoteCodecRejectsLossyRawAndWrongRole(t *testing.T) {
	s, _, _, c, _ := quoteUnit(t)
	for _, raw := range [][]byte{[]byte(`{"ownerScopeHash":"x","ownerScopeHash":"y"}`), append([]byte{0xef, 0xbb, 0xbf}, c.CanonicalRequestJSON...), []byte(`{"ownerScopeHash":"\ud800"}`)} {
		if _, e := s.DecodeCreate(raw, c.IdempotencyKey, c.OperationType); e == nil {
			t.Fatal("lossy raw accepted")
		}
	}
	if _, e := s.DecodeCreate(c.CanonicalRequestJSON, c.IdempotencyKey, "performance_quote.create"); e == nil {
		t.Fatal("AUTHOR task in PLAYER family")
	}
}
func TestPerformanceQuoteIssuePersistsOnlyMetadataNoFundingOrQuotaWrites(t *testing.T) {
	s, m, a, c, p := quoteUnit(t)
	out, e := s.IssueQuote(context.Background(), a, c, p)
	if e != nil {
		t.Fatal(e, m.calls)
	}
	if out.Quote.ReservesFunds || out.Quote.ReservesQuota || out.Quote.AuthorizesExecution || out.Quote.Terms.Price.ChargeKind != "retail_zero" {
		t.Fatal("quote execution claim")
	}
	if strings.Contains(string(m.original.Record.CanonicalPrivateJSON), `"funding"`) || strings.Contains(string(m.original.Record.CanonicalPrivateJSON), `"GrantEventJSON"`) {
		t.Fatal("whole funding rows persisted")
	}
	if !strings.Contains(strings.Join(m.calls, ","), "original,owner,original,clock,usage,append") {
		t.Fatal(m.calls)
	}
}
func TestPerformanceQuoteOriginalWinsBeforeUnavailableReadersAndExpiry(t *testing.T) {
	s, m, a, c, p := quoteUnit(t)
	out, e := s.IssueQuote(context.Background(), a, c, p)
	if e != nil {
		t.Fatal(e)
	}
	m.now = m.now.Add(48 * time.Hour)
	m.usageUnavailable = true
	m.calls = nil
	p = ApprovedPerformanceQuote{}
	again, e := s.IssueQuote(context.Background(), a, c, p)
	if e != nil || string(again.CanonicalResponseJSON) != string(out.CanonicalResponseJSON) {
		t.Fatal(e)
	}
	if strings.Join(m.calls, ",") != "original" {
		t.Fatal("fresh read before original", m.calls)
	}
}
func TestPerformanceQuoteMissingUsageBackendFailsClosed(t *testing.T) {
	s, m, a, c, p := quoteUnit(t)
	m.usageUnavailable = true
	if _, e := s.IssueQuote(context.Background(), a, c, p); !errors.Is(e, ErrPerformanceQuoteUnavailable) {
		t.Fatal(e)
	}
	for _, v := range m.calls {
		if v == "append" {
			t.Fatal("persisted invented zero")
		}
	}
}
func TestPerformanceQuoteRechecksPostOwnerClockAndPreservesDeadline(t *testing.T) {
	s, m, a, c, p := quoteUnit(t)
	cutoff := m.now.Add(time.Nanosecond)
	p.AdmissionValidUntil = &cutoff
	m.clockHook = func() { m.now = cutoff }
	if _, e := s.IssueQuote(context.Background(), a, c, p); !errors.Is(e, ErrPerformanceQuoteReviewRequired) {
		t.Fatal("crossed deadline", e)
	}
}
func TestPerformanceQuoteRejectsTypedAppendTamper(t *testing.T) {
	s, m, a, c, p := quoteUnit(t)
	m.tamper = true
	if _, e := s.IssueQuote(context.Background(), a, c, p); !errors.Is(e, ErrPerformanceQuoteUnavailable) {
		t.Fatal("typed result diverged from exact bytes", e)
	}
}

func quoteAddGrant(t *testing.T, m *quoteMemory, a ChargeActor, id, mode string, free bool) {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/AccountEntitlementBenefitsV1.json"))
	if e != nil {
		t.Fatal(e)
	}
	var benefits PerformanceBenefitSnapshot
	if json.Unmarshal(raw, &benefits) != nil {
		t.Fatal("benefits")
	}
	benefits.Subscription.GrantedModeKeys = []string{mode}
	benefits.Subscription.QuotaPolicyKeys = []string{}
	benefits.QuotaPolicies = []PerformanceQuotaSnapshot{}
	if free {
		n := uint64(5)
		benefits.Subscription.QuotaPolicyKeys = []string{"ugc_free"}
		benefits.QuotaPolicies = []PerformanceQuotaSnapshot{{Key: "ugc_free", Capability: "ugc_text", Scope: "account_capability", DailyFreeLimit: &n}}
	}
	b, _ := accountCanonical(benefits)
	owner, _ := quoteScope(a)
	issuer, _ := quoteHash(map[string]any{"tenantId": a.TenantID, "principalId": "de_principal_22222222222222222222222222", "region": a.Region})
	event := AccountEntitlementEvent{Kind: "grant", PeriodID: "de_entitlement_period_" + strings.Repeat(id, 26), TargetPrincipalID: a.PrincipalID, Origin: "operations_grant", ValidFrom: m.now.Add(-time.Hour).Format(time.RFC3339Nano), ValidUntil: m.now.Add(time.Hour).Format(time.RFC3339Nano), Benefits: &benefits, BenefitsHash: accountHashBytes(b), IssuerPrincipalID: "de_principal_22222222222222222222222222", RecordedAt: m.now.Format(time.RFC3339Nano), IssuerScopeHash: issuer, OwnerScopeHash: owner}
	if id == "5" {
		event.ValidFrom = m.now.Add(-time.Minute).Format(time.RFC3339Nano)
		event.ValidUntil = m.now.Add(30 * time.Minute).Format(time.RFC3339Nano)
	}
	grantID := "de_operation_" + strings.Repeat(id, 26)
	eventJSON, _ := accountCanonical(event)
	m.rows.TargetPrincipalID = a.PrincipalID
	m.rows.OwnerScopeHash = owner
	m.rows.Control.Exists = true
	m.rows.Control.OwnerScopeHash = owner
	m.rows.Control.EntitlementRevision++
	m.rows.Control.EntitlementOperationID = &grantID
	m.rows.Control.RetainedPeriodOperationIDs = append(m.rows.Control.RetainedPeriodOperationIDs, grantID)
	m.rows.Periods = append(m.rows.Periods, domain.PerformanceEntitlementPeriod{GrantOperationID: grantID, Grant: event, GrantEventJSON: eventJSON})
}
func TestPerformanceQuoteFreeBasisAddsItsActualSupportingPeriod(t *testing.T) {
	for _, withMode := range []bool{false, true} {
		t.Run(map[bool]string{false: "UGC_without_modes", true: "different_mode_witness"}[withMode], func(t *testing.T) {
			s, m, a, c, p := quoteUnit(t)
			if withMode {
				quoteAddGrant(t, m, a, "4", "quick_chat", false)
			}
			quoteAddGrant(t, m, a, "5", "deep_story", true)
			f, e := s.ReadFundingInputs(context.Background(), a)
			if e != nil {
				t.Fatal(e)
			}
			p.Funding = f
			p.EntitlementRevision = f.Account.EntitlementRevision
			p.PreferenceTag = f.Account.Preferences.Metadata.ETag
			p.PreferenceRevision = f.Account.Preferences.Metadata.Revision
			p.RetailBaseUnits = 3
			if withMode {
				p.RequiredModeKeys = []string{"quick_chat"}
				p.SupportingPeriods = []CurrentPerformanceEntitlementPeriod{f.Account.Periods[0]}
			}
			c.Request.EntitlementRevision = p.EntitlementRevision
			c.Request.PreferenceTag = p.PreferenceTag
			c, e = s.DecodeCreate(accountJSON(c.Request), c.IdempotencyKey, c.OperationType)
			if e != nil {
				t.Fatal(e)
			}
			out, e := s.IssueQuote(context.Background(), a, c, p)
			if e != nil {
				t.Fatal(e)
			}
			if out.Quote.Terms.Price.ChargeKind != "free_allowance" {
				t.Fatal("not free")
			}
			want := 1
			if withMode {
				want = 2
			}
			if len(out.Quote.Terms.Entitlement.SupportingPeriods) != want {
				t.Fatalf("free basis hidden: %+v", out.Quote.Terms.Entitlement)
			}
			if out.Quote.Terms.Entitlement.ValidUntil == nil || *out.Quote.Terms.Entitlement.ValidUntil != m.now.Add(30*time.Minute).Format(time.RFC3339Nano) {
				t.Fatal("relevant period cutoff absent")
			}
		})
	}
}
func TestPerformanceQuoteFundingRejectsForeignVirtualRows(t *testing.T) {
	s, m, a, _, _ := quoteUnit(t)
	m.rows.TargetPrincipalID = "de_principal_99999999999999999999999999"
	m.rows.OwnerScopeHash = "sha256:" + strings.Repeat("f", 64)
	if _, e := s.ReadFundingInputs(context.Background(), a); !errors.Is(e, ErrPerformanceQuoteUnavailable) {
		t.Fatal("foreign absent-control rows accepted", e)
	}
}
func TestPerformanceQuoteOriginalRejectsCoherentWrongCalendarProof(t *testing.T) {
	s, m, a, c, p := quoteUnit(t)
	if _, e := s.IssueQuote(context.Background(), a, c, p); e != nil {
		t.Fatal(e)
	}
	r := &m.original.Record
	r.Result.Quote.Terms.Quota.Windows[0].StartsAt = "2026-10-30T00:00:00Z"
	r.Result.Quote.Terms.Quota.QuotaVersion, _ = quoteHash(map[string]any{"evaluatedAt": r.Result.Quote.Terms.Quota.EvaluatedAt, "windows": r.Result.Quote.Terms.Quota.Windows, "freeBasisVersion": r.Result.Quote.Terms.Quota.FreeBasisVersion})
	r.CanonicalTermsJSON, _ = accountCanonical(r.Result.Quote.Terms)
	r.TermsHash = accountHashBytes(r.CanonicalTermsJSON)
	r.Result.Quote.Metadata.ContentHash = r.TermsHash
	r.Result.Receipt.QuoteContentHash = r.TermsHash
	r.Result.Quote.Metadata.ETag, _ = quoteEntityTag(r.Result.Quote.Metadata)
	r.CanonicalResponseJSON, _ = accountCanonical(r.Result)
	r.ResponseHash = accountHashBytes(r.CanonicalResponseJSON)
	if _, e := s.InspectOriginal(context.Background(), a, quoteQuery(c)); !errors.Is(e, ErrPerformanceQuoteUnavailable) {
		t.Fatal("coherent wrong UTC proof accepted", e)
	}
}
func TestPerformanceQuoteRejectsTypedUnicodeRepairBeforeHash(t *testing.T) {
	s, m, a, c, p := quoteUnit(t)
	quoteAddGrant(t, m, a, "5", "deep_story", true)
	g := &m.rows.Periods[0].Grant
	g.Benefits.Subscription.Label.EN = "�"
	b, _ := accountCanonical(g.Benefits)
	g.BenefitsHash = accountHashBytes(b)
	m.rows.Periods[0].GrantEventJSON, _ = accountCanonical(g)
	f, e := s.ReadFundingInputs(context.Background(), a)
	if e != nil {
		t.Fatal(e)
	}
	p.Funding = f
	p.EntitlementRevision = f.Account.EntitlementRevision
	p.Funding.Rows.Periods[0].Grant.Benefits.Subscription.Label.EN = string([]byte{0xff})
	c.Request.EntitlementRevision = p.EntitlementRevision
	c, e = s.DecodeCreate(accountJSON(c.Request), c.IdempotencyKey, c.OperationType)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.IssueQuote(context.Background(), a, c, p); !errors.Is(e, ErrPerformanceQuoteUnavailable) {
		t.Fatal("json.Marshal repaired invalid typed bytes", e)
	}
}
func TestPerformanceQuotePrivateBudgetRejectsWholeWithoutTruncation(t *testing.T) {
	s, m, a, c, p := quoteUnit(t)
	quoteAddGrant(t, m, a, "5", "deep_story", false)
	template := m.rows.Periods[0]
	m.rows.Periods = nil
	m.rows.Control.RetainedPeriodOperationIDs = nil
	for i := 0; i < 32; i++ {
		var v domain.PerformanceEntitlementPeriod
		_ = json.Unmarshal(accountJSON(template), &v)
		id := fmt.Sprintf("%026d", i+1)
		v.GrantOperationID = "de_operation_" + id
		v.Grant.PeriodID = "de_entitlement_period_" + id
		v.Grant.Benefits.Subscription.QuotaPolicyKeys = []string{}
		v.Grant.Benefits.QuotaPolicies = []PerformanceQuotaSnapshot{}
		for j := 0; j < 32; j++ {
			key := fmt.Sprintf("key_%02d_", j) + strings.Repeat("x", 54)
			v.Grant.Benefits.Subscription.QuotaPolicyKeys = append(v.Grant.Benefits.Subscription.QuotaPolicyKeys, key)
			n := uint64(1000000000)
			v.Grant.Benefits.QuotaPolicies = append(v.Grant.Benefits.QuotaPolicies, PerformanceQuotaSnapshot{Key: key, Capability: "ugc_text", Scope: "account_capability", DailyHardLimit: &n, MonthlyHardLimit: &n})
		}
		b, _ := accountCanonical(v.Grant.Benefits)
		v.Grant.BenefitsHash = accountHashBytes(b)
		v.GrantEventJSON, _ = accountCanonical(v.Grant)
		m.rows.Periods = append(m.rows.Periods, v)
		m.rows.Control.RetainedPeriodOperationIDs = append(m.rows.Control.RetainedPeriodOperationIDs, v.GrantOperationID)
	}
	m.rows.Control.EntitlementRevision = 32
	head := m.rows.Periods[31].GrantOperationID
	m.rows.Control.EntitlementOperationID = &head
	f, e := s.ReadFundingInputs(context.Background(), a)
	if e != nil {
		t.Fatal(e)
	}
	p.Funding = f
	p.EntitlementRevision = 32
	c.Request.EntitlementRevision = 32
	c, e = s.DecodeCreate(accountJSON(c.Request), c.IdempotencyKey, c.OperationType)
	if e != nil {
		t.Fatal(e)
	}
	m.calls = nil
	if _, e = s.IssueQuote(context.Background(), a, c, p); !errors.Is(e, ErrPerformanceQuotaUnsupported) {
		t.Fatal("oversize compact plan not rejected whole", e)
	}
	for _, call := range m.calls {
		if call == "append" {
			t.Fatal("partial/truncated quote persisted")
		}
	}
}

func TestPerformanceQuotePaidExhaustedCandidateRetainsBasisProof(t *testing.T) {
	s, m, a, c, p := quoteUnit(t)
	zero := uint64(0)
	p.RetailBaseUnits = 7
	p.OfferQuotaPolicyKeys = []string{"declared_zero"}
	p.CurrentQuotaPolicies = []PerformanceQuotaSnapshot{{Key: "declared_zero", Capability: "ugc_text", Scope: "account_capability", DailyFreeLimit: &zero}}
	out, e := s.IssueQuote(context.Background(), a, c, p)
	if e != nil {
		t.Fatal(e)
	}
	if out.Quote.Terms.Price.ChargeKind != "diamonds" || out.Quote.Terms.Price.ChargeUnits != 7 || out.Quote.Terms.Quota.FreeBasisVersion == nil || out.Quote.Terms.Quota.Windows[0].FreeRemaining == nil || *out.Quote.Terms.Quota.Windows[0].FreeRemaining != 0 {
		t.Fatal("paid configured candidate hash was dropped", out.Quote.Terms.Quota)
	}
	r := &m.original.Record
	r.Result.Quote.Terms.Quota.FreeBasisVersion = nil
	r.Result.Quote.Terms.Quota.QuotaVersion, _ = quoteHash(map[string]any{"evaluatedAt": r.Result.Quote.Terms.Quota.EvaluatedAt, "windows": r.Result.Quote.Terms.Quota.Windows, "freeBasisVersion": r.Result.Quote.Terms.Quota.FreeBasisVersion})
	r.CanonicalTermsJSON, _ = accountCanonical(r.Result.Quote.Terms)
	r.TermsHash = accountHashBytes(r.CanonicalTermsJSON)
	r.Result.Quote.Metadata.ContentHash = r.TermsHash
	r.Result.Receipt.QuoteContentHash = r.TermsHash
	r.Result.Quote.Metadata.ETag, _ = quoteEntityTag(r.Result.Quote.Metadata)
	r.CanonicalResponseJSON, _ = accountCanonical(r.Result)
	r.ResponseHash = accountHashBytes(r.CanonicalResponseJSON)
	if _, e = s.InspectOriginal(context.Background(), a, quoteQuery(c)); !errors.Is(e, ErrPerformanceQuoteUnavailable) {
		t.Fatal("coherent paid missing-basis original accepted", e)
	}
}
