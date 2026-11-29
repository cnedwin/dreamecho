package facade

import (
	"bytes"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
	"regexp"
	"time"
)

var quoteTag = regexp.MustCompile(`^"dreamecho-capability-catalog-[0-9a-f]{64}"$`)

func quoteFamily(op string) (target, role, kind string) {
	switch op {
	case "performance_quote.create":
		return "performance-quotes", "PLAYER", "dreamecho.commerce.performance_quote.create.v1"
	case "authoring_performance_quote.create":
		return "authoring-performance-quotes", "AUTHOR", "dreamecho.commerce.authoring_performance_quote.create.v1"
	}
	return "", "", ""
}
func quoteScope(a ChargeActor) (string, error) {
	b, e := accountCanonical(map[string]any{"tenantId": a.TenantID, "principalId": a.PrincipalID, "region": a.Region})
	if e != nil {
		return "", ErrPerformanceQuoteInvalid
	}
	return accountHashBytes(b), nil
}
func quoteFingerprint(r PerformanceQuoteRequest, op string) (string, error) {
	_, _, kind := quoteFamily(op)
	if kind == "" {
		return "", ErrPerformanceQuoteInvalid
	}
	b, e := accountCanonical(map[string]any{"kind": kind, "request": r})
	if e != nil {
		return "", e
	}
	return accountHashBytes(b), nil
}
func (s *PerformanceQuoteService) quoteSchema(name string, raw []byte, max int) bool {
	return s != nil && s.validator != nil && accountRawBudget(raw, max) == nil && s.validator.Validate("#/$defs/"+name, raw) == nil
}
func (s *PerformanceQuoteService) DecodeCreate(raw []byte, key, op string) (PerformanceQuoteCommand, error) {
	c := PerformanceQuoteCommand{}
	target, role, _ := quoteFamily(op)
	if target == "" || !originalKey.MatchString(key) || !s.quoteSchema("CreatePerformanceRetailQuoteRequest", raw, 16384) {
		return c, ErrPerformanceQuoteInvalid
	}
	if json.Unmarshal(raw, &c.Request) != nil || domain.ValidatePerformanceQuoteTask(c.Request.Task, role) != nil {
		return c, ErrPerformanceQuoteInvalid
	}
	task, e := accountCanonical(c.Request.Task)
	if e != nil || len(task) > 8192 {
		return c, ErrPerformanceQuoteInvalid
	}
	c.OperationType = op
	c.TargetID = target
	c.IdempotencyKey = key
	c.CanonicalRequestJSON, e = accountCanonical(c.Request)
	if e != nil {
		return c, ErrPerformanceQuoteInvalid
	}
	c.RequestFingerprint, e = quoteFingerprint(c.Request, op)
	return c, e
}
func (s *PerformanceQuoteService) DecodeOriginal(raw []byte) (PerformanceQuoteOriginalQuery, error) {
	q := PerformanceQuoteOriginalQuery{}
	if !s.quoteSchema("PerformanceRetailQuoteOriginalReadQueryV1", raw, 4096) || json.Unmarshal(raw, &q) != nil {
		return q, ErrPerformanceQuoteInvalid
	}
	target, _, _ := quoteFamily(q.OperationType)
	if target == "" || target != q.TargetID {
		return q, ErrPerformanceQuoteInvalid
	}
	return q, nil
}
func (s *PerformanceQuoteService) command(c PerformanceQuoteCommand) (PerformanceQuoteCommand, error) {
	v, e := s.DecodeCreate(c.CanonicalRequestJSON, c.IdempotencyKey, c.OperationType)
	if e != nil || v.TargetID != c.TargetID || v.RequestFingerprint != c.RequestFingerprint || !accountTypedResponseMatches(c.Request, v.CanonicalRequestJSON) {
		return v, ErrPerformanceQuoteInvalid
	}
	return v, nil
}
func quoteHash(v any) (string, error) {
	b, e := accountCanonical(v)
	if e != nil {
		return "", e
	}
	return accountHashBytes(b), nil
}
func quotePriceVersion(selection domain.PerformanceOfferSelection, base CreditUnits) (string, error) {
	return quoteHash(map[string]any{"kind": "dreamecho.commerce.performance.retail_price.v1", "creditUnit": "dreamecho_credit", "displayUnit": "diamond", "creditUnitsPerDisplayUnit": "1", "selection": selection, "quantity": 1, "retailBaseUnits": base})
}
func quoteEntityTag(m domain.PerformanceQuoteMetadata) (string, error) {
	h, e := quoteHash(map[string]any{"quoteId": m.QuoteID, "contentHash": m.ContentHash, "issuedAt": m.IssuedAt, "expiresAt": m.ExpiresAt})
	if e != nil {
		return "", e
	}
	return `"dreamecho-performance-quote-` + h[7:] + `"`, nil
}
func quoteQuery(c PerformanceQuoteCommand) PerformanceQuoteOriginalQuery {
	return PerformanceQuoteOriginalQuery{OperationType: c.OperationType, TargetID: c.TargetID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, OwnerScopeHash: c.Request.OwnerScopeHash}
}

func (s *PerformanceQuoteService) validateQuoteOriginal(a ChargeActor, q PerformanceQuoteOriginalQuery, v PerformanceQuoteOriginal) (PerformanceQuoteOriginal, error) {
	bad := func() (PerformanceQuoteOriginal, error) {
		return PerformanceQuoteOriginal{}, ErrPerformanceQuoteUnavailable
	}
	if !v.Located {
		return v, nil
	}
	r := v.Record
	if !s.quoteSchema("PerformanceRetailQuoteWriteResultV1", r.CanonicalResponseJSON, 65536) || !accountTypedResponseMatches(r.Result, r.CanonicalResponseJSON) || accountHashBytes(r.CanonicalResponseJSON) != r.ResponseHash {
		return bad()
	}
	if s.validateProcurementOriginal(r) != nil {
		return bad()
	}
	c, e := s.command(r.Command)
	if e != nil {
		return bad()
	}
	if c.OperationType != q.OperationType || c.TargetID != q.TargetID || c.IdempotencyKey != q.IdempotencyKey || c.RequestFingerprint != q.RequestFingerprint || c.Request.OwnerScopeHash != q.OwnerScopeHash {
		return PerformanceQuoteOriginal{}, ErrPerformanceQuoteConflict
	}
	owner, _ := quoteScope(a)
	out := r.Result
	terms := out.Quote.Terms
	m := out.Quote.Metadata
	receipt := out.Receipt
	if owner != q.OwnerScopeHash || receipt.OperationType != c.OperationType || receipt.TargetID != c.TargetID || receipt.IdempotencyKey != c.IdempotencyKey || receipt.RequestFingerprint != c.RequestFingerprint || receipt.OwnerScopeHash != owner || receipt.QuoteID != m.QuoteID || receipt.QuoteContentHash != m.ContentHash || !accountValidID(receipt.OperationID, "operation") || !accountValidID(m.QuoteID, "perfquote") || out.Kind != "located" || out.Quote.ReservesFunds || out.Quote.ReservesQuota || out.Quote.AuthorizesExecution {
		return bad()
	}
	rebuilt := PerformanceQuoteRequest{OwnerScopeHash: terms.OwnerScopeHash, CatalogTag: terms.CatalogTag, PreferenceTag: terms.PreferenceTag, EntitlementRevision: terms.Entitlement.EntitlementRevision, Task: terms.Task}
	b, e := accountCanonical(rebuilt)
	if e != nil || !bytes.Equal(b, c.CanonicalRequestJSON) {
		return bad()
	}
	b, e = accountCanonical(terms)
	if e != nil || !bytes.Equal(b, r.CanonicalTermsJSON) || accountHashBytes(b) != m.ContentHash || r.TermsHash != m.ContentHash {
		return bad()
	}
	tag, e := quoteEntityTag(m)
	if e != nil || tag != m.ETag {
		return bad()
	}
	issued, e := domain.ParsePerformanceTimestamp(m.IssuedAt)
	if e != nil {
		return bad()
	}
	expires, e := domain.ParsePerformanceTimestamp(m.ExpiresAt)
	if e != nil || !expires.After(issued) || expires.After(issued.Add(120*1000000000)) || !r.IssuedAt.Equal(issued) || !r.ExpiresAt.Equal(expires) {
		return bad()
	}
	if accountRawBudget(r.CanonicalPrivateJSON, 262144) != nil || accountHashBytes(r.CanonicalPrivateJSON) != r.PrivateHash {
		return bad()
	}
	var private domain.PerformanceQuotePrivateSnapshot
	decoder := json.NewDecoder(bytes.NewReader(r.CanonicalPrivateJSON))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&private) != nil || private.SchemaVersion != "1" || domain.ValidatePerformanceChargeActor(private.Actor) != nil || private.Actor.TenantID != a.TenantID || private.Actor.PrincipalID != a.PrincipalID || private.Actor.Region != a.Region || private.Actor.RequiredRole != a.RequiredRole {
		return bad()
	}
	stored := domain.PerformanceQuotePrivateSnapshot{SchemaVersion: "1", Actor: r.Actor, Approval: r.Approval, Plan: r.Plan, Usage: r.Usage}
	pb, e := accountCanonical(stored)
	if e != nil || !bytes.Equal(pb, r.CanonicalPrivateJSON) {
		return bad()
	}
	refHash, e := quoteHash(private.Approval.SourcePolicy)
	if e != nil || private.Approval.PolicyETag != `"dreamecho-performance-policy-`+refHash[7:]+`"` || private.Approval.OwnerScopeHash != owner || private.Approval.CatalogTag != terms.CatalogTag || private.Approval.PreferenceTag != terms.PreferenceTag || private.Approval.EntitlementRevision != terms.Entitlement.EntitlementRevision {
		return bad()
	}
	if !accountValidID(private.Approval.SourcePolicy.PolicyID, "policy") || private.Approval.SourcePolicy.Revision == 0 || private.Approval.SourcePolicy.Revision > domain.MaxPerformanceAccountCounter || !performanceQuoteHash(private.Approval.SourcePolicy.ContentHash) || !bytes.Equal(accountJSON(private.Approval.Selection), accountJSON(terms.Task.Selection)) || !bytes.Equal(accountJSON(private.Approval.RequiredModeKeys), accountJSON(terms.Entitlement.RequiredModeKeys)) || !bytes.Equal(accountJSON(private.Approval.SupportingPeriods), accountJSON(terms.Entitlement.SupportingPeriods)) {
		return bad()
	}
	d, e := domain.EvaluatePerformanceQuoteQuota(private.Plan, private.Usage, private.Approval.RetailBaseUnits)
	if e != nil || d.ChargeKind != terms.Price.ChargeKind || d.ChargeUnits != terms.Price.ChargeUnits || terms.Price.RetailBaseUnits != private.Approval.RetailBaseUnits {
		return bad()
	}
	price, e := quotePriceVersion(terms.Task.Selection, terms.Price.RetailBaseUnits)
	if e != nil || price != terms.Price.PriceVersion {
		return bad()
	}
	h, e := quoteHash(terms.Entitlement.SupportingPeriods)
	if e != nil || h != terms.Entitlement.SupportHash {
		return bad()
	}
	h, e = quoteHash(map[string]any{"evaluatedAt": terms.Quota.EvaluatedAt, "windows": terms.Quota.Windows, "freeBasisVersion": terms.Quota.FreeBasisVersion})
	if e != nil || h != terms.Quota.QuotaVersion {
		return bad()
	}
	if len(terms.Quota.Windows) != 2 || terms.Quota.EvaluatedAt != m.IssuedAt {
		return bad()
	}
	day := time.Date(issued.Year(), issued.Month(), issued.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(issued.Year(), issued.Month(), 1, 0, 0, 0, 0, time.UTC)
	starts := []time.Time{day, month}
	ends := []time.Time{day.AddDate(0, 0, 1), month.AddDate(0, 1, 0)}
	for i, w := range terms.Quota.Windows {
		if (i == 0 && w.Kind != "day") || (i == 1 && w.Kind != "month") || w.StartsAt != starts[i].Format(time.RFC3339Nano) || w.EndsAt != ends[i].Format(time.RFC3339Nano) || !bytes.Equal(accountJSON(w.HardRemaining), accountJSON(d.HardRemaining[i])) || !bytes.Equal(accountJSON(w.FreeRemaining), accountJSON(d.FreeRemaining[i])) || expires.After(ends[i]) {
			return bad()
		}
	}
	var until *time.Time
	for _, v := range []*time.Time{private.Approval.AdmissionValidUntil, private.Plan.ValidUntil} {
		if v != nil && (until == nil || v.Before(*until)) {
			copy := *v
			until = &copy
		}
	}
	for i, support := range terms.Entitlement.SupportingPeriods {
		v, e := domain.ParsePerformanceTimestamp(support.ValidUntil)
		if e != nil || !v.After(issued) || (i > 0 && terms.Entitlement.SupportingPeriods[i-1].PeriodID >= support.PeriodID) {
			return bad()
		}
		if until == nil || v.Before(*until) {
			copy := v
			until = &copy
		}
	}
	if until == nil {
		if terms.Entitlement.ValidUntil != nil {
			return bad()
		}
	} else if terms.Entitlement.ValidUntil == nil || *terms.Entitlement.ValidUntil != until.UTC().Format(time.RFC3339Nano) || expires.After(*until) {
		return bad()
	}
	if terms.Price.RetailBaseUnits > 0 && private.Plan.FreeBasis != nil {
		h, e = quoteHash(private.Plan.FreeBasis)
		if e != nil || terms.Quota.FreeBasisVersion == nil || *terms.Quota.FreeBasisVersion != h {
			return bad()
		}
	} else if terms.Quota.FreeBasisVersion != nil {
		return bad()
	}
	out.CanonicalResponseJSON = append([]byte{}, r.CanonicalResponseJSON...)
	out.ResponseHash = r.ResponseHash
	v.Record.Result = out
	return v, nil
}
