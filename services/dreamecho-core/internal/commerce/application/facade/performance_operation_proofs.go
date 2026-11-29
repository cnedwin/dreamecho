package facade

import (
	"bytes"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
	"reflect"
	"time"
)

func operationSame(a, b any) bool {
	x, e := accountCanonical(map[string]any{"value": a})
	if e != nil {
		return false
	}
	y, e := accountCanonical(map[string]any{"value": b})
	return e == nil && bytes.Equal(x, y)
}
func (s *PerformanceOperationService) operationStored(raw []byte, schema string, max int, v any) bool {
	if !quoteTypedScalars(reflect.ValueOf(v), 0) || !s.operationSchema(schema, raw, max) {
		return false
	}
	c, e := accountCanonicalRaw(raw)
	return e == nil && bytes.Equal(c, raw) && accountTypedResponseMatches(v, raw)
}
func operationAllocationProof(f PerformanceFunding) ([]byte, string, error) {
	if domain.ValidatePerformanceFunding(f) != nil {
		return nil, "", ErrPerformanceOperationInvalid
	}
	projection := make([]any, 0, len(f.Allocations))
	for _, a := range f.Allocations {
		projection = append(projection, map[string]any{"window": a.Window, "hardQuantity": a.HardQuantity, "freeQuantity": a.FreeQuantity})
	}
	raw, e := accountCanonical(projection)
	if e != nil {
		return nil, "", ErrPerformanceOperationInvalid
	}
	return raw, accountHashBytes(raw), nil
}
func operationFundingState(f PerformanceFunding, basis *string) (PerformanceFundingState, error) {
	_, hash, e := operationAllocationProof(f)
	if e != nil {
		return PerformanceFundingState{}, e
	}
	windows := []PerformanceAcceptedQuotaWindowState{{Kind: "day"}, {Kind: "month"}}
	for i, a := range f.Allocations {
		w := &windows[i%2]
		start, end := a.Window.StartsAt.UTC().Format(time.RFC3339Nano), a.Window.EndsAt.UTC().Format(time.RFC3339Nano)
		if w.StartsAt == "" {
			w.StartsAt = start
			w.EndsAt = end
		} else if w.StartsAt != start || w.EndsAt != end {
			return PerformanceFundingState{}, ErrPerformanceOperationInvalid
		}
		switch a.State {
		case "RESERVED":
			w.HardHeld += a.HardQuantity
			w.FreeHeld += a.FreeQuantity
		case "USED":
			w.HardUsed += a.HardQuantity
			w.FreeUsed += a.FreeQuantity
		case "RELEASED":
			w.HardReleased += a.HardQuantity
			w.FreeReleased += a.FreeQuantity
		}
	}
	return PerformanceFundingState{ReservationID: f.Accepted.ReservationID, Phase: f.Phase, Money: f.Money, Quota: PerformanceAcceptedQuotaState{Quantity: 1, AllocationHash: hash, HardLogicalKeyCount: uint64(len(f.Allocations) / 2), FreeBasisVersion: basis, Windows: windows}}, nil
}

// Even uncapped work has public UTC day/month windows, while private allocation
// rows remain empty. Time comes from the admitted DB instant, never local now.
func operationFundingAt(f PerformanceFunding, basis *string, at time.Time) (PerformanceFundingState, error) {
	out, e := operationFundingState(f, basis)
	if e != nil {
		return out, e
	}
	if len(f.Allocations) == 0 {
		at = at.UTC()
		day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
		month := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
		out.Quota.Windows[0].StartsAt = day.Format(time.RFC3339Nano)
		out.Quota.Windows[0].EndsAt = day.AddDate(0, 0, 1).Format(time.RFC3339Nano)
		out.Quota.Windows[1].StartsAt = month.Format(time.RFC3339Nano)
		out.Quota.Windows[1].EndsAt = month.AddDate(0, 1, 0).Format(time.RFC3339Nano)
	}
	return out, nil
}
func (s *PerformanceOperationService) validateOperationQuote(a PerformanceOperationActor, r PerformanceQuoteRecord) error {
	q := quoteQuery(r.Command)
	current := operationChargeActor(a, "quote_original")
	proof := &PerformanceQuoteService{validator: s.validator}
	checked, e := proof.validateQuoteOriginal(current, q, PerformanceQuoteOriginal{Located: true, Record: r})
	if e != nil || !checked.Located {
		return ErrPerformanceOperationUnavailable
	}
	return nil
}
func contentWitnessValid(v PerformanceContentWitness, owner, op, kind, hash string, size uint64) bool {
	return v.Source.OwnerScopeHash == owner && v.Source.ContentHash == hash && accountValidID(v.Source.SourceID, "gensource") && v.Source.SourceRevision > 0 && v.Source.SourceRevision <= domain.MaxPerformanceAccountCounter && v.OperationID == op && v.Kind == kind && v.CanonicalBytes == size && size > 0 && v.SourceEpoch > 0 && v.SourceEpoch <= domain.MaxPerformanceAccountCounter && v.OwnerFence > 0 && v.OwnerFence <= domain.MaxPerformanceAccountCounter && accountHash.MatchString(v.DAGHash) && accountHash.MatchString(v.DependencyManifestHash) && accountHash.MatchString(v.CertificateHash)
}
func operationSourceMatchesQuote(p ApprovedPerformanceQuote, q ApprovedPerformanceQuote) bool {
	ref, e := accountCanonical(p.SourcePolicy)
	if e != nil || p.PolicyETag != `"dreamecho-performance-policy-`+accountHashBytes(ref)[7:]+`"` {
		return false
	}
	return p.OwnerScopeHash == q.OwnerScopeHash && p.CatalogTag == q.CatalogTag && p.PreferenceTag == q.PreferenceTag && p.PreferenceRevision == q.PreferenceRevision && p.EntitlementRevision == q.EntitlementRevision && operationSame(p.SourcePolicy, q.SourcePolicy) && p.PolicyETag == q.PolicyETag && p.RetailBaseUnits == q.RetailBaseUnits && operationSame(p.Selection, q.Selection) && operationSame(p.OfferQuotaPolicyKeys, q.OfferQuotaPolicyKeys) && operationSame(p.CurrentQuotaPolicies, q.CurrentQuotaPolicies) && p.AllowDevelopmentFixtureBenefits == q.AllowDevelopmentFixtureBenefits
}
func (s *PerformanceOperationService) validateAdmission(a PerformanceOperationActor, q PerformanceAdmissionOriginalQuery, v StoredPerformanceAdmissionOriginal) (StoredPerformanceAdmissionOriginal, error) {
	bad := func() (StoredPerformanceAdmissionOriginal, error) {
		return StoredPerformanceAdmissionOriginal{}, ErrPerformanceOperationUnavailable
	}
	if !v.Located {
		if v.Record != nil {
			return bad()
		}
		return v, nil
	}
	if v.Record == nil {
		return bad()
	}
	r := v.Record
	b := r.Write.Admission.Body
	receipt := r.Write.Receipt
	owner, e := PerformanceOperationScopeHash(a)
	if e != nil || r.Actor.TenantID != a.TenantID || r.Actor.PrincipalID != a.PrincipalID || r.Actor.Region != a.Region || domain.ValidatePerformanceOperationActor(r.Actor) != nil || r.Actor.Intent != "operation_create" || b.OwnerScopeHash != owner || b.Binding.OwnerScopeHash != owner || receipt.OwnerScopeHash != owner || q.OwnerScopeHash != owner {
		return bad()
	}
	if !s.operationStored(r.CanonicalAdmissionJSON, "PerformanceAdmissionBodyV1", 262144, b) || !s.operationStored(r.CanonicalResponseJSON, "PerformanceAdmissionWriteResultV1", 262144, r.Write) || r.AdmissionHash != accountHashBytes(r.CanonicalAdmissionJSON) || r.ResponseHash != accountHashBytes(r.CanonicalResponseJSON) {
		return bad()
	}
	h, tag, raw, e := operationTag("perfadmit", b)
	if e != nil || !bytes.Equal(raw, r.CanonicalAdmissionJSON) || h != r.AdmissionHash || r.Write.Admission.Metadata.ContentHash != h || r.Write.Admission.Metadata.Tag != tag || receipt.AdmissionContentHash != h || receipt.AdmissionTag != tag {
		return bad()
	}
	fpRaw, e := operationBindingEnvelope(b.Binding)
	if e != nil || !bytes.Equal(fpRaw, r.CanonicalBindingJSON) || r.BindingHash != accountHashBytes(fpRaw) || receipt.RequestFingerprint != r.BindingHash {
		return bad()
	}
	if q.OperationType != receipt.OperationType || q.TargetID != receipt.TargetID || q.IdempotencyKey != receipt.IdempotencyKey || q.RequestFingerprint != receipt.RequestFingerprint || receipt.OperationID != b.OperationID || receipt.AcceptedAt != b.AcceptedAt || b.Binding.OperationType != receipt.OperationType || b.Binding.TargetID != receipt.TargetID {
		return StoredPerformanceAdmissionOriginal{}, ErrPerformanceOperationConflict
	}
	at, e := domain.ParsePerformanceTimestamp(b.AcceptedAt)
	if e != nil {
		return bad()
	}
	expiry, e := domain.ParsePerformanceTimestamp(r.Actor.SubjectExpiresAt)
	if e != nil || !at.Before(expiry) {
		return bad()
	}
	if s.validateOperationQuote(a, r.Quote) != nil || !operationSame(r.Quote.Result.Quote, b.Quote) || r.Quote.PrivateHash != r.Approved.QuotePrivateHash || r.Quote.Result.Quote.Terms.OwnerScopeHash != owner {
		return bad()
	}
	if r.Approved.OperationID != b.OperationID || r.Approved.ReservationID != b.Funding.ReservationID || !operationSourceMatchesQuote(r.Approved.Source, r.Quote.Approval) || r.Approved.Readiness.OwnerScopeHash != owner || r.Approved.Readiness.Capability != b.Binding.Task.Selection.Capability || r.Approved.Readiness.OfferKey != b.Binding.Task.Selection.OfferKey || !accountHash.MatchString(r.Approved.Readiness.ConfigurationHash) || !accountHash.MatchString(r.Approved.Readiness.EvidenceHash) {
		return bad()
	}
	if r.Approved.Readiness.ExecutionKind != "production" && r.Approved.Readiness.ExecutionKind != "synthetic_fixture" {
		return bad()
	}
	cutoff, e := domain.ParsePerformanceTimestamp(r.Approved.AdmissionValidUntil)
	if e != nil || !at.Before(cutoff) {
		return bad()
	}
	cutoff, e = domain.ParsePerformanceTimestamp(r.Approved.Readiness.ValidUntil)
	if e != nil || !at.Before(cutoff) {
		return bad()
	}
	cmd := CreateAuthoringPerformanceCommand{Request: CreateAuthoringPerformanceRequest{OwnerScopeHash: owner, Acceptance: b.Binding.Acceptance}, InputHash: b.Binding.Task.InputHash, InputCanonicalBytes: b.Binding.Task.InputCanonicalBytes}
	cmd.Request.Input.Kind = "author_instruction"
	if r.Quote.Actor.RequiredRole == "PLAYER" {
		cmd.Request.Input.Kind = "approved_dialogue"
	}
	cmd.Request.Input.ReferenceSources = []PerformanceGenerationSourceReference{}
	expected, e := operationBinding(cmd, r.Quote)
	if e != nil || !operationSame(expected, b.Binding) {
		return bad()
	}
	if domain.ValidatePerformanceFunding(r.Funding) != nil || r.Funding.Phase != "OPEN" || r.Funding.Accepted.OperationID != b.OperationID || r.Funding.Accepted.ReservationID != b.Funding.ReservationID || r.Funding.Accepted.ChargeKind != b.Quote.Terms.Price.ChargeKind || r.Funding.Accepted.Units != b.Quote.Terms.Price.ChargeUnits {
		return bad()
	}
	funding, e := operationFundingAt(r.Funding, b.Quote.Terms.Quota.FreeBasisVersion, at)
	if e != nil || !operationSame(funding, b.Funding) {
		return bad()
	}
	allocations, allocationHash, e := operationAllocationProof(r.Funding)
	if e != nil || !bytes.Equal(allocations, r.CanonicalAllocationsJSON) || allocationHash != r.AllocationHash {
		return bad()
	}
	if b.Anchor.Kind != "account_operation" || b.Anchor.OperationID != b.OperationID || !operationSame(b.Anchor.Purpose, b.Binding.Task.Purpose) || !operationSame(b.InputSource, r.Approved.Input.Source) || !contentWitnessValid(r.Approved.Input, owner, b.OperationID, "INPUT", b.Binding.Task.InputHash, b.Binding.Task.InputCanonicalBytes) {
		return bad()
	}
	private := domain.PerformanceAcceptedPrivate{SchemaVersion: "1", Actor: r.Actor, Approved: r.Approved, Funding: r.Funding}
	canonical, e := accountCanonical(private)
	if e != nil || len(canonical) > 1048576 || !bytes.Equal(canonical, r.CanonicalPrivateJSON) || accountHashBytes(canonical) != r.PrivateHash || accountRawBudget(canonical, 1048576) != nil {
		return bad()
	}
	copy := *r
	copy.CanonicalBindingJSON = append([]byte{}, r.CanonicalBindingJSON...)
	copy.CanonicalAdmissionJSON = append([]byte{}, r.CanonicalAdmissionJSON...)
	copy.CanonicalResponseJSON = append([]byte{}, r.CanonicalResponseJSON...)
	copy.CanonicalPrivateJSON = append([]byte{}, r.CanonicalPrivateJSON...)
	copy.CanonicalAllocationsJSON = append([]byte{}, r.CanonicalAllocationsJSON...)
	copy.Funding = domain.ClonePerformanceFunding(r.Funding)
	var write PerformanceAdmissionWrite
	if json.Unmarshal(copy.CanonicalResponseJSON, &write) != nil {
		return bad()
	}
	copy.Write = write
	var detached domain.PerformanceAcceptedPrivate
	if json.Unmarshal(copy.CanonicalPrivateJSON, &detached) != nil {
		return bad()
	}
	copy.Approved = detached.Approved
	copy.Actor = detached.Actor
	copy.Quote, e = operationQuoteCopy(r.Quote)
	if e != nil {
		return bad()
	}
	return StoredPerformanceAdmissionOriginal{Located: true, Record: &copy}, nil
}
