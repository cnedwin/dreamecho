package facade

import (
	"bytes"
	"context"
	"crypto/rand"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	"encoding/base32"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type PerformanceQuoteOptions struct {
	DevelopmentFixtureBenefitsEnabled bool
	NewID                             func(string) string
}
type PerformanceQuoteService struct {
	store     ports.PerformanceQuoteStore
	validator CanonicalValidator
	options   PerformanceQuoteOptions
	proofs    *PerformanceAccountService
}

func NewPerformanceQuoteService(store ports.PerformanceQuoteStore, validator CanonicalValidator, options PerformanceQuoteOptions) *PerformanceQuoteService {
	if options.NewID == nil {
		options.NewID = func(kind string) string {
			var raw [16]byte
			if _, e := rand.Read(raw[:]); e != nil {
				return ""
			}
			return "de_" + kind + "_" + strings.ToLower(base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding).EncodeToString(raw[:]))
		}
	}
	return &PerformanceQuoteService{store: store, validator: validator, options: options, proofs: &PerformanceAccountService{validator: validator}}
}
func (s *PerformanceQuoteService) ready() bool {
	return s != nil && s.store != nil && s.validator != nil
}
func (s *PerformanceQuoteService) fundingRows(a ChargeActor, v domain.PerformanceAccountRows) (domain.PerformanceAccountRows, error) {
	owner, e := quoteScope(a)
	if e != nil {
		return v, e
	}
	bad := func() (domain.PerformanceAccountRows, error) {
		return domain.PerformanceAccountRows{}, ErrPerformanceQuoteUnavailable
	}
	if !v.Control.Exists {
		if v.Control.EntitlementRevision != 0 || v.Control.PreferenceRevision != 0 || len(v.Periods) > 0 {
			return bad()
		}
		if v.TargetPrincipalID == "" {
			v.TargetPrincipalID = a.PrincipalID
		}
		if v.OwnerScopeHash == "" {
			v.OwnerScopeHash = owner
		}
	}
	if v.TargetPrincipalID != a.PrincipalID || v.OwnerScopeHash != owner || (v.Control.Exists && v.Control.OwnerScopeHash != owner) || v.Control.EntitlementRevision > domain.MaxPerformanceAccountCounter || v.Control.PreferenceRevision > domain.MaxPerformanceAccountCounter || len(v.Control.RetainedPeriodOperationIDs) > 128 {
		return bad()
	}
	if (v.Control.PreferenceRevision == 0) != (v.Control.PreferenceOperationID == nil) || (v.Control.EntitlementRevision == 0) != (v.Control.EntitlementOperationID == nil) || len(v.Periods) != len(v.Control.RetainedPeriodOperationIDs) {
		return bad()
	}
	if v.Control.RetainedPeriodOperationIDs == nil {
		v.Control.RetainedPeriodOperationIDs = []string{}
	}
	if v.Periods == nil {
		v.Periods = []domain.PerformanceEntitlementPeriod{}
	}
	ids := map[string]bool{}
	for i, id := range v.Control.RetainedPeriodOperationIDs {
		if !accountValidID(id, "operation") || (i > 0 && v.Control.RetainedPeriodOperationIDs[i-1] >= id) {
			return bad()
		}
		ids[id] = true
	}
	if v.Control.PreferenceRevision == 0 {
		d := PerformancePreferenceDefinition{SchemaVersion: "1", OfferSelections: []PerformanceOfferSelection{}}
		m, e := accountPreferenceMetadata(a.PrincipalID, owner, 0, d, nil)
		if e != nil {
			return bad()
		}
		expected := PerformancePreferenceSnapshot{Metadata: m, Definition: d}
		if len(v.PreferenceDefinitionJSON) != 0 || (v.Preferences != nil && !bytes.Equal(accountJSON(*v.Preferences), accountJSON(expected))) {
			return bad()
		}
		v.Preferences = &expected
	} else if v.Preferences == nil || !s.proofs.validateStoredRaw(v.PreferenceDefinitionJSON, "PerformancePreferenceDefinitionV1", 8192, v.Preferences.Definition) || s.proofs.validatePreferenceSnapshot(*v.Preferences) != nil || v.Preferences.Metadata.PrincipalID != a.PrincipalID || v.Preferences.Metadata.OwnerScopeHash != owner || v.Preferences.Metadata.Revision != v.Control.PreferenceRevision {
		return bad()
	}
	seen := map[string]bool{}
	for _, p := range v.Periods {
		if !ids[p.GrantOperationID] || seen[p.GrantOperationID] || !s.proofs.validatePeriodRaw(p) || s.proofs.validateEvent(p.Grant) != nil || p.Grant.TargetPrincipalID != a.PrincipalID || p.Grant.OwnerScopeHash != owner {
			return bad()
		}
		seen[p.GrantOperationID] = true
		if p.Revocation != nil && (s.proofs.validateEvent(*p.Revocation) != nil || p.Revocation.PeriodID != p.Grant.PeriodID || p.Revocation.TargetPrincipalID != a.PrincipalID || p.Revocation.OwnerScopeHash != owner) {
			return bad()
		}
	}
	var detached domain.PerformanceAccountRows
	if json.Unmarshal(accountJSON(v), &detached) != nil {
		return bad()
	}
	return detached, nil
}
func (s *PerformanceQuoteService) ReadFundingInputs(ctx context.Context, a ChargeActor) (PerformanceQuoteFundingInputs, error) {
	if !s.ready() {
		return PerformanceQuoteFundingInputs{}, ErrPerformanceQuoteUnavailable
	}
	if domain.ValidatePerformanceChargeActor(a) != nil || a.Intent == "quote_original" {
		return PerformanceQuoteFundingInputs{}, ErrPerformanceQuoteInvalid
	}
	rows, e := s.store.ReadFundingInputs(ctx, a)
	if e != nil {
		return PerformanceQuoteFundingInputs{}, e
	}
	rows, e = s.fundingRows(a, rows)
	if e != nil {
		return PerformanceQuoteFundingInputs{}, e
	}
	now, e := s.store.ReadPerformanceQuoteClock(ctx)
	if e != nil {
		return PerformanceQuoteFundingInputs{}, e
	}
	account, e := domain.ReducePerformanceAccount(rows, now, domain.PerformanceOriginPolicy{AllowDevelopmentFixtureBenefits: s.options.DevelopmentFixtureBenefitsEnabled})
	return PerformanceQuoteFundingInputs{Rows: rows, Account: account}, e
}
func (s *PerformanceQuoteService) InspectOriginal(ctx context.Context, a ChargeActor, q PerformanceQuoteOriginalQuery) (PerformanceQuoteOriginal, error) {
	if !s.ready() {
		return PerformanceQuoteOriginal{}, ErrPerformanceQuoteUnavailable
	}
	if domain.ValidatePerformanceChargeActor(a) != nil {
		return PerformanceQuoteOriginal{}, ErrPerformanceQuoteInvalid
	}
	_, role, _ := quoteFamily(q.OperationType)
	owner, _ := quoteScope(a)
	raw := accountJSON(q)
	if !s.quoteSchema("PerformanceRetailQuoteOriginalReadQueryV1", raw, 4096) || q.OwnerScopeHash != owner || a.RequiredRole != role {
		return PerformanceQuoteOriginal{}, ErrPerformanceQuoteInvalid
	}
	actor := a
	actor.Intent = "quote_original"
	actor.PurposeKind = ""
	v, e := s.store.InspectOriginalPerformanceQuote(ctx, actor, q)
	if e != nil {
		return v, e
	}
	return s.validateQuoteOriginal(a, q, v)
}
func quoteApprovalCopy(p ApprovedPerformanceQuote) (ApprovedPerformanceQuote, error) {
	if len(p.Funding.Rows.Periods) > 128 || len(p.Funding.Rows.Control.RetainedPeriodOperationIDs) > 128 || len(p.CurrentQuotaPolicies) > 32 || len(p.OfferQuotaPolicyKeys) > 16 || len(p.SupportingPeriods) > 3 || len(p.RequiredModeKeys) > 2 || len(p.CanonicalCatalogJSON) > 262144 {
		return ApprovedPerformanceQuote{}, ErrPerformanceQuotaUnsupported
	}
	for _, period := range p.Funding.Rows.Periods {
		if period.Grant.Benefits != nil && len(period.Grant.Benefits.QuotaPolicies) > 32 {
			return ApprovedPerformanceQuote{}, ErrPerformanceQuotaUnsupported
		}
	}
	if !quoteTypedScalars(reflect.ValueOf(p), 0) {
		return ApprovedPerformanceQuote{}, ErrPerformanceQuoteUnavailable
	}
	var copy ApprovedPerformanceQuote
	if json.Unmarshal(accountJSON(p), &copy) != nil {
		return copy, ErrPerformanceQuoteUnavailable
	}
	if json.Unmarshal(accountJSON(p.Funding), &copy.Funding) != nil {
		return copy, ErrPerformanceQuoteUnavailable
	}
	copy.CanonicalCatalogJSON = append(json.RawMessage{}, p.CanonicalCatalogJSON...)
	return copy, nil
}
func quoteTypedScalars(v reflect.Value, depth int) bool {
	if !v.IsValid() {
		return true
	}
	if depth > 32 {
		return false
	}
	if v.Type() == reflect.TypeOf(time.Time{}) {
		return true
	}
	switch v.Kind() {
	case reflect.String:
		return v.Len() <= 65536 && utf8.ValidString(v.String())
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return true
		}
		return quoteTypedScalars(v.Elem(), depth+1)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if !quoteTypedScalars(v.Field(i), depth+1) {
				return false
			}
		}
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return true
		}
		for i := 0; i < v.Len(); i++ {
			if !quoteTypedScalars(v.Index(i), depth+1) {
				return false
			}
		}
	}
	return true
}
func (s *PerformanceQuoteService) IssueQuote(ctx context.Context, a ChargeActor, c PerformanceQuoteCommand, p ApprovedPerformanceQuote) (PerformanceQuoteWrite, error) {
	result, _, err := s.IssueQuoteWithDisposition(ctx, a, c, p)
	return result, err
}

// IssueQuoteWithDisposition reports whether this transaction appended the quote.
// The flag is not a commit receipt: the caller must still resolve its unit of work.
// Both original-read paths return false, including a concurrent winner observed
// after acquiring the owner lock. Existing quote identities remain unchanged.
func (s *PerformanceQuoteService) IssueQuoteWithDisposition(ctx context.Context, a ChargeActor, c PerformanceQuoteCommand, p ApprovedPerformanceQuote) (PerformanceQuoteWrite, bool, error) {
	if !s.ready() {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
	}
	if domain.ValidatePerformanceChargeActor(a) != nil || a.Intent != "quote_create" {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteInvalid
	}
	cmd, e := s.command(c)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	c = cmd
	_, role, _ := quoteFamily(c.OperationType)
	kind, branch, _, e := domain.PerformanceQuoteTaskPurpose(c.Request.Task)
	owner, _ := quoteScope(a)
	if e != nil || a.RequiredRole != role || kind != a.PurposeKind || (role == "PLAYER" && branch != a.BranchID) || c.Request.OwnerScopeHash != owner {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteInvalid
	}
	q := quoteQuery(c)
	original, e := s.InspectOriginal(ctx, a, q)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	if original.Located {
		return original.Record.Result, false, nil
	}
	p, e = quoteApprovalCopy(p)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	if e = s.store.LockPerformanceQuoteOwner(ctx, a); e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	original, e = s.InspectOriginal(ctx, a, q)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	if original.Located {
		return original.Record.Result, false, nil
	}
	now, e := s.store.ReadPerformanceQuoteClock(ctx)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	now = now.UTC()
	if e = s.validateProcurement(p.Procurement, a, c.Request.Task, owner, now); e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	if p.AdmissionValidUntil != nil && !now.Before(*p.AdmissionValidUntil) {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteReviewRequired
	}
	rows, e := s.fundingRows(a, p.Funding.Rows)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	current, e := domain.ReducePerformanceAccount(rows, now, domain.PerformanceOriginPolicy{AllowDevelopmentFixtureBenefits: s.options.DevelopmentFixtureBenefitsEnabled})
	if e != nil {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
	}
	if p.OwnerScopeHash != owner || p.CatalogTag != c.Request.CatalogTag || p.PreferenceTag != c.Request.PreferenceTag || p.EntitlementRevision != c.Request.EntitlementRevision || current.EntitlementRevision != p.EntitlementRevision || current.Preferences.Metadata.ETag != p.PreferenceTag || current.Preferences.Metadata.Revision != p.PreferenceRevision {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteReviewRequired
	}
	if !bytes.Equal(accountJSON(p.Selection), accountJSON(c.Request.Task.Selection)) || p.RetailBaseUnits.Validate() != nil || p.AuthorityGeneration == 0 || p.AuthorityGeneration > domain.MaxPerformanceAccountCounter || !performanceQuoteHash(p.AuthorityEvidenceHash) || !accountValidID(p.SourcePolicy.PolicyID, "policy") || p.SourcePolicy.Revision == 0 || p.SourcePolicy.Revision > domain.MaxPerformanceAccountCounter || !performanceQuoteHash(p.SourcePolicy.ContentHash) || p.AllowDevelopmentFixtureBenefits != s.options.DevelopmentFixtureBenefitsEnabled {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
	}
	refHash, e := quoteHash(p.SourcePolicy)
	if e != nil || p.PolicyETag != `"dreamecho-performance-policy-`+refHash[7:]+`"` || !s.quoteSchema("CustomerPerformanceCatalogDefinitionV1", p.CanonicalCatalogJSON, 262144) || !quoteTag.MatchString(p.CatalogTag) {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
	}
	catalog, e := accountCanonicalRaw(p.CanonicalCatalogJSON)
	if e != nil || p.CatalogTag != `"dreamecho-capability-catalog-`+accountHashBytes(catalog)[7:]+`"` {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
	}
	if p.RequiredModeKeys == nil || len(p.RequiredModeKeys) > 2 || p.SupportingPeriods == nil || len(p.SupportingPeriods) > 3 {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
	}
	seenModes := map[string]bool{}
	for _, mode := range p.RequiredModeKeys {
		if seenModes[mode] {
			return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
		}
		seenModes[mode] = true
		found := false
		for _, granted := range current.GrantedModeKeys {
			if granted == mode {
				found = true
			}
		}
		if !found {
			return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteReviewRequired
		}
	}
	if c.Request.Task.Selection.ModeKey != nil && !seenModes[*c.Request.Task.Selection.ModeKey] {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteReviewRequired
	}
	for _, support := range p.SupportingPeriods {
		found := false
		for _, actual := range current.Periods {
			if actual.PeriodID == support.PeriodID && actual.BenefitsAvailable && actual.State == "active" && bytes.Equal(accountJSON(actual), accountJSON(support)) {
				found = true
			}
		}
		if !found {
			return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteReviewRequired
		}
	}
	plan, e := domain.CompilePerformanceQuotaPlan(p.Selection, p.OfferQuotaPolicyKeys, p.CurrentQuotaPolicies, rows.Periods, now, domain.PerformanceOriginPolicy{AllowDevelopmentFixtureBenefits: s.options.DevelopmentFixtureBenefitsEnabled})
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	usage, e := s.store.ReadPerformanceQuotaUsage(ctx, a, append([]domain.PerformanceQuotaWindowKey{}, plan.Windows...))
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	decision, e := domain.EvaluatePerformanceQuoteQuota(plan, usage, p.RetailBaseUnits)
	if e != nil {
		if e == domain.ErrPerformanceQuoteInvalid {
			return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
		}
		return PerformanceQuoteWrite{}, false, e
	}
	if decision.ChargeKind == "free_allowance" && plan.FreeBasis != nil && plan.FreeBasis.PeriodID != "" {
		found := false
		for _, support := range p.SupportingPeriods {
			if support.PeriodID == plan.FreeBasis.PeriodID {
				found = true
			}
		}
		if !found {
			for _, actual := range current.Periods {
				if actual.PeriodID == plan.FreeBasis.PeriodID && actual.BenefitsAvailable && actual.State == "active" {
					p.SupportingPeriods = append(p.SupportingPeriods, actual)
					found = true
					break
				}
			}
		}
		if !found || len(p.SupportingPeriods) > 3 {
			return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
		}
	}
	sort.Slice(p.SupportingPeriods, func(i, j int) bool { return p.SupportingPeriods[i].PeriodID < p.SupportingPeriods[j].PeriodID })
	for i := 1; i < len(p.SupportingPeriods); i++ {
		if p.SupportingPeriods[i-1].PeriodID == p.SupportingPeriods[i].PeriodID {
			return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
		}
	}
	var entitlementUntil *time.Time
	for _, limit := range []*time.Time{p.AdmissionValidUntil, plan.ValidUntil} {
		if limit != nil && (entitlementUntil == nil || limit.Before(*entitlementUntil)) {
			v := *limit
			entitlementUntil = &v
		}
	}
	for _, support := range p.SupportingPeriods {
		until, e := domain.ParsePerformanceTimestamp(support.ValidUntil)
		if e != nil {
			return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
		}
		if entitlementUntil == nil || until.Before(*entitlementUntil) {
			v := until
			entitlementUntil = &v
		}
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	expires := now.Add(120 * time.Second)
	if entitlementUntil != nil && entitlementUntil.Before(expires) {
		expires = *entitlementUntil
	}
	for _, end := range []time.Time{day.AddDate(0, 0, 1), month.AddDate(0, 1, 0)} {
		if end.Before(expires) {
			expires = end
		}
	}
	expires = procurementQuoteExpiry(p.Procurement, expires)
	if !expires.After(now) {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteReviewRequired
	}
	stamp := func(v time.Time) string { return v.UTC().Format(time.RFC3339Nano) }
	supportHash, e := quoteHash(p.SupportingPeriods)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	ent := domain.PerformanceQuoteEntitlement{EntitlementRevision: p.EntitlementRevision, RequiredModeKeys: p.RequiredModeKeys, SupportingPeriods: p.SupportingPeriods, SupportHash: supportHash}
	if entitlementUntil != nil {
		v := stamp(*entitlementUntil)
		ent.ValidUntil = &v
	}
	priceVersion, e := quotePriceVersion(p.Selection, p.RetailBaseUnits)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	price := domain.PerformanceQuotePrice{CreditUnit: "dreamecho_credit", DisplayUnit: "diamond", CreditUnitsPerDisplayUnit: "1", RetailBaseUnits: p.RetailBaseUnits, ChargeUnits: decision.ChargeUnits, ChargeKind: decision.ChargeKind, PriceVersion: priceVersion}
	windows := []domain.PerformanceQuoteQuotaWindow{{Kind: "day", StartsAt: stamp(day), EndsAt: stamp(day.AddDate(0, 0, 1)), HardRemaining: decision.HardRemaining[0], FreeRemaining: decision.FreeRemaining[0]}, {Kind: "month", StartsAt: stamp(month), EndsAt: stamp(month.AddDate(0, 1, 0)), HardRemaining: decision.HardRemaining[1], FreeRemaining: decision.FreeRemaining[1]}}
	quota := domain.PerformanceQuoteQuotaSnapshot{EvaluatedAt: stamp(now), Windows: windows}
	if p.RetailBaseUnits > 0 && plan.FreeBasis != nil {
		h, e := quoteHash(plan.FreeBasis)
		if e != nil {
			return PerformanceQuoteWrite{}, false, e
		}
		quota.FreeBasisVersion = &h
	}
	quota.QuotaVersion, e = quoteHash(map[string]any{"evaluatedAt": quota.EvaluatedAt, "windows": quota.Windows, "freeBasisVersion": quota.FreeBasisVersion})
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	terms := domain.PerformanceQuoteTerms{OwnerScopeHash: owner, CatalogTag: p.CatalogTag, PreferenceTag: p.PreferenceTag, Task: c.Request.Task, Entitlement: ent, Price: price, Quota: quota}
	if p.Procurement != nil {
		terms.SchemaVersion = "2"
		terms.Procurement = p.Procurement
	}
	termsJSON, e := accountCanonical(terms)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	metadata := domain.PerformanceQuoteMetadata{QuoteID: s.options.NewID("perfquote"), IssuedAt: stamp(now), ExpiresAt: stamp(expires), ContentHash: accountHashBytes(termsJSON)}
	metadata.ETag, e = quoteEntityTag(metadata)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	out := PerformanceQuoteWrite{Kind: "located", Receipt: domain.PerformanceQuoteReceipt{OperationType: c.OperationType, TargetID: c.TargetID, OperationID: s.options.NewID("operation"), IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, OwnerScopeHash: owner, QuoteID: metadata.QuoteID, QuoteContentHash: metadata.ContentHash}, Quote: domain.PerformanceRetailQuote{Metadata: metadata, Terms: terms}}
	response, e := accountCanonical(out)
	if e != nil || !s.quoteSchema("PerformanceRetailQuoteWriteResultV1", response, 65536) {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
	}
	private := domain.PerformanceQuotePrivateSnapshot{SchemaVersion: "1", Actor: a, Approval: p, Plan: plan, Usage: usage}
	privateJSON, e := accountCanonical(private)
	if e != nil || accountRawBudget(privateJSON, 262144) != nil {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuotaUnsupported
	}
	record := PersistPerformanceQuote{Actor: a, Command: c, Approval: p, Plan: plan, Usage: usage, Result: out, IssuedAt: now, ExpiresAt: expires, CanonicalTermsJSON: termsJSON, CanonicalPrivateJSON: privateJSON, CanonicalResponseJSON: response, TermsHash: metadata.ContentHash, PrivateHash: accountHashBytes(privateJSON), ResponseHash: accountHashBytes(response)}
	expected := append([]byte{}, response...)
	saved, e := s.store.AppendPerformanceQuote(ctx, a, record)
	if e != nil {
		return PerformanceQuoteWrite{}, false, e
	}
	saved, e = s.validateQuoteOriginal(a, q, saved)
	if e != nil || !saved.Located || !bytes.Equal(expected, saved.Record.CanonicalResponseJSON) {
		return PerformanceQuoteWrite{}, false, ErrPerformanceQuoteUnavailable
	}
	return saved.Record.Result, true, nil
}
func performanceQuoteHash(v string) bool { return digest.MatchString(v) }
