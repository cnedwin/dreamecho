package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
	"time"
)

func (s *PerformanceOperationService) acceptOriginal(a PerformanceOperationActor, c CreateAuthoringPerformanceCommand, v StoredPerformanceAdmissionOriginal) (PerformanceAdmissionWrite, error) {
	if !v.Located || v.Record == nil {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	receipt := v.Record.Write.Receipt
	q := PerformanceAdmissionOriginalQuery{OperationType: receipt.OperationType, TargetID: receipt.TargetID, OwnerScopeHash: c.Request.OwnerScopeHash, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: receipt.RequestFingerprint}
	checked, e := s.validateAdmission(a, q, v)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	binding, e := operationBinding(c, checked.Record.Quote)
	if e != nil || !operationSame(binding, checked.Record.Write.Admission.Body.Binding) {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationConflict
	}
	return checked.Record.Write, nil
}
func operationControlActor(a PerformanceOperationActor, c PerformanceControlWitness) PerformanceTerminalActor {
	return PerformanceTerminalActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region, OperationID: c.OperationID, WorkerID: c.WorkerID, AssignmentID: c.AssignmentID, AssignedServiceLogin: c.AssignedServiceLogin, WriterID: c.WriterID, ControlVersion: c.ControlVersion, Fence: c.Fence, AuthorityGeneration: c.AuthorityGeneration, WriterEvidenceHash: c.WriterEvidenceHash}
}
func operationAllocations(q PerformanceQuoteRecord) []domain.PerformanceQuotaAllocation {
	out := make([]domain.PerformanceQuotaAllocation, 0, len(q.Plan.Windows))
	freeKey := ""
	if q.Result.Quote.Terms.Price.ChargeKind == "free_allowance" && q.Plan.FreeBasis != nil {
		freeKey = q.Plan.FreeBasis.Rule.Key
	}
	for _, w := range q.Plan.Windows {
		free := uint64(0)
		if freeKey != "" && w.LogicalKey == freeKey {
			free = 1
		}
		out = append(out, domain.PerformanceQuotaAllocation{Window: w, HardQuantity: 1, FreeQuantity: free, State: "RESERVED"})
	}
	return out
}
func (s *PerformanceOperationService) freshSource(a PerformanceOperationActor, p ApprovedPerformanceAdmission, q PerformanceQuoteRecord, at time.Time) (domain.PerformanceCompiledQuotaPlan, error) {
	empty := domain.PerformanceCompiledQuotaPlan{}
	if !operationSourceMatchesQuote(p.Source, q.Approval) || p.Source.AllowDevelopmentFixtureBenefits != s.options.DevelopmentFixtureBenefitsEnabled {
		return empty, ErrPerformanceQuoteReviewRequired
	}
	qa := operationChargeActor(a, "quote_create")
	proof := &PerformanceQuoteService{validator: s.validator, proofs: &PerformanceAccountService{validator: s.validator}}
	rows, e := proof.fundingRows(qa, p.Source.Funding.Rows)
	if e != nil {
		return empty, ErrPerformanceOperationUnavailable
	}
	current, e := domain.ReducePerformanceAccount(rows, at, domain.PerformanceOriginPolicy{AllowDevelopmentFixtureBenefits: s.options.DevelopmentFixtureBenefitsEnabled})
	if e != nil {
		return empty, ErrPerformanceOperationUnavailable
	}
	if current.EntitlementRevision != p.Source.EntitlementRevision || current.Preferences.Metadata.Revision != p.Source.PreferenceRevision || current.Preferences.Metadata.ETag != p.Source.PreferenceTag {
		return empty, ErrPerformanceQuoteReviewRequired
	}
	if !s.operationSchema("CustomerPerformanceCatalogDefinitionV1", p.Source.CanonicalCatalogJSON, 262144) {
		return empty, ErrPerformanceOperationUnavailable
	}
	raw, e := accountCanonicalRaw(p.Source.CanonicalCatalogJSON)
	if e != nil || p.Source.CatalogTag != `"dreamecho-capability-catalog-`+accountHashBytes(raw)[7:]+`"` {
		return empty, ErrPerformanceOperationUnavailable
	}
	var catalog struct {
		Kind  string `json:"kind"`
		Modes []struct {
			Key     string `json:"key"`
			Enabled bool   `json:"enabled"`
		} `json:"modes"`
		Offers []struct {
			Key               string             `json:"key"`
			Capability        string             `json:"capability"`
			FixedDiamondUnits domain.CreditUnits `json:"fixedDiamondUnits"`
			RequiredModeKeys  []string           `json:"requiredModeKeys"`
		} `json:"offers"`
	}
	if json.Unmarshal(raw, &catalog) != nil || catalog.Kind != "configured" {
		return empty, ErrPerformanceOperationUnavailable
	}
	enabled := map[string]bool{}
	for _, m := range catalog.Modes {
		if m.Enabled {
			enabled[m.Key] = true
		}
	}
	active := map[string]bool{}
	for _, m := range current.GrantedModeKeys {
		if enabled[m] {
			active[m] = true
		}
	}
	eligible := false
	for _, offer := range catalog.Offers {
		if offer.Key != p.Source.Selection.OfferKey || offer.Capability != p.Source.Selection.Capability {
			continue
		}
		if offer.FixedDiamondUnits != p.Source.RetailBaseUnits {
			return empty, ErrPerformanceQuoteReviewRequired
		}
		eligible = len(offer.RequiredModeKeys) == 0
		for _, m := range offer.RequiredModeKeys {
			eligible = eligible || active[m]
		}
	}
	if !eligible {
		return empty, ErrPerformanceQuoteReviewRequired
	}
	plan, e := domain.CompilePerformanceQuotaPlan(p.Source.Selection, p.Source.OfferQuotaPolicyKeys, p.Source.CurrentQuotaPolicies, rows.Periods, at, domain.PerformanceOriginPolicy{AllowDevelopmentFixtureBenefits: s.options.DevelopmentFixtureBenefitsEnabled})
	if e != nil {
		return empty, e
	}
	if !operationSame(plan.Windows, q.Plan.Windows) || !operationSame(plan.Rules, q.Plan.Rules) || !operationSame(plan.Sources, q.Plan.Sources) || !operationSame(plan.FreeBasis, q.Plan.FreeBasis) {
		return empty, ErrPerformanceQuoteReviewRequired
	}
	return plan, nil
}
func (s *PerformanceOperationService) Accept(ctx context.Context, a PerformanceOperationActor, c CreateAuthoringPerformanceCommand, p ApprovedPerformanceAdmission) (PerformanceAdmissionWrite, error) {
	if !s.ready() {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil || a.Intent != "operation_create" {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationInvalid
	}
	c, e := s.operationCommand(c)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	owner, e := PerformanceOperationScopeHash(a)
	if e != nil || owner != c.Request.OwnerScopeHash {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationInvalid
	}
	original, e := s.store.FindPerformanceAdmissionByKey(ctx, a, c.IdempotencyKey)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	if original.Located {
		return s.acceptOriginal(a, c, original)
	}
	if original.Record != nil {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	q, e := s.store.ReadPerformanceQuoteForAcceptance(ctx, a, c.Request.Acceptance.QuoteID)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	if s.validateOperationQuote(a, q) != nil {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	binding, e := operationBinding(c, q)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	var supportedPurpose struct {
		Editor struct {
			Kind string `json:"kind"`
		} `json:"editor"`
	}
	if !playerMediaOperationTask(c, q) && !(q.Actor.RequiredRole == "PLAYER" && imageVideoOperationTask(c, q)) && (json.Unmarshal(binding.Task.Purpose, &supportedPurpose) != nil || (supportedPurpose.Editor.Kind != "character_asset" && supportedPurpose.Editor.Kind != "world_draft")) {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	if !accountValidID(p.OperationID, "perfop") || !accountValidID(p.ReservationID, "reservation") || p.QuotePrivateHash != q.PrivateHash || p.Control.OperationID != p.OperationID || p.Control.Status != "accepted" || domain.ValidatePerformanceControlWitness(p.Control) != nil || domain.ValidatePerformanceTerminalActor(operationControlActor(a, p.Control)) != nil || !contentWitnessValid(p.Input, owner, p.OperationID, "INPUT", c.InputHash, c.InputCanonicalBytes) {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	if p.Readiness.OwnerScopeHash != owner || p.Readiness.Capability != binding.Task.Selection.Capability || p.Readiness.OfferKey != binding.Task.Selection.OfferKey || (p.Readiness.ExecutionKind != "production" && p.Readiness.ExecutionKind != "synthetic_fixture") || !accountHash.MatchString(p.Readiness.ConfigurationHash) || !accountHash.MatchString(p.Readiness.EvidenceHash) {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	source, e := quoteApprovalCopy(p.Source)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	p.Source = source
	accepted := PerformanceAcceptedCharge{OperationID: p.OperationID, ReservationID: p.ReservationID, ChargeKind: q.Result.Quote.Terms.Price.ChargeKind, Units: q.Result.Quote.Terms.Price.ChargeUnits}
	funding, e := domain.NewPerformanceFunding(accepted, operationAllocations(q))
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	fp, e := PerformanceAdmissionFingerprint(binding)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	metadata := PerformanceAdmissionCommandMetadata{IdempotencyKey: c.IdempotencyKey, RequestFingerprint: fp, OwnerScopeHash: owner, Acceptance: c.Request.Acceptance, InputHash: c.InputHash, InputCanonicalBytes: c.InputCanonicalBytes}
	locked, e := s.store.LockPerformanceAdmissionFunding(ctx, a, PerformanceAdmissionFundingRequest{Actor: a, Command: metadata, Approved: p, Quote: q, Funding: funding})
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	if locked.ExistingOriginal != nil {
		return s.acceptOriginal(a, c, StoredPerformanceAdmissionOriginal{Located: true, Record: locked.ExistingOriginal})
	}
	if locked.QuoteAcceptedOperationID != nil {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationStateConflict
	}
	now := locked.Now.UTC()
	expires, e := domain.ParsePerformanceTimestamp(q.Result.Quote.Metadata.ExpiresAt)
	if e != nil || now.IsZero() || !now.Before(expires) {
		return PerformanceAdmissionWrite{}, ErrPerformanceQuoteExpired
	}
	if !operationSame(locked.Quote.Result, q.Result) || locked.Quote.PrivateHash != q.PrivateHash || !operationSame(locked.Control, p.Control) {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	for _, deadline := range []string{a.SubjectExpiresAt, p.AdmissionValidUntil, p.Readiness.ValidUntil, p.Control.ExecutionDeadlineAt} {
		until, e := domain.ParsePerformanceTimestamp(deadline)
		if e != nil || !now.Before(until) {
			return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
		}
	}
	plan, e := s.freshSource(a, p, q, now)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	if len(locked.Usage) != len(plan.Windows) {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	usage := make([]PerformanceQuotaUsage, 0, len(locked.Usage))
	for _, u := range locked.Usage {
		if u.Revision > domain.MaxPerformanceAccountCounter {
			return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
		}
		usage = append(usage, u.Usage)
	}
	decision, e := domain.EvaluatePerformanceQuoteQuota(plan, usage, q.Approval.RetailBaseUnits)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	if decision.ChargeKind != accepted.ChargeKind || decision.ChargeUnits != accepted.Units {
		return PerformanceAdmissionWrite{}, ErrPerformanceQuoteReviewRequired
	}
	if !domain.PerformanceFundingAt(funding, now) {
		return PerformanceAdmissionWrite{}, ErrPerformanceQuoteExpired
	}
	wallet := locked.Wallet
	if accepted.Units > 0 {
		if !wallet.Exists {
			return PerformanceAdmissionWrite{}, domain.ErrInsufficientCredits
		}
		available, e := wallet.Balance.Sub(wallet.Held)
		if e != nil || wallet.Available != available || wallet.Currency != "CREDIT" || !accountValidID(wallet.AccountID, "wallet") || wallet.Revision > domain.MaxPerformanceAccountCounter {
			return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
		}
		if wallet.Available < accepted.Units {
			return PerformanceAdmissionWrite{}, domain.ErrInsufficientCredits
		}
	} else {
		locked.Wallet = PerformanceWalletSnapshot{Currency: "CREDIT"}
	}
	var purpose PerformanceAuthorPurpose
	if json.Unmarshal(binding.Task.Purpose, &purpose) != nil {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationInvalid
	}
	fs, e := operationFundingAt(funding, q.Result.Quote.Terms.Quota.FreeBasisVersion, now)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	body := PerformanceAdmissionBody{OperationID: p.OperationID, OwnerScopeHash: owner, Binding: binding, Anchor: PerformanceReservationAnchor{Kind: "account_operation", OperationID: p.OperationID, Purpose: purpose}, Quote: q.Result.Quote, InputSource: p.Input.Source, Funding: fs, AcceptedAt: now.Format(time.RFC3339Nano)}
	hash, tag, bodyJSON, e := operationTag("perfadmit", body)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	write := PerformanceAdmissionWrite{Admission: PerformanceAdmission{Body: body, Metadata: PerformanceAdmissionMetadata{ContentHash: hash, Tag: tag}}, Receipt: PerformanceAdmissionReceipt{OperationID: p.OperationID, OperationType: binding.OperationType, TargetID: binding.TargetID, OwnerScopeHash: owner, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: fp, AdmissionContentHash: hash, AdmissionTag: tag, AcceptedAt: body.AcceptedAt}}
	response, e := accountCanonical(write)
	if e != nil || !s.operationSchema("PerformanceAdmissionWriteResultV1", response, 262144) {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	private, e := accountCanonical(domain.PerformanceAcceptedPrivate{SchemaVersion: "1", Actor: a, Approved: p, Funding: funding})
	if e != nil || accountRawBudget(private, 1048576) != nil {
		return PerformanceAdmissionWrite{}, ErrPerformanceQuotaUnsupported
	}
	envelope, e := operationBindingEnvelope(binding)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	allocations, allocationHash, e := operationAllocationProof(funding)
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	record := PerformanceAdmissionRecord{Actor: a, Write: write, Funding: funding, Approved: p, Quote: q, CanonicalBindingJSON: envelope, CanonicalAdmissionJSON: bodyJSON, CanonicalResponseJSON: response, CanonicalPrivateJSON: private, CanonicalAllocationsJSON: allocations, BindingHash: fp, AdmissionHash: hash, ResponseHash: accountHashBytes(response), PrivateHash: accountHashBytes(private), AllocationHash: allocationHash}
	query := PerformanceAdmissionOriginalQuery{OperationType: binding.OperationType, TargetID: binding.TargetID, OwnerScopeHash: owner, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: fp}
	if _, e = s.validateAdmission(a, query, StoredPerformanceAdmissionOriginal{Located: true, Record: &record}); e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	saved, e := s.store.AppendPerformanceAdmission(ctx, a, PersistPerformanceAdmission{Record: record, Command: metadata, Locked: locked})
	if e != nil {
		return PerformanceAdmissionWrite{}, e
	}
	saved, e = s.validateAdmission(a, query, saved)
	if e != nil || !saved.Located || !bytes.Equal(response, saved.Record.CanonicalResponseJSON) {
		return PerformanceAdmissionWrite{}, ErrPerformanceOperationUnavailable
	}
	return saved.Record.Write, nil
}
func (s *PerformanceOperationService) InspectAdmission(ctx context.Context, a PerformanceOperationActor, q PerformanceAdmissionOriginalQuery) (StoredPerformanceAdmissionOriginal, error) {
	if !s.ready() {
		return StoredPerformanceAdmissionOriginal{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil {
		return StoredPerformanceAdmissionOriginal{}, ErrPerformanceOperationInvalid
	}
	q, e := s.DecodeAdmissionOriginal(accountJSON(q))
	if e != nil {
		return StoredPerformanceAdmissionOriginal{}, e
	}
	owner, e := PerformanceOperationScopeHash(a)
	if e != nil || q.OwnerScopeHash != owner {
		return StoredPerformanceAdmissionOriginal{}, ErrPerformanceOperationInvalid
	}
	a.Intent = "admission_original"
	v, e := s.store.InspectPerformanceAdmission(ctx, a, q)
	if e != nil {
		return StoredPerformanceAdmissionOriginal{}, e
	}
	return s.validateAdmission(a, q, v)
}
