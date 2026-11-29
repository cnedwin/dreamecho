package facade

import (
	"context"
	"encoding/json"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

// Only existing Commerce facades can write funds/quota. Procurement metadata
// freezes supplier limits and never becomes a second customer/supplier ledger.
type ImageVideoExistingFunding struct {
	Customer        *CustomerPerformanceService
	Quotes          *commerce.PerformanceQuoteService
	Operations      *commerce.PerformanceOperationService
	Sources         *content.GenerationSourceService
	Coordinator     *Service
	Registry        ports.ImageVideoRegistryReader
	Source          *ImageVideoExistingSource
	Validator       CanonicalValidator
	FixtureBenefits bool
}
type ImageVideoFinancialQuote struct {
	// Non-nil only after exact read-only recovery of an already frozen original.
	Frozen   *domain.ImageVideoFrozenQuote
	Result   commerce.PerformanceQuoteWrite
	Request  commerce.PerformanceQuoteRequest
	Approved commerce.ApprovedPerformanceQuote
	Plan     domain.CapabilityProcurementPlan
	Backends []domain.ImageVideoBackend
}
type ImageVideoFinancialReview struct {
	Quote      commerce.PerformanceQuoteRecord
	Approved   commerce.ApprovedPerformanceQuote
	Actor      commerce.PerformanceOperationActor
	Acceptance commerce.PerformanceQuoteAcceptance
}
type ImageVideoFinancialAdmission struct {
	Write      commerce.PerformanceAdmissionWrite
	Source     domain.ImageVideoSource
	Control    commerce.PerformanceControlWitness
	DeadlineAt time.Time
}

func (s *ImageVideoExistingFunding) Review(ctx context.Context, sub identity.Subject, source domain.ImageVideoSource, q domain.ImageVideoCreateRequest, frozen domain.ImageVideoFrozenQuote) (ImageVideoFinancialReview, error) {
	var out ImageVideoFinancialReview
	planHash, e := imageVideoObjectHash(frozen.Plan)
	if e != nil {
		return out, e
	}
	if s == nil || s.Operations == nil || s.Validator == nil || s.Coordinator == nil || s.Registry == nil || frozen.Plan.Validate() != nil || frozen.Scope != source.Scope || q.PlanHash != frozen.PlanHash || planHash != frozen.PlanHash || !jsonEqual(mustPolicyJSON(q.Source), mustPolicyJSON(frozen.Request.Source)) || source.SourceHash != frozen.Source.SourceHash || source.InputHash != frozen.Plan.InputHash {
		return out, domain.ErrImageVideoConflict
	}
	if e := visualFrozenBindings(source, frozen.Request, frozen.Plan, frozen.Backends); e != nil {
		return out, e
	}
	owner, e := performanceScopeHash(sub.TenantID, sub.PrincipalID, sub.Region)
	if e != nil || owner != frozen.Plan.OwnerScopeHash || sub.TenantID != source.Scope.TenantID || sub.PrincipalID != source.Scope.PrincipalID || sub.Region != source.Scope.Region {
		return out, domain.ErrImageVideoConflict
	}
	now := s.Coordinator.config.Now().UTC()
	if !now.Before(frozen.Plan.ValidUntil) || !now.Before(frozen.Plan.DeadlineAt) || !now.Before(source.ValidUntil) || !now.Before(sub.ExpiresAt) {
		return out, domain.ErrImageVideoConflict
	}
	var accepted commerce.PerformanceQuoteAcceptance
	if json.Unmarshal(q.Acceptance, &accepted) != nil || accepted.Kind != "performance_quote" || accepted.QuoteID != frozen.Plan.QuoteID {
		return out, domain.ErrImageVideoInvalid
	}
	actor := visualOperationActor(sub, source)
	quote, e := s.Operations.ReadQuoteForAcceptance(ctx, actor, accepted.QuoteID)
	if e != nil {
		return out, e
	}
	expected, e := visualQuoteRequest(sub, source, frozen.Request)
	if e != nil || !jsonEqual(mustPolicyJSON(expected), mustPolicyJSON(quote.Command.Request)) || !jsonEqual(frozen.QuoteJSON, mustPolicyJSON(quote.Result)) {
		return out, domain.ErrImageVideoConflict
	}
	expiry, e := time.Parse(time.RFC3339Nano, quote.Result.Quote.Metadata.ExpiresAt)
	termsHash, hashErr := imageVideoObjectHash(quote.Result.Quote.Terms)
	if hashErr != nil {
		return out, hashErr
	}
	if e != nil || !now.Before(expiry) || expiry.After(frozen.Plan.ValidUntil) || expiry.After(frozen.Plan.DeadlineAt) || quote.Result.Quote.Terms.SchemaVersion != "2" || termsHash != quote.Result.Quote.Metadata.ContentHash {
		return out, domain.ErrImageVideoConflict
	}
	task := quote.Result.Quote.Terms.Task
	taskHash, hashErr := imageVideoObjectHash(task)
	if hashErr != nil {
		return out, hashErr
	}
	if quote.Result.Quote.Metadata.ContentHash != frozen.Plan.QuoteContentHash || quote.Result.Quote.Metadata.ETag != accepted.QuoteTag || quote.Result.Quote.Terms.Price.PriceVersion != accepted.PriceVersion || quote.Result.Quote.Terms.Price.ChargeUnits.String() != frozen.Plan.UserChargeUnits || taskHash != accepted.TaskHash || task.InputHash != frozen.Plan.InputHash || task.InputCanonicalBytes != source.InputCanonicalBytes || task.Selection.Capability != frozen.Plan.Capability || !jsonEqual(task.Parameters, mustPolicyJSON(frozen.Request.Parameters)) {
		return out, domain.ErrImageVideoConflict
	}
	frozenProcurement, e := capabilityQuoteProcurement(frozen.Plan)
	if e != nil || !jsonEqual(mustPolicyJSON(quote.Result.Quote.Terms.Procurement), mustPolicyJSON(frozenProcurement)) {
		return out, domain.ErrImageVideoConflict
	}
	approved, _, e := s.current(ctx, sub, source, quote.Command.Request)
	if e != nil {
		return out, e
	}
	for i, m := range frozen.Plan.Models {
		actual, e := s.Registry.ReadImageVideoBackend(ctx, source.Scope, domain.PerformanceModelV1{Key: m.LogicalModelKey, ProviderProfileKey: m.ProviderProfileKey, ProviderModelKey: m.ProviderModelKey}, frozen.Plan.Capability)
		if e != nil {
			return out, e
		}
		if !jsonEqual(mustPolicyJSON(actual), mustPolicyJSON(frozen.Backends[i])) {
			return out, domain.ErrImageVideoConflict
		}
	}
	approved.Procurement = frozenProcurement
	if approved.SourcePolicy.ContentHash != frozen.Plan.PolicyHash || approved.AuthorityEvidenceHash != frozen.Backends[0].AuthorityIdentityHash {
		return out, domain.ErrImageVideoConflict
	}
	return ImageVideoFinancialReview{Quote: quote, Approved: approved, Actor: actor, Acceptance: accepted}, nil
}

func (s *ImageVideoExistingFunding) Admit(ctx context.Context, sub identity.Subject, source domain.ImageVideoSource, q domain.ImageVideoCreateRequest, key, operation, reservation string, frozen domain.ImageVideoFrozenQuote, review ImageVideoFinancialReview) (ImageVideoFinancialAdmission, error) {
	var out ImageVideoFinancialAdmission
	if s == nil || s.Source == nil || s.Operations == nil || s.Coordinator == nil || len(frozen.Backends) != len(frozen.Plan.Models) || len(frozen.Backends) == 0 {
		return out, domain.ErrImageVideoUnavailable
	}
	sourceID, e := newPublicID("gensource")
	if e != nil {
		return out, e
	}
	var input commerce.PerformanceContentWitness
	if visualRole(source) == "AUTHOR" {
		source, input, e = s.Source.CaptureAuthorInput(ctx, sub, q.Source, q.Input, operation, sourceID)
	} else {
		if len(q.Input) != 0 {
			return out, domain.ErrImageVideoInvalid
		}
		source, input, e = s.Source.CaptureWorldInput(ctx, sub, source, operation, sourceID)
	}
	if e != nil {
		return out, e
	}
	if source.InputHash != frozen.Plan.InputHash || source.InputCanonicalBytes != review.Quote.Result.Quote.Terms.Task.InputCanonicalBytes {
		return out, domain.ErrImageVideoConflict
	}
	command, e := s.Operations.DecodeAccept(mustPolicyJSON(map[string]any{"ownerScopeHash": frozen.Plan.OwnerScopeHash, "acceptance": review.Acceptance, "input": json.RawMessage(source.CanonicalInputJSON)}), key)
	if e != nil {
		return out, e
	}
	assignment, e := newPublicID("assignment")
	if e != nil {
		return out, e
	}
	commit, e := newPublicID("commit")
	if e != nil {
		return out, e
	}
	authority, e := s.Coordinator.authority(ctx, source.Scope, false)
	if e != nil {
		return out, e
	}
	backend := frozen.Backends[0]
	now := s.Coordinator.config.Now().UTC()
	deadline := mediaLeaseLimit(now, source.ValidUntil, frozen.Plan.DeadlineAt, frozen.Plan.ValidUntil, sub.ExpiresAt)
	if !now.Before(deadline) || authority.EvidenceHash != backend.AuthorityIdentityHash {
		return out, domain.ErrImageVideoUnavailable
	}
	control := commerce.PerformanceControlWitness{OperationID: operation, CommitKey: commit, ExecutionDeadlineAt: deadline.Format(time.RFC3339Nano), Status: "accepted", ControlVersion: 1, Fence: 1, AuthorityGeneration: authority.Generation, WriterID: backend.WriterID, WorkerID: backend.WorkerID, AssignmentID: assignment, AssignedServiceLogin: backend.AssignedServiceLogin, WriterEvidenceHash: authority.EvidenceHash}
	evidenceHash, e := imageVideoObjectHash(frozen.Backends)
	if e != nil {
		return out, e
	}
	approved := commerce.ApprovedPerformanceAdmission{OperationID: operation, ReservationID: reservation, QuotePrivateHash: review.Quote.PrivateHash, Source: review.Approved, Input: input, Readiness: commerce.PerformanceExecutionReadinessWitness{OwnerScopeHash: frozen.Plan.OwnerScopeHash, Capability: frozen.Plan.Capability, OfferKey: frozen.Request.OfferKey, ExecutionKind: "production", ConfigurationHash: backend.Model.ConfigurationHash, EvidenceHash: evidenceHash, ValidUntil: deadline.Format(time.RFC3339Nano)}, Control: control, AdmissionValidUntil: deadline.Format(time.RFC3339Nano)}
	accepted, e := s.Operations.Accept(ctx, review.Actor, command, approved)
	if e != nil {
		return out, e
	}
	return ImageVideoFinancialAdmission{Write: accepted, Source: source, Control: control, DeadlineAt: deadline}, nil
}

func visualFinancialWorker(t domain.ImageVideoTask) commerce.PerformanceTerminalActor {
	return commerce.PerformanceTerminalActor{TenantID: t.Scope.TenantID, PrincipalID: t.Scope.PrincipalID, Region: t.Scope.Region, OperationID: t.Receipt.OperationID, WorkerID: t.WorkerID, AssignmentID: t.AssignmentID, AssignedServiceLogin: t.AssignedServiceLogin, WriterID: t.WriterID, ControlVersion: t.ControlVersion, Fence: t.Fence, AuthorityGeneration: t.AuthorityGeneration, WriterEvidenceHash: t.WriterEvidenceHash}
}
func (s *ImageVideoExistingFunding) ReadWorkerCurrent(ctx context.Context, t domain.ImageVideoTask) error {
	if s == nil || s.Operations == nil {
		return domain.ErrImageVideoUnavailable
	}
	v, e := s.Operations.ReadWorkerCurrent(ctx, visualFinancialWorker(t), t.Receipt.OperationID)
	if e != nil {
		return e
	}
	if v.Admission.AdmissionHash != t.Receipt.AdmissionHash || v.Control.Fence != t.Fence || v.Control.AuthorityGeneration != t.AuthorityGeneration {
		return domain.ErrImageVideoConflict
	}
	return nil
}
func visualRole(source domain.ImageVideoSource) string {
	if source.Kind == "world_committed" {
		return "PLAYER"
	}
	if source.Kind == "author_creator" {
		return "AUTHOR"
	}
	return ""
}
func visualCharge(sub identity.Subject, source domain.ImageVideoSource, intent string) commerce.ChargeActor {
	purpose := "account_generation"
	if visualRole(source) == "PLAYER" {
		purpose = "world_derivative"
	}
	return commerce.ChargeActor{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region, InstanceID: source.Scope.InstanceID, BranchID: source.Scope.BranchID, RequiredRole: visualRole(source), SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, Intent: intent, PurposeKind: purpose}
}
func visualOperationActor(sub identity.Subject, source domain.ImageVideoSource) commerce.PerformanceOperationActor {
	return commerce.PerformanceOperationActor{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region, RequiredRole: visualRole(source), InstanceID: source.Scope.InstanceID, BranchID: source.Scope.BranchID, SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, SubjectExpiresAt: sub.ExpiresAt.UTC().Format(time.RFC3339Nano), Intent: "operation_create"}
}
func visualQuoteRequest(sub identity.Subject, source domain.ImageVideoSource, q domain.ImageVideoQuoteRequest) (commerce.PerformanceQuoteRequest, error) {
	owner, e := performanceScopeHash(sub.TenantID, sub.PrincipalID, sub.Region)
	if e != nil {
		return commerce.PerformanceQuoteRequest{}, e
	}
	var purpose []byte
	if visualRole(source) == "PLAYER" {
		var delivery struct{ Source json.RawMessage }
		if json.Unmarshal(source.WorldDelivery, &delivery) != nil || len(delivery.Source) < 2 || source.Selector.World == nil {
			return commerce.PerformanceQuoteRequest{}, domain.ErrImageVideoInvalid
		}
		selector := source.Selector.World
		purpose = mustPolicyJSON(map[string]any{"kind": "world_derivative", "branchId": source.Scope.BranchID, "sourceRunId": selector.SourceRunID, "source": delivery.Source, "approvedCueId": selector.DialogueCueID, "locale": source.Locale})
	} else {
		var creator ImageVideoCreatorSelector
		if json.Unmarshal(source.Selector.Creator, &creator) != nil {
			return commerce.PerformanceQuoteRequest{}, domain.ErrImageVideoInvalid
		}
		purpose = mustPolicyJSON(map[string]any{"kind": "account_generation", "editor": creator.Editor, "locale": creator.Locale})
	}
	return commerce.PerformanceQuoteRequest{OwnerScopeHash: owner, CatalogTag: q.CatalogTag, PreferenceTag: q.PreferenceTag, EntitlementRevision: q.EntitlementRevision, Task: commerce.PerformanceQuoteTask{Purpose: purpose, Selection: commerce.PerformanceOfferSelection{Capability: q.Capability, ModeKey: q.ModeKey, OfferKey: q.OfferKey}, Quantity: 1, InputHash: source.InputHash, InputCanonicalBytes: source.InputCanonicalBytes, Parameters: mustPolicyJSON(q.Parameters)}}, nil
}
func (s *ImageVideoExistingFunding) current(ctx context.Context, sub identity.Subject, source domain.ImageVideoSource, q commerce.PerformanceQuoteRequest) (commerce.ApprovedPerformanceQuote, domain.PerformancePolicyDefinitionV1, error) {
	var definition domain.PerformancePolicyDefinitionV1
	if s == nil || s.Customer == nil || s.Quotes == nil || s.Coordinator == nil {
		return commerce.ApprovedPerformanceQuote{}, definition, domain.ErrImageVideoUnavailable
	}
	owner := ownerScope(sub)
	if e := s.Customer.LockPublishedPolicyRead(ctx, owner); e != nil {
		return commerce.ApprovedPerformanceQuote{}, definition, e
	}
	funding, e := s.Quotes.ReadFundingInputs(ctx, visualCharge(sub, source, "quote_create"))
	if e != nil {
		return commerce.ApprovedPerformanceQuote{}, definition, e
	}
	catalog, policy, e := s.Customer.Current(ctx, owner)
	if e != nil {
		return commerce.ApprovedPerformanceQuote{}, definition, e
	}
	approved, e := approvedPerformanceRetailQuote(catalog, policy, funding, q)
	if e != nil {
		return approved, definition, e
	}
	if policy == nil || json.Unmarshal(policy.DefinitionJSON, &definition) != nil {
		return approved, definition, domain.ErrImageVideoUnavailable
	}
	authority, e := s.Coordinator.authority(ctx, source.Scope, false)
	if e != nil {
		return approved, definition, e
	}
	approved.AuthorityGeneration = authority.Generation
	approved.AuthorityEvidenceHash = authority.EvidenceHash
	approved.AllowDevelopmentFixtureBenefits = s.FixtureBenefits
	until := mediaLeaseLimit(s.Coordinator.config.Now(), source.ValidUntil, sub.ExpiresAt)
	if approved.AdmissionValidUntil == nil || until.Before(*approved.AdmissionValidUntil) {
		approved.AdmissionValidUntil = &until
	}
	return approved, definition, nil
}
func visualRoute(def domain.PerformancePolicyDefinitionV1, q commerce.PerformanceQuoteTask) (domain.PerformanceRouteV1, []domain.PerformanceModelV1, error) {
	var route domain.PerformanceRouteV1
	if _, e := domain.NewPerformancePolicy(def); e != nil {
		return route, nil, e
	}
	key := ""
	for _, offer := range def.Offers {
		if offer.Key == q.Selection.OfferKey && string(offer.Capability) == q.Selection.Capability && offer.Enabled && offer.UserSelectable {
			key = offer.RouteKey
		}
	}
	for _, r := range def.Routes {
		if r.Key == key && string(r.Capability) == q.Selection.Capability {
			route = r
		}
	}
	if route.Key == "" {
		return route, nil, domain.ErrImageVideoUnavailable
	}
	ordered := append([]string{route.PrimaryModelKey}, route.BackupModelKeys...)
	models := []domain.PerformanceModelV1{}
	for _, name := range ordered {
		found := false
		for _, m := range def.Models {
			if m.Key == name && string(m.Capability) == q.Selection.Capability && m.Enabled {
				models = append(models, m)
				found = true
				break
			}
		}
		if !found {
			return route, nil, domain.ErrImageVideoUnavailable
		}
	}
	return route, models, nil
}
func (s *ImageVideoExistingFunding) Quote(ctx context.Context, sub identity.Subject, source domain.ImageVideoSource, q domain.ImageVideoQuoteRequest, key string) (ImageVideoFinancialQuote, error) {
	var out ImageVideoFinancialQuote
	if s == nil || s.Registry == nil || s.Quotes == nil || s.Source == nil || s.Coordinator == nil || s.Validator == nil {
		return out, domain.ErrImageVideoUnavailable
	}
	request, e := visualQuoteRequest(sub, source, q)
	if e != nil {
		return out, e
	}
	operation := "performance_quote.create"
	if visualRole(source) == "AUTHOR" {
		operation = "authoring_performance_quote.create"
	}
	command, e := s.Quotes.DecodeCreate(mustPolicyJSON(request), key, operation)
	if e != nil {
		return out, e
	}
	originalQuery := commerce.PerformanceQuoteOriginalQuery{OperationType: command.OperationType, TargetID: command.TargetID, IdempotencyKey: command.IdempotencyKey, RequestFingerprint: command.RequestFingerprint, OwnerScopeHash: request.OwnerScopeHash}
	original, e := s.Quotes.InspectOriginal(ctx, visualCharge(sub, source, "quote_create"), originalQuery)
	if e != nil {
		return out, e
	}
	if original.Located {
		return s.originalVisualQuote(ctx, source, q, original)
	}
	approved, definition, e := s.current(ctx, sub, source, request)
	if e != nil {
		return out, e
	}
	route, models, e := visualRoute(definition, request.Task)
	if e != nil {
		return out, e
	}
	consent := q.Procurement
	if consent.MaxGenerationCalls < 1 || consent.MaxGenerationCalls > 5 || consent.MaxReadOnlyPollCalls > 32 || !consent.AllowBackup && (consent.MaxGenerationCalls != 1 || consent.AllowUncertainPrimaryBackup) {
		return out, domain.ErrImageVideoInvalid
	}
	if !consent.AllowBackup {
		models = models[:1]
	}
	if consent.AllowUncertainPrimaryBackup && len(models) < 2 {
		return out, domain.ErrImageVideoUnsupported
	}
	backends := []domain.ImageVideoBackend{}
	for _, model := range models {
		backend, e := s.Registry.ReadImageVideoBackend(ctx, source.Scope, model, q.Capability)
		if e != nil {
			return out, e
		}
		if backend.Model.LogicalModelKey != model.Key || backend.Model.ProviderProfileKey != model.ProviderProfileKey || backend.Model.ProviderModelKey != model.ProviderModelKey || backend.MaxInputBytes < source.InputCanonicalBytes || q.Parameters.Width > backend.MaxWidth || q.Parameters.Height > backend.MaxHeight || q.Parameters.DurationMs > backend.MaxDurationMs || q.Parameters.Kind == "video" && (q.Parameters.DurationMs*uint64(q.Parameters.FramesPerSecond)+999)/1000 > backend.MaxFrames {
			return out, domain.ErrImageVideoUnsupported
		}
		if len(backends) > 0 {
			first := backends[0]
			if backend.AssignedServiceLogin != first.AssignedServiceLogin || backend.WorkerID != first.WorkerID || backend.WriterID != first.WriterID || backend.AuthorityIdentityHash != first.AuthorityIdentityHash || backend.Model.SupplierCurrency != first.Model.SupplierCurrency || backend.Model.MinorExponent != first.Model.MinorExponent {
				return out, domain.ErrImageVideoUnsupported
			}
		}
		backends = append(backends, backend)
	}
	first := backends[0]
	if approved.AuthorityEvidenceHash != first.AuthorityIdentityHash {
		return out, domain.ErrImageVideoUnavailable
	}
	now := s.Coordinator.config.Now().UTC()
	deadline := now.Add(time.Duration(route.OperationDeadlineMs) * time.Millisecond)
	until := mediaLeaseLimit(now, source.ValidUntil, sub.ExpiresAt, deadline)
	if approved.AdmissionValidUntil != nil && approved.AdmissionValidUntil.Before(until) {
		until = *approved.AdmissionValidUntil
	}
	for _, backend := range backends {
		if backend.Model.ValidUntil.Before(until) {
			until = backend.Model.ValidUntil
		}
	}
	if approved.AdmissionValidUntil == nil || until.Before(*approved.AdmissionValidUntil) {
		approved.AdmissionValidUntil = &until
	}
	maxUpper := uint64(0)
	pollUpper := uint64(0)
	for _, b := range backends {
		if b.Model.UpperBoundMinor > maxUpper {
			maxUpper = b.Model.UpperBoundMinor
		}
		if b.ReadOnlyPollUpperBoundMinor > pollUpper {
			pollUpper = b.ReadOnlyPollUpperBoundMinor
		}
	}
	if consent.MaxReadOnlyPollCalls == 0 {
		pollUpper = 0
	}
	// The bounded extra supplier pool is explicit in the one confirmed plan.
	// It never changes the price, wallet charge or quantity of this quote.
	if maxUpper > 9007199254740991/uint64(consent.MaxGenerationCalls) {
		return out, domain.ErrCapabilityProcurementExhausted
	}
	upper := maxUpper * uint64(consent.MaxGenerationCalls)
	if consent.MaxReadOnlyPollCalls > 0 && pollUpper > (9007199254740991-upper)/uint64(consent.MaxReadOnlyPollCalls) {
		return out, domain.ErrCapabilityProcurementExhausted
	}
	upper += pollUpper * uint64(consent.MaxReadOnlyPollCalls)
	normal := consent.MaxGenerationCalls
	extra := uint32(0)
	unknown := maxUpper
	if consent.AllowUncertainPrimaryBackup {
		extra = 1
		if normal < 2 {
			return out, domain.ErrImageVideoInvalid
		}
		normal--
		if maxUpper > 9007199254740991/2 {
			return out, domain.ErrCapabilityProcurementExhausted
		}
		unknown = maxUpper * 2
	}
	if normal > 4 || extra > 1 || unknown > upper {
		return out, domain.ErrCapabilityProcurementExhausted
	}
	if pollUpper > 0 && uint64(consent.MaxReadOnlyPollCalls) > 0 {
		pollAllowance := pollUpper * uint64(consent.MaxReadOnlyPollCalls)
		if unknown > upper-pollAllowance {
			return out, domain.ErrCapabilityProcurementExhausted
		}
		unknown += pollAllowance
	}
	pool := domain.CapabilityProcurementPool{Currency: first.Model.SupplierCurrency, MinorExponent: first.Model.MinorExponent, UpperBoundMinor: upper, MaxUnknownLiabilityMinor: unknown, NormalCallLimit: normal, ExtraCallLimit: extra, ExplicitBackupConsent: consent.AllowBackup, NoAdditionalUserCharge: true, ReadOnlyPollCallLimit: consent.MaxReadOnlyPollCalls, ReadOnlyPollUpperBoundMinor: pollUpper}
	plan := domain.CapabilityProcurementPlan{SchemaVersion: "2", OwnerScopeHash: request.OwnerScopeHash, InputHash: source.InputHash, Capability: q.Capability, RequiredRole: visualRole(source), PolicyHash: approved.SourcePolicy.ContentHash, CircuitPolicy: route, Pool: pool, KnownFailureMaxAttempts: uint32(route.KnownFailureMaxAttempts), RetryBackoffMs: uint32(route.RetryBackoffMs), DeadlineAt: deadline, ValidUntil: until}
	for _, b := range backends {
		plan.Models = append(plan.Models, b.Model)
	}
	procurement, e := capabilityQuoteProcurement(plan)
	if e != nil {
		return out, e
	}
	if !now.Before(until) || s.Validator.Validate("#/$defs/PerformanceQuoteProcurementV2", mustPolicyJSON(procurement)) != nil {
		return out, domain.ErrImageVideoInvalid
	}
	approved.Procurement = procurement
	issued, e := s.Quotes.IssueQuote(ctx, visualCharge(sub, source, "quote_create"), command, approved)
	if e != nil {
		return out, e
	}
	if !jsonEqual(mustPolicyJSON(issued.Quote.Terms.Procurement), mustPolicyJSON(procurement)) {
		// A peer may have won the quote key while IssueQuote held its owner lock.
		original, e = s.Quotes.InspectOriginal(ctx, visualCharge(sub, source, "quote_create"), originalQuery)
		if e != nil {
			return out, e
		}
		if !original.Located {
			return out, domain.ErrImageVideoConflict
		}
		return s.originalVisualQuote(ctx, source, q, original)
	}
	plan.QuoteID = issued.Quote.Metadata.QuoteID
	plan.QuoteContentHash = issued.Quote.Metadata.ContentHash
	plan.UserChargeUnits = issued.Quote.Terms.Price.ChargeUnits.String()
	bound, e := visualPlanFromQuote(issued, approved)
	if e != nil || !jsonEqual(mustPolicyJSON(bound), mustPolicyJSON(plan)) || visualFrozenBindings(source, q, plan, backends) != nil {
		return out, domain.ErrImageVideoInvalid
	}
	return ImageVideoFinancialQuote{Result: issued, Request: request, Approved: approved, Plan: plan, Backends: backends}, nil
}

// The quote owns these terms before any quote ID/hash exists. The execution
// plan adds the genuine returned quote binding after IssueQuote, in the same UOW.
func capabilityQuoteProcurement(plan domain.CapabilityProcurementPlan) (*commerce.PerformanceQuoteProcurement, error) {
	raw := mustPolicyJSON(plan)
	var terms map[string]json.RawMessage
	if json.Unmarshal(raw, &terms) != nil {
		return nil, domain.ErrCapabilityProcurementInvalid
	}
	delete(terms, "quoteId")
	delete(terms, "quoteContentHash")
	delete(terms, "userChargeUnits")
	terms["kind"] = json.RawMessage("\"capability_execution\"")
	raw, e := json.Marshal(terms)
	if e != nil {
		return nil, e
	}
	return commerce.DecodePerformanceQuoteProcurement(raw)
}

type visualFrozenQuoteReader interface {
	ReadFrozenQuote(context.Context, domain.Scope, string) (domain.ImageVideoFrozenQuote, error)
}

// Reconstruction adds only the returned parent identity, hash and customer
// charge. It never reads a current route or replaces frozen dates with now.
func visualPlanFromQuote(write commerce.PerformanceQuoteWrite, approved commerce.ApprovedPerformanceQuote) (domain.CapabilityProcurementPlan, error) {
	var plan domain.CapabilityProcurementPlan
	q := write.Quote
	termsHash, e := imageVideoObjectHash(q.Terms)
	if e != nil {
		return plan, e
	}
	if q.Terms.SchemaVersion != "2" || approved.Procurement == nil || approved.Procurement.Capability == nil || !jsonEqual(mustPolicyJSON(approved.Procurement), mustPolicyJSON(q.Terms.Procurement)) || termsHash != q.Metadata.ContentHash {
		return plan, domain.ErrImageVideoConflict
	}
	var terms map[string]json.RawMessage
	if json.Unmarshal(mustPolicyJSON(approved.Procurement), &terms) != nil {
		return plan, domain.ErrImageVideoConflict
	}
	delete(terms, "kind")
	terms["quoteId"] = mustPolicyJSON(q.Metadata.QuoteID)
	terms["quoteContentHash"] = mustPolicyJSON(q.Metadata.ContentHash)
	terms["userChargeUnits"] = mustPolicyJSON(q.Terms.Price.ChargeUnits)
	if json.Unmarshal(mustPolicyJSON(terms), &plan) != nil || plan.Validate() != nil || plan.OwnerScopeHash != q.Terms.OwnerScopeHash || plan.InputHash != q.Terms.Task.InputHash || plan.Capability != q.Terms.Task.Selection.Capability || plan.PolicyHash != approved.SourcePolicy.ContentHash {
		return plan, domain.ErrImageVideoConflict
	}
	issued, e := time.Parse(time.RFC3339Nano, q.Metadata.IssuedAt)
	expires, other := time.Parse(time.RFC3339Nano, q.Metadata.ExpiresAt)
	if e != nil || other != nil || !issued.Before(expires) || expires.After(plan.ValidUntil) || expires.After(plan.DeadlineAt) {
		return plan, domain.ErrImageVideoConflict
	}
	for _, m := range plan.Models {
		if expires.After(m.ValidUntil) {
			return plan, domain.ErrImageVideoConflict
		}
	}
	return plan, nil
}

func (s *ImageVideoExistingFunding) originalVisualQuote(ctx context.Context, source domain.ImageVideoSource, request domain.ImageVideoQuoteRequest, original commerce.PerformanceQuoteOriginal) (ImageVideoFinancialQuote, error) {
	var out ImageVideoFinancialQuote
	if !original.Located {
		return out, domain.ErrImageVideoConflict
	}
	plan, e := visualPlanFromQuote(original.Record.Result, original.Record.Approval)
	if e != nil {
		return out, e
	}
	reader, ok := s.Registry.(visualFrozenQuoteReader)
	if !ok {
		return out, domain.ErrImageVideoUnavailable
	}
	planHash, e := imageVideoObjectHash(plan)
	if e != nil {
		return out, e
	}
	frozen, e := reader.ReadFrozenQuote(ctx, source.Scope, planHash)
	if e != nil {
		return out, e
	}
	if frozen.Scope != source.Scope || frozen.PlanHash != planHash || !jsonEqual(mustPolicyJSON(frozen.Plan), mustPolicyJSON(plan)) || !jsonEqual(mustPolicyJSON(frozen.Request), mustPolicyJSON(request)) || !jsonEqual(frozen.QuoteJSON, mustPolicyJSON(original.Record.Result)) || visualFrozenBindings(frozen.Source, frozen.Request, plan, frozen.Backends) != nil {
		return out, domain.ErrImageVideoConflict
	}
	return ImageVideoFinancialQuote{Frozen: &frozen, Result: original.Record.Result, Request: original.Record.Command.Request, Approved: original.Record.Approval, Plan: plan, Backends: frozen.Backends}, nil
}

// Consent and actual backend snapshots are checked independently of the parent
// hash. Equality here does not turn a quote or registry read into a send permit.
func visualFrozenBindings(source domain.ImageVideoSource, q domain.ImageVideoQuoteRequest, p domain.CapabilityProcurementPlan, backends []domain.ImageVideoBackend) error {
	bad := domain.ErrImageVideoConflict
	if q.SchemaVersion != "2" || domain.ValidateImageVideoSelector(q.Source, visualRole(source)) != nil || domain.ValidateImageVideoParameters(q.Parameters, q.Capability) != nil || p.Validate() != nil || p.RequiredRole != visualRole(source) || p.InputHash != source.InputHash || p.Capability != q.Capability || !jsonEqual(mustPolicyJSON(source.Selector), mustPolicyJSON(q.Source)) || len(backends) != len(p.Models) || len(backends) == 0 || p.ValidUntil.After(source.ValidUntil) || p.ValidUntil.After(p.DeadlineAt) {
		return bad
	}
	owner, e := performanceScopeHash(source.Scope.TenantID, source.Scope.PrincipalID, source.Scope.Region)
	if e != nil || owner != p.OwnerScopeHash || p.RequiredRole == "AUTHOR" && (q.InputHash != p.InputHash || q.InputCanonicalBytes != source.InputCanonicalBytes) {
		return bad
	}
	c := q.Procurement
	if c.MaxGenerationCalls < 1 || c.MaxGenerationCalls > 5 || c.MaxReadOnlyPollCalls > 32 || p.Pool.NormalCallLimit+p.Pool.ExtraCallLimit != c.MaxGenerationCalls || p.Pool.ReadOnlyPollCallLimit != c.MaxReadOnlyPollCalls || p.Pool.ExplicitBackupConsent != c.AllowBackup || (p.Pool.ExtraCallLimit == 1) != c.AllowUncertainPrimaryBackup || !c.AllowBackup && (len(backends) != 1 || c.MaxGenerationCalls != 1 || c.AllowUncertainPrimaryBackup) {
		return bad
	}
	var generation, poll uint64
	for i, b := range backends {
		m := p.Models[i]
		if !jsonEqual(mustPolicyJSON(b.Model), mustPolicyJSON(m)) || p.ValidUntil.After(m.ValidUntil) || b.MaxInputBytes < source.InputCanonicalBytes || q.Parameters.Width > b.MaxWidth || q.Parameters.Height > b.MaxHeight || q.Parameters.DurationMs > b.MaxDurationMs || q.Parameters.Kind == "video" && (q.Parameters.DurationMs*uint64(q.Parameters.FramesPerSecond)+999)/1000 > b.MaxFrames {
			return bad
		}
		if b.WorkerID != backends[0].WorkerID || b.WriterID != backends[0].WriterID || b.AssignedServiceLogin != backends[0].AssignedServiceLogin || b.AuthorityIdentityHash != backends[0].AuthorityIdentityHash {
			return bad
		}
		if m.UpperBoundMinor > generation {
			generation = m.UpperBoundMinor
		}
		if b.ReadOnlyPollUpperBoundMinor > poll {
			poll = b.ReadOnlyPollUpperBoundMinor
		}
	}
	if c.MaxReadOnlyPollCalls == 0 {
		poll = 0
	}
	const max = uint64(9007199254740991)
	if generation > max/uint64(c.MaxGenerationCalls) {
		return bad
	}
	total := generation * uint64(c.MaxGenerationCalls)
	if c.MaxReadOnlyPollCalls > 0 && poll > (max-total)/uint64(c.MaxReadOnlyPollCalls) {
		return bad
	}
	pollBudget := poll * uint64(c.MaxReadOnlyPollCalls)
	total += pollBudget
	unknownCalls := uint64(1) + uint64(p.Pool.ExtraCallLimit)
	if generation > (max-pollBudget)/unknownCalls {
		return bad
	}
	if p.Pool.UpperBoundMinor != total || p.Pool.MaxUnknownLiabilityMinor != generation*unknownCalls+pollBudget || p.Pool.ReadOnlyPollUpperBoundMinor != poll {
		return bad
	}
	return nil
}
