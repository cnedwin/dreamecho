package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
)

type PlayerTurnScope = domain.PlayerTurnScope
type PlayerTurnActor = domain.PlayerTurnActor
type PlayerTurnIdentity = domain.PlayerTurnIdentity
type PlayerTurnAcceptance = domain.PlayerTurnAcceptance
type PlayerTurnCommand = domain.PlayerTurnCommand
type PlayerTurnAdmission = domain.PlayerTurnAdmission

// NewPlayerTurnService does no I/O. Only an explicitly installed private World
// coordinator uses it; a quote or constructor is not dispatch readiness.
type PlayerTurnService struct {
	store     ports.PlayerTurnStore
	quotes    *PerformanceQuoteService
	validator CanonicalValidator
}

func NewPlayerTurnService(st ports.PlayerTurnStore, q *PerformanceQuoteService, v CanonicalValidator) *PlayerTurnService {
	return &PlayerTurnService{st, q, v}
}
func playerTurnDependencyAvailable(v any) bool {
	if v == nil {
		return false
	}
	value := reflect.ValueOf(v)
	switch value.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Chan, reflect.Func, reflect.Interface, reflect.Slice:
		return !value.IsNil()
	}
	return true
}
func (s *PlayerTurnService) ready() bool {
	return s != nil && playerTurnDependencyAvailable(s.store) && s.quotes != nil && s.quotes.ready() && playerTurnDependencyAvailable(s.validator) && playerTurnDependencyAvailable(s.quotes.validator)
}
func playerTurnCharge(a PlayerTurnActor) ChargeActor {
	return ChargeActor{TenantID: a.Scope.TenantID, PrincipalID: a.Scope.PrincipalID, Region: a.Scope.Region, InstanceID: a.Scope.InstanceID, BranchID: a.Scope.BranchID, RequiredRole: "PLAYER", SessionEpoch: a.SessionEpoch, AuthorizationVersion: a.AuthorizationVersion, Intent: "quote_create", PurposeKind: "world_turn"}
}
func playerTurnActor(a PlayerTurnActor) bool {
	_, e := domain.ParsePerformanceTimestamp(a.SubjectExpiresAt)
	return e == nil && validScope(Scope{TenantID: a.Scope.TenantID, PrincipalID: a.Scope.PrincipalID, Region: a.Scope.Region, InstanceID: a.Scope.InstanceID, BranchID: a.Scope.BranchID}) && a.AuthorizationVersion > 0 && a.AuthorizationVersion <= domain.MaxPerformanceAccountCounter && a.SessionEpoch <= domain.MaxPerformanceAccountCounter && domain.ValidatePerformanceChargeActor(playerTurnCharge(a)) == nil
}
func (s *PlayerTurnService) checkedQuote(a PlayerTurnActor, id string, r domain.PersistPerformanceQuote) (domain.PersistPerformanceQuote, error) {
	if !playerTurnActor(a) || !accountValidID(id, "perfquote") {
		return r, ErrPerformanceQuoteInvalid
	}
	q := PerformanceQuoteOriginalQuery{OperationType: "performance_quote.create", TargetID: "performance-quotes", OwnerScopeHash: r.Command.Request.OwnerScopeHash, IdempotencyKey: r.Command.IdempotencyKey, RequestFingerprint: r.Command.RequestFingerprint}
	original, e := s.quotes.validateQuoteOriginal(playerTurnCharge(a), q, PerformanceQuoteOriginal{Located: true, Record: r})
	if e != nil || !original.Located {
		return r, ErrPerformanceQuoteUnavailable
	}
	r = original.Record
	task := r.Result.Quote.Terms.Task
	if r.Result.Quote.Metadata.QuoteID != id || r.Command.OperationType != "performance_quote.create" || r.Actor.RequiredRole != "PLAYER" || r.Actor.InstanceID != a.Scope.InstanceID || r.Actor.BranchID != a.Scope.BranchID || task.Selection.Capability != "chat_text" || task.Selection.ModeKey == nil {
		return r, ErrPerformanceQuoteInvalid
	}
	return r, nil
}
func (s *PlayerTurnService) ReadQuote(ctx context.Context, a PlayerTurnActor, id string) (domain.PersistPerformanceQuote, error) {
	if !s.ready() {
		return domain.PersistPerformanceQuote{}, ErrPerformanceQuoteUnavailable
	}
	if !playerTurnActor(a) || !accountValidID(id, "perfquote") {
		return domain.PersistPerformanceQuote{}, ErrPerformanceQuoteInvalid
	}
	r, e := s.store.ReadPlayerTurnQuote(ctx, a, id)
	if e != nil {
		return r, e
	}
	return s.checkedQuote(a, id, r)
}
func playerTurnCommand(c PlayerTurnCommand) bool {
	return playerTurnActor(c.Actor) && accountValidID(c.Identity.TurnID, "turn") && accountValidID(c.Identity.RunID, "run") && accountValidID(c.Identity.OperationID, "operation") && accountValidID(c.Identity.CommitKey, "commit") && performanceQuoteHash(c.Identity.RequestFingerprint) && accountValidID(c.InputSourceID, "source") && performanceQuoteHash(c.InputHash) && c.InputCanonicalBytes > 0 && c.InputCanonicalBytes <= 262144 && c.AuthorityGeneration > 0 && c.AuthorityGeneration <= domain.MaxPerformanceAccountCounter && len(c.CanonicalRouteJSON) > 1 && len(c.CanonicalRouteJSON) <= 65536
}
func (s *PlayerTurnService) Inspect(ctx context.Context, a PlayerTurnActor, i PlayerTurnIdentity) (PlayerTurnAdmission, error) {
	if !s.ready() {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteUnavailable
	}
	if !playerTurnActor(a) || !accountValidID(i.TurnID, "turn") || !accountValidID(i.RunID, "run") || !performanceQuoteHash(i.RequestFingerprint) {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteInvalid
	}
	result, e := s.store.InspectPlayerTurnAdmission(ctx, a, i)
	if e != nil {
		return result, e
	}
	if result.Command.Actor.Scope != a.Scope || result.Command.Identity != i {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteConflict
	}
	result.Command.CanonicalRouteJSON = bytes.Clone(result.Command.CanonicalRouteJSON)
	result.CanonicalAllocationsJSON = bytes.Clone(result.CanonicalAllocationsJSON)
	return result, nil
}

// Reserve uses the existing pure quota decision over locked actual counters.
// It does not change a frozen free basis or paid quote to another purchase.
func (s *PlayerTurnService) Reserve(ctx context.Context, c PlayerTurnCommand, current ApprovedPerformanceQuote) (PlayerTurnAdmission, error) {
	if !s.ready() {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteUnavailable
	}
	if !playerTurnCommand(c) {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteInvalid
	}
	canonical, e := accountCanonicalRaw(c.CanonicalRouteJSON)
	if e != nil || !bytes.Equal(canonical, c.CanonicalRouteJSON) {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteInvalid
	}
	locked, e := s.store.LockPlayerTurnFunding(ctx, c.Actor, c.Acceptance.QuoteID)
	if e != nil {
		return PlayerTurnAdmission{}, e
	}
	quote, e := s.checkedQuote(c.Actor, c.Acceptance.QuoteID, locked.Quote)
	if e != nil {
		return PlayerTurnAdmission{}, e
	}
	terms := quote.Result.Quote.Terms
	if !locked.Now.Before(quote.ExpiresAt) || locked.Now.Before(quote.IssuedAt) || terms.Task.InputHash != c.InputHash || terms.Task.InputCanonicalBytes != c.InputCanonicalBytes || quote.Result.Quote.Metadata.ETag != c.Acceptance.QuoteTag || terms.Price.PriceVersion != c.Acceptance.PriceVersion {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteReviewRequired
	}
	task, e := accountCanonical(terms.Task)
	if e != nil || accountHashBytes(task) != c.Acceptance.TaskHash {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteInvalid
	}
	current, e = quoteApprovalCopy(current)
	if e != nil {
		return PlayerTurnAdmission{}, e
	}
	saved := quote.Approval
	if current.OwnerScopeHash != saved.OwnerScopeHash || current.SourcePolicy != saved.SourcePolicy || current.PolicyETag != saved.PolicyETag || current.CatalogTag != saved.CatalogTag || current.PreferenceTag != saved.PreferenceTag || current.PreferenceRevision != saved.PreferenceRevision || current.EntitlementRevision != saved.EntitlementRevision || !bytes.Equal(accountJSON(current.Selection), accountJSON(saved.Selection)) || current.RetailBaseUnits != saved.RetailBaseUnits {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteReviewRequired
	}
	if current.AdmissionValidUntil != nil && !locked.Now.Before(*current.AdmissionValidUntil) {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteReviewRequired
	}
	plan, e := domain.CompilePerformanceQuotaPlan(current.Selection, current.OfferQuotaPolicyKeys, current.CurrentQuotaPolicies, current.Funding.Rows.Periods, locked.Now, domain.PerformanceOriginPolicy{AllowDevelopmentFixtureBenefits: current.AllowDevelopmentFixtureBenefits})
	if e != nil {
		return PlayerTurnAdmission{}, e
	}
	decision, e := domain.EvaluatePerformanceQuoteQuota(plan, locked.Usage, current.RetailBaseUnits)
	if e != nil {
		return PlayerTurnAdmission{}, e
	}
	if !bytes.Equal(accountJSON(plan), accountJSON(quote.Plan)) || decision.ChargeKind != terms.Price.ChargeKind || decision.ChargeUnits != terms.Price.ChargeUnits {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteReviewRequired
	}
	// The JSON remains private and references only policy descriptors, no endpoint
	// or credential. SQL independently checks the complete actual policy frame.
	var route struct {
		SchemaVersion            string          `json:"schemaVersion"`
		SourcePolicy             json.RawMessage `json:"sourcePolicy"`
		Selection                json.RawMessage `json:"selection"`
		Route                    json.RawMessage `json:"route"`
		Model                    json.RawMessage `json:"model"`
		EffectiveMaxOutputTokens uint64          `json:"effectiveMaxOutputTokens"`
	}
	decoder := json.NewDecoder(bytes.NewReader(c.CanonicalRouteJSON))
	decoder.DisallowUnknownFields()
	expectedPolicy, e := accountCanonical(current.SourcePolicy)
	if e != nil {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteInvalid
	}
	expectedSelection, e := accountCanonical(current.Selection)
	if e != nil {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteInvalid
	}
	if decoder.Decode(&route) != nil || route.SchemaVersion != "1" || route.EffectiveMaxOutputTokens < 1 || route.EffectiveMaxOutputTokens > 32768 || !bytes.Equal(route.SourcePolicy, expectedPolicy) || !bytes.Equal(route.Selection, expectedSelection) || s.validator.Validate("#/$defs/PerformanceRouteV1", route.Route) != nil || s.validator.Validate("#/$defs/PerformanceModelV1", route.Model) != nil {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteInvalid
	}
	c.CanonicalRouteJSON = bytes.Clone(c.CanonicalRouteJSON)
	return s.store.AppendPlayerTurnAdmission(ctx, c, locked)
}
