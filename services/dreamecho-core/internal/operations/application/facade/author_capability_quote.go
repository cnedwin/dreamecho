package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"time"
)

type AuthorCapabilityRegistry interface {
	ReadAuthorCapabilityBackend(context.Context, Scope, domain.PerformanceModelV1, string) (domain.AuthorCapabilityBackend, error)
	ReadAuthorCapabilityInitialDeployment(context.Context, Scope, domain.CapabilityProcurementModel) (domain.AuthorRuntimeDeployment, error)
}
type AuthorCapabilityQuoteService struct {
	Enabled     bool
	UnitOfWork  ports.UnitOfWork
	Identity    *identity.Service
	Customer    *CustomerPerformanceService
	Quotes      *commerce.PerformanceQuoteService
	Coordinator *Service
	Registry    AuthorCapabilityRegistry
	Execution   *AuthorCapabilityService
}
type AuthorCapabilityQuoteRequest struct {
	SchemaVersion string                              `json:"schemaVersion"`
	Request       commerce.PerformanceQuoteRequest    `json:"request"`
	Procurement   domain.ImageVideoProcurementConsent `json:"procurement"`
}
type AuthorCapabilityQuoteResult struct {
	SchemaVersion   string                           `json:"schemaVersion"`
	Quote           commerce.PerformanceQuoteWrite   `json:"quote"`
	ProcurementPlan domain.CapabilityProcurementPlan `json:"procurementPlan"`
	PlanHash        string                           `json:"planHash"`
	ExpiresAt       time.Time                        `json:"expiresAt"`
}

// The frozen supplier pool is constructed before the parent's real quote is
// issued. The same caller transaction binds the returned identity and hash.
func (s *AuthorCapabilityQuoteService) Quote(ctx context.Context, sub identity.Subject, q AuthorCapabilityQuoteRequest, key string) (AuthorCapabilityQuoteResult, error) {
	var out AuthorCapabilityQuoteResult
	if s == nil || !s.Enabled || s.UnitOfWork == nil || s.Identity == nil || s.Customer == nil || s.Quotes == nil || s.Coordinator == nil || s.Registry == nil || s.Execution == nil || !s.Execution.config.Enabled || s.Execution.config.Execution == nil {
		return out, domain.ErrRoutingNotConfigured
	}
	consent := q.Procurement
	if q.SchemaVersion != "2" || (q.Request.Task.Selection.Capability != "ugc_text" && q.Request.Task.Selection.Capability != "ugc_tags") {
		return out, domain.ErrCapabilityProcurementInvalid
	}
	scope := ownerScope(sub)
	command, e := s.Quotes.DecodeCreate(mustPolicyJSON(q.Request), key, "authoring_performance_quote.create")
	if e != nil {
		return out, e
	}
	query := commerce.PerformanceQuoteOriginalQuery{OperationType: command.OperationType, TargetID: command.TargetID, IdempotencyKey: command.IdempotencyKey, RequestFingerprint: command.RequestFingerprint, OwnerScopeHash: command.Request.OwnerScopeHash}
	reader, ok := s.Execution.config.Store.(authorCapabilityQuoteReader)
	if !ok || !routingDependencyPresent(reader) {
		return out, domain.ErrRoutingNotConfigured
	}
	k, e := s.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		now := s.Coordinator.config.Now().UTC()
		until, e := s.Identity.AuthorizedUntilInTransaction(tx, sub, "AUTHOR", now)
		if e != nil {
			return e
		}
		authority, e := s.Coordinator.authority(tx, scope, false)
		if e != nil {
			return e
		}
		owner, e := performanceScopeHash(sub.TenantID, sub.PrincipalID, sub.Region)
		if e != nil || q.Request.OwnerScopeHash != owner {
			return domain.ErrCapabilityProcurementInvalid
		}
		actor := commerce.ChargeActor{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region, RequiredRole: "AUTHOR", SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, Intent: "quote_create", PurposeKind: "account_generation"}
		finish := func() error {
			if _, e := s.Coordinator.authority(tx, scope, false); e != nil {
				return e
			}
			_, e := s.Identity.AuthorizedUntilInTransaction(tx, sub, "AUTHOR", s.Coordinator.config.Now().UTC())
			return e
		}
		original, e := s.Quotes.InspectOriginal(tx, actor, query)
		if e != nil {
			return e
		}
		if original.Located {
			out, e = authorCapabilityOriginal(tx, reader, scope, q, original)
			if e != nil {
				return e
			}
			return finish()
		}
		if consent.MaxReadOnlyPollCalls != 0 || consent.MaxGenerationCalls < 1 || consent.MaxGenerationCalls > 5 || !consent.AllowBackup && (consent.MaxGenerationCalls != 1 || consent.AllowUncertainPrimaryBackup) {
			return domain.ErrCapabilityProcurementInvalid
		}
		if e = s.Customer.LockPublishedPolicyRead(tx, scope); e != nil {
			return e
		}
		funding, e := s.Quotes.ReadFundingInputs(tx, actor)
		if e != nil {
			return e
		}
		catalog, policy, e := s.Customer.Current(tx, scope)
		if e != nil || policy == nil {
			return domain.ErrRoutingNotConfigured
		}
		ready, e := s.Execution.config.Execution.ReadinessInTransaction(tx, AuthorExecutionReadinessRequest{Scope: scope, SourcePolicy: *policy})
		if e != nil || !ready.Available || ready.Service.ExecutionKind != "production" {
			return domain.ErrRoutingNotConfigured
		}
		available := false
		for _, offer := range ready.Offers {
			if offer.Capability == q.Request.Task.Selection.Capability && offer.OfferKey == q.Request.Task.Selection.OfferKey && offer.Available {
				available = true
			}
		}
		if !available {
			return domain.ErrRoutingNotConfigured
		}
		now = ready.ClockAt
		if ready.ValidUntil.Before(until) {
			until = ready.ValidUntil
		}
		approved, e := approvedPerformanceRetailQuote(catalog, policy, funding, q.Request)
		if e != nil {
			return e
		}
		approved.AuthorityGeneration = authority.Generation
		approved.AuthorityEvidenceHash = authority.EvidenceHash
		var definition domain.PerformancePolicyDefinitionV1
		if json.Unmarshal(policy.DefinitionJSON, &definition) != nil {
			return domain.ErrRoutingNotConfigured
		}
		route, models, e := visualRoute(definition, q.Request.Task)
		if e != nil {
			return e
		}
		if !consent.AllowBackup {
			models = models[:1]
		}
		if consent.AllowUncertainPrimaryBackup && len(models) < 2 {
			return domain.ErrCapabilityProcurementInvalid
		}
		backends := make([]domain.AuthorCapabilityBackend, 0, len(models))
		maxUpper := uint64(0)
		for _, model := range models {
			b, e := s.Registry.ReadAuthorCapabilityBackend(tx, scope, model, q.Request.Task.Selection.Capability)
			if e != nil {
				return e
			}
			if b.Model.LogicalModelKey != model.Key || b.Model.ProviderProfileKey != model.ProviderProfileKey || b.Model.ProviderModelKey != model.ProviderModelKey {
				return domain.ErrCapabilityProcurementInvalid
			}
			if len(backends) > 0 && (backends[0].Model.SupplierCurrency != b.Model.SupplierCurrency || backends[0].Model.MinorExponent != b.Model.MinorExponent) {
				return domain.ErrCapabilityProcurementInvalid
			}
			if b.Model.UpperBoundMinor > maxUpper {
				maxUpper = b.Model.UpperBoundMinor
			}
			if b.Model.ValidUntil.Before(until) {
				until = b.Model.ValidUntil
			}
			backends = append(backends, b)
		}
		if maxUpper < 1 || maxUpper > 9007199254740991/uint64(consent.MaxGenerationCalls) {
			return domain.ErrCapabilityProcurementExhausted
		}
		normal, extra, unknown := consent.MaxGenerationCalls, uint32(0), maxUpper
		if consent.AllowUncertainPrimaryBackup {
			if normal < 2 {
				return domain.ErrCapabilityProcurementInvalid
			}
			normal--
			extra = 1
			unknown = maxUpper * 2
		}
		if normal > 4 {
			return domain.ErrCapabilityProcurementInvalid
		}
		pool := domain.CapabilityProcurementPool{Currency: backends[0].Model.SupplierCurrency, MinorExponent: backends[0].Model.MinorExponent, UpperBoundMinor: maxUpper * uint64(consent.MaxGenerationCalls), MaxUnknownLiabilityMinor: unknown, NormalCallLimit: normal, ExtraCallLimit: extra, ExplicitBackupConsent: consent.AllowBackup, NoAdditionalUserCharge: true}
		plan := domain.CapabilityProcurementPlan{SchemaVersion: "2", OwnerScopeHash: owner, InputHash: q.Request.Task.InputHash, Capability: q.Request.Task.Selection.Capability, RequiredRole: "AUTHOR", PolicyHash: approved.SourcePolicy.ContentHash, CircuitPolicy: route, Pool: pool, KnownFailureMaxAttempts: uint32(route.KnownFailureMaxAttempts), RetryBackoffMs: uint32(route.RetryBackoffMs), DeadlineAt: now.Add(time.Duration(route.OperationDeadlineMs) * time.Millisecond), ValidUntil: until}
		for _, b := range backends {
			plan.Models = append(plan.Models, b.Model)
		}
		approved.Procurement, e = capabilityQuoteProcurement(plan)
		if e != nil {
			return e
		}
		if approved.AdmissionValidUntil == nil || until.Before(*approved.AdmissionValidUntil) {
			approved.AdmissionValidUntil = &until
		}
		issued, created, e := s.Quotes.IssueQuoteWithDisposition(tx, actor, command, approved)
		if e != nil {
			return e
		}
		if !created {
			original, e = s.Quotes.InspectOriginal(tx, actor, query)
			if e != nil {
				return e
			}
			out, e = authorCapabilityOriginal(tx, reader, scope, q, original)
			if e != nil {
				return e
			}
			return finish()
		}
		plan.QuoteID = issued.Quote.Metadata.QuoteID
		plan.QuoteContentHash = issued.Quote.Metadata.ContentHash
		plan.UserChargeUnits = issued.Quote.Terms.Price.ChargeUnits.String()
		if e = s.Execution.FreezeQuoteInTransaction(tx, scope, issued, plan, backends); e != nil {
			return e
		}
		planHash, e := authorCapabilityObjectHash(plan)
		if e != nil {
			return e
		}
		out = AuthorCapabilityQuoteResult{SchemaVersion: "2", Quote: issued, ProcurementPlan: plan, PlanHash: planHash, ExpiresAt: plan.ValidUntil}
		return finish()
	})
	if e = authorCapabilityQuoteOutcome(k, e); e != nil {
		return AuthorCapabilityQuoteResult{}, e
	}
	return out, nil
}
