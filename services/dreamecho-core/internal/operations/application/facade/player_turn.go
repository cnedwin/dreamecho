package facade

import (
	"bytes"
	"context"
	"encoding/json"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

// PlayerRetailTurnService is explicitly installed by composition. It only
// freezes the actual reviewed logical route and funding inputs for TxA; it is
// not a provider deployment, health probe or permission to dispatch a model.
type PlayerRetailTurnService struct {
	customer  *CustomerPerformanceService
	quotes    *commerce.PerformanceQuoteService
	funding   *commerce.PlayerTurnService
	validator CanonicalValidator
}

func NewPlayerRetailTurnService(customer *CustomerPerformanceService, quotes *commerce.PerformanceQuoteService, funding *commerce.PlayerTurnService, validator CanonicalValidator) *PlayerRetailTurnService {
	return &PlayerRetailTurnService{customer, quotes, funding, validator}
}

type playerRetailPrepared struct {
	owner    *PlayerRetailTurnService
	command  commerce.PlayerTurnCommand
	approval commerce.ApprovedPerformanceQuote
	units    commerce.CreditUnits
}

func playerRetailActor(v Scope, c AcceptCommand) commerce.PlayerTurnActor {
	return commerce.PlayerTurnActor{Scope: commerce.PlayerTurnScope(v), SessionEpoch: c.SessionEpoch, AuthorizationVersion: c.AuthorizationVersion, SubjectExpiresAt: c.SubjectExpiresAt}
}
func (s *PlayerRetailTurnService) prepare(ctx context.Context, v Scope, c AcceptCommand, p priceAcceptance, generation uint64) (*playerRetailPrepared, error) {
	if s == nil || !s.customer.ready() || s.quotes == nil || s.funding == nil || !routingDependencyPresent(s.validator) {
		return nil, commerce.ErrPerformanceQuoteUnavailable
	}
	actor := playerRetailActor(v, c)
	quote, e := s.funding.ReadQuote(ctx, actor, p.RetailQuoteID)
	if e != nil {
		return nil, e
	}
	actorPlanHash, e := actorPrivateTurnPlanHash(c)
	if e != nil {
		return nil, e
	}
	procurement := quote.Result.Quote.Terms.Procurement
	isActorCast := procurement != nil && procurement.ActorCast != nil && procurement.Capability == nil && procurement.ActorCast.Kind == "world_actor_cast"
	if isActorCast != (actorPlanHash != "") {
		return nil, commerce.ErrPerformanceQuoteReviewRequired
	}
	task := quote.Command.Request.Task
	policy, e := turnPrivateChoicePolicy(c)
	if e != nil {
		return nil, e
	}
	input := map[string]any{"schemaVersion": "1", "intent": json.RawMessage(c.IntentJSON), "locale": c.Locale}
	if policy != "" {
		input["privatePlaytestCompilerPolicy"] = policy
	}
	approvedPolicy, e := turnApprovedExperimentPolicy(c)
	if e != nil || policy != "" && approvedPolicy != "" {
		return nil, commerce.ErrPerformanceQuoteInvalid
	}
	if approvedPolicy != "" {
		input["approvedExperimentCompilerPolicy"] = approvedPolicy
	}
	raw, e := canonical(mustPolicyJSON(input))
	if e != nil || s.validator.Validate("#/$defs/PerformancePlayerTurnInputV1", bytes.Clone(raw)) != nil {
		return nil, commerce.ErrPerformanceQuoteInvalid
	}
	var purpose struct {
		Kind             string `json:"kind"`
		BranchID         string `json:"branchId"`
		ExpectedRevision uint64 `json:"expectedWorldRevision"`
		Locale           string `json:"locale"`
	}
	var parameters struct {
		Kind            string `json:"kind"`
		MaxOutputTokens uint64 `json:"maxOutputTokens"`
	}
	taskHash, taskErr := canonicalHash(mustPolicyJSON(task))
	if taskErr != nil || json.Unmarshal(task.Purpose, &purpose) != nil || json.Unmarshal(task.Parameters, &parameters) != nil || purpose.Kind != "world_turn" || purpose.BranchID != v.BranchID || purpose.ExpectedRevision != c.ExpectedRevision || purpose.Locale != c.Locale || task.Quantity != 1 || task.Selection.Capability != "chat_text" || task.Selection.ModeKey == nil || parameters.Kind != "text" || parameters.MaxOutputTokens < 1 || parameters.MaxOutputTokens > 32768 || task.InputHash != hash(raw) || task.InputCanonicalBytes != uint64(len(raw)) || quote.Result.Quote.Metadata.ETag != p.QuoteTag || quote.Result.Quote.Terms.Price.PriceVersion != p.PriceVersion || taskHash != p.TaskHash {
		return nil, commerce.ErrPerformanceQuoteReviewRequired
	}
	// Keep S1 -> actual account -> World ordering, as used by quote issuance.
	// No current_setting is cleared to borrow AUTHOR's account-generation lane.
	owner := Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region}
	if e = s.customer.LockPublishedPolicyRead(ctx, owner); e != nil {
		return nil, e
	}
	charge := commerce.ChargeActor{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID, RequiredRole: "PLAYER", SessionEpoch: c.SessionEpoch, AuthorizationVersion: c.AuthorizationVersion, Intent: "quote_create", PurposeKind: "world_turn"}
	funding, e := s.quotes.ReadFundingInputs(ctx, charge)
	if e != nil {
		return nil, e
	}
	catalog, source, e := s.customer.Current(ctx, owner)
	if e != nil {
		return nil, e
	}
	approval, e := approvedPerformanceRetailQuote(catalog, source, funding, quote.Command.Request)
	if e != nil {
		return nil, e
	}
	var definition domain.PerformancePolicyDefinitionV1
	if source == nil || json.Unmarshal(source.DefinitionJSON, &definition) != nil {
		return nil, commerce.ErrPerformanceQuoteUnavailable
	}
	if _, e = domain.NewPerformancePolicy(definition); e != nil {
		return nil, commerce.ErrPerformanceQuoteUnavailable
	}
	// This descriptor records the immutable logical primary. Runtime authority,
	// physical health, fallback and one-shot consume remain a later explicit lane.
	var selectedRoute *domain.PerformanceRouteV1
	var selectedModel *domain.PerformanceModelV1
	routeKey := ""
	for _, o := range definition.Offers {
		if o.Key == task.Selection.OfferKey {
			routeKey = o.RouteKey
			break
		}
	}
	for i := range definition.Routes {
		if definition.Routes[i].Key == routeKey {
			selectedRoute = &definition.Routes[i]
			break
		}
	}
	if selectedRoute == nil {
		return nil, commerce.ErrPerformanceQuoteUnavailable
	}
	for i := range definition.Models {
		if definition.Models[i].Key == selectedRoute.PrimaryModelKey {
			selectedModel = &definition.Models[i]
			break
		}
	}
	if selectedModel == nil || !selectedModel.Enabled || selectedModel.Capability != domain.PerformanceChatText || parameters.MaxOutputTokens > selectedModel.MaxOutputTokens {
		return nil, commerce.ErrPerformanceQuoteUnavailable
	}
	route, e := canonical(mustPolicyJSON(map[string]any{"schemaVersion": "1", "sourcePolicy": approval.SourcePolicy, "selection": task.Selection, "route": selectedRoute, "model": selectedModel, "effectiveMaxOutputTokens": parameters.MaxOutputTokens}))
	if e != nil {
		return nil, e
	}
	command := commerce.PlayerTurnCommand{Actor: actor, Identity: commerce.PlayerTurnIdentity{TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, OperationID: c.OperationID, CommitKey: c.Identity.CommitKey, RequestFingerprint: c.Identity.InputFingerprint}, Acceptance: commerce.PlayerTurnAcceptance{QuoteID: p.RetailQuoteID, QuoteTag: p.QuoteTag, PriceVersion: p.PriceVersion, TaskHash: p.TaskHash}, InputSourceID: c.InputSourceID, InputHash: hash(raw), InputCanonicalBytes: uint64(len(raw)), AuthorityGeneration: generation, CanonicalRouteJSON: route}
	if policy != "" {
		command.PrivateCompilerPolicy = &policy
	}
	if approvedPolicy != "" {
		command.ApprovedExperimentCompilerPolicy = &approvedPolicy
	}
	return &playerRetailPrepared{s, command, approval, quote.Result.Quote.Terms.Price.ChargeUnits}, nil
}
func (s *PlayerRetailTurnService) reserve(ctx context.Context, p *playerRetailPrepared, v Scope, c AcceptCommand) (commerce.PlayerTurnAdmission, error) {
	if p == nil || p.owner != s || p.command.Actor.Scope != commerce.PlayerTurnScope(v) || p.command.Identity.RequestFingerprint != c.Identity.InputFingerprint || p.command.Identity.TurnID != c.Identity.TurnID || p.command.Identity.RunID != c.Identity.RunID {
		return commerce.PlayerTurnAdmission{}, commerce.ErrPerformanceQuoteInvalid
	}
	result, e := s.funding.Reserve(ctx, p.command, p.approval)
	if e == nil && (result.ChargeUnits != p.units || !bytes.Equal(result.Command.CanonicalRouteJSON, p.command.CanonicalRouteJSON)) {
		return commerce.PlayerTurnAdmission{}, ErrInconsistent
	}
	return result, e
}
