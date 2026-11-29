package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func performanceAccountPublicError(err error) error {
	switch {
	case errors.Is(err, commerce.ErrPerformanceAccountInvalid), errors.Is(err, domain.ErrCustomerPerformanceInvalid):
		return PublicFailure{422, "DREAMECHO_PERFORMANCE_ACCOUNT_INVALID", false}
	case errors.Is(err, commerce.ErrPerformanceAccountConflict):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(err, commerce.ErrPerformanceAccountNotFound):
		return PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
	case errors.Is(err, commerce.ErrPerformancePreferenceConflict):
		return PublicFailure{412, "DREAMECHO_PERFORMANCE_PREFERENCE_ETAG_CONFLICT", false}
	case errors.Is(err, commerce.ErrPerformanceCatalogConflict):
		return PublicFailure{412, "DREAMECHO_PERFORMANCE_CATALOG_ETAG_CONFLICT", false}
	case errors.Is(err, commerce.ErrPerformanceEntitlementConflict):
		return PublicFailure{409, "DREAMECHO_ENTITLEMENT_REVISION_CONFLICT", false}
	case errors.Is(err, commerce.ErrPerformanceSelectionUnavailable), errors.Is(err, commerce.ErrPerformanceOriginUnavailable), errors.Is(err, domain.ErrCustomerPerformanceSelectionUnavailable):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_SELECTION_UNAVAILABLE", false}
	case errors.Is(err, commerce.ErrPerformanceAccountExhausted):
		return PublicFailure{409, "DREAMECHO_PERFORMANCE_ACCOUNT_REVISION_EXHAUSTED", false}
	case errors.Is(err, commerce.ErrPerformanceEntitlementCapacity):
		return PublicFailure{409, "DREAMECHO_ENTITLEMENT_CAPACITY_EXHAUSTED", false}
	case errors.Is(err, commerce.ErrPerformanceEntitlementRevoked):
		return PublicFailure{409, "DREAMECHO_ENTITLEMENT_ALREADY_REVOKED", false}
	default:
		return performancePublicError(err)
	}
}

func performanceAccountRole(operation string) string {
	switch operation {
	case "grantAccountEntitlement", "revokeAccountEntitlement", "readOriginalAccountEntitlementOperation", "getPerformanceAccountIssuerContext":
		return "OPERATOR"
	default:
		return "PLAYER"
	}
}

func performanceActor(r PublicRequest) commerce.PerformanceActor {
	return commerce.PerformanceActor{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, Region: r.Subject.Region, RequiredRole: performanceAccountRole(r.OperationID), SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion}
}

func (p *PublicCore) performanceAccountReady() bool {
	return p != nil && p.config.CustomerPerformance.ready() && p.config.PerformanceAccounts != nil && p.config.Identity != nil && p.config.UnitOfWork != nil && p.config.Validator != nil && p.config.Coordinator != nil && p.config.Coordinator.ready()
}

func (p *PublicCore) performanceAccountAdmission(ctx context.Context, r PublicRequest, lock bool) error {
	if err := p.config.Identity.AuthorizeInTransaction(ctx, r.Subject, performanceAccountRole(r.OperationID), time.Now()); err != nil {
		return err
	}
	return p.contentAuthority(ctx, r, lock)
}

func (p *PublicCore) performanceAccountRollbackError(ctx context.Context, r PublicRequest, original error) error {
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		return p.config.Identity.AuthorizeInTransaction(tx, r.Subject, performanceAccountRole(r.OperationID), time.Now())
	})
	if knowledge == Reconciling {
		return unavailable()
	}
	if err != nil {
		return publicError(err)
	}
	if knowledge != Committed {
		return unavailable()
	}
	return performanceAccountPublicError(original)
}

// A recovered command is the exact preflighted immutable representation, never
// a freshly calculated view of today's subscription/catalog/preference head.
func (p *PublicCore) performanceAccountOriginalResponse(name string, status int, original commerce.PerformanceAccountOriginal) (PublicResponse, error) {
	if !original.Located {
		return p.performanceResponse(200, name, map[string]any{"kind": "not_located"}, "")
	}
	raw := original.CanonicalResponseJSON
	if len(raw) == 0 || len(raw) > 65536 || p.config.Validator.Validate("#/$defs/"+name, raw) != nil || domain.PerformancePolicyRawHash(raw) != original.ResponseHash {
		return PublicResponse{}, unavailable()
	}
	return PublicResponse{Status: status, Body: append([]byte{}, raw...), Headers: map[string]string{"Cache-Control": "no-store"}}, nil
}

func customerResolutionInputs(catalog CustomerPerformanceCatalog, inputs commerce.PerformanceAccountInputs) domain.CustomerResolutionInput {
	prefs := domain.CustomerPreferenceDefinition{SchemaVersion: inputs.Preferences.Definition.SchemaVersion, OfferSelections: []domain.CustomerPreferredOffer{}}
	if inputs.Preferences.Definition.SelectedModeKey != nil {
		key := domain.ExperienceModeKey(*inputs.Preferences.Definition.SelectedModeKey)
		prefs.SelectedModeKey = &key
	}
	for _, s := range inputs.Preferences.Definition.OfferSelections {
		selection := domain.CustomerPreferredOffer{Capability: domain.PerformanceCapabilityKey(s.Capability), OfferKey: s.OfferKey}
		if s.ModeKey != nil {
			key := domain.ExperienceModeKey(*s.ModeKey)
			selection.ModeKey = &key
		}
		prefs.OfferSelections = append(prefs.OfferSelections, selection)
	}
	in := domain.CustomerResolutionInput{Catalog: catalog.Definition, Preferences: prefs, GrantedModeKeys: []domain.ExperienceModeKey{}, OriginUnavailableModeKeys: []domain.ExperienceModeKey{}}
	for _, mode := range inputs.GrantedModeKeys {
		in.GrantedModeKeys = append(in.GrantedModeKeys, domain.ExperienceModeKey(mode))
	}
	for _, mode := range inputs.OriginUnavailableModeKeys {
		in.OriginUnavailableModeKeys = append(in.OriginUnavailableModeKeys, domain.ExperienceModeKey(mode))
	}
	return in
}

func (p *PublicCore) customerPerformanceState(catalog CustomerPerformanceCatalog, inputs commerce.PerformanceAccountInputs) (PublicResponse, error) {
	resolution, err := domain.ResolveCustomerPerformance(customerResolutionInputs(catalog, inputs))
	if err != nil {
		return PublicResponse{}, err
	}
	var next *string
	if inputs.NextTransitionAt != nil {
		value := inputs.NextTransitionAt.UTC().Format(time.RFC3339Nano)
		next = &value
	}
	body := map[string]any{"schemaVersion": "1", "principalId": inputs.TargetPrincipalID, "ownerScopeHash": inputs.OwnerScopeHash, "evaluatedAt": stamp(inputs.EvaluatedAt), "nextTransitionAt": next, "entitlementRevision": inputs.EntitlementRevision, "catalog": catalog, "periods": inputs.Periods, "grantedModeKeys": inputs.GrantedModeKeys, "activeModeKeys": resolution.ActiveModeKeys, "preferences": inputs.Preferences, "modes": resolution.Modes, "offerResolutions": resolution.OfferResolutions}
	raw, err := canonical(mustPolicyJSON(body))
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	return p.performanceResponse(200, "CustomerPerformanceAccountStateV1", map[string]any{"body": body, "contentHash": domain.PerformancePolicyRawHash(raw)}, "")
}

func approvedPerformanceSubscription(source *domain.PerformancePolicySnapshot, key, ifMatch string) (commerce.ApprovedSubscriptionSnapshot, error) {
	empty := commerce.ApprovedSubscriptionSnapshot{}
	if source == nil {
		return empty, PublicFailure{409, "DREAMECHO_PERFORMANCE_CATALOG_NOT_CONFIGURED", false}
	}
	if source.Metadata.ETag != ifMatch {
		return empty, domain.ErrPerformancePolicyETagConflict
	}
	var definition domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(source.DefinitionJSON, &definition) != nil {
		return empty, unavailable()
	}
	var subscription *domain.SubscriptionOfferV1
	for i := range definition.Subscriptions {
		if definition.Subscriptions[i].Key == key && definition.Subscriptions[i].Enabled {
			subscription = &definition.Subscriptions[i]
			break
		}
	}
	if subscription == nil {
		return empty, PublicFailure{409, "DREAMECHO_PERFORMANCE_CATALOG_NOT_CONFIGURED", false}
	}
	ref := commerce.PerformancePolicyReference{PolicyID: source.Metadata.PolicyID, Revision: source.Metadata.Revision, ContentHash: source.Metadata.ContentHash}
	sub := commerce.PerformanceSubscriptionSnapshot{Key: subscription.Key, Label: commerce.PerformanceLabel{EN: subscription.Label.EN, ZH: subscription.Label.ZH}, Enabled: subscription.Enabled, GrantedModeKeys: []string{}, QuotaPolicyKeys: append([]string{}, subscription.QuotaPolicyKeys...), Price: commerce.PerformanceSubscriptionPrice{Currency: subscription.Price.Currency, MinorUnits: subscription.Price.MinorUnits, BillingInterval: subscription.Price.BillingInterval}}
	for _, m := range subscription.GrantedModeKeys {
		sub.GrantedModeKeys = append(sub.GrantedModeKeys, string(m))
	}
	benefits := commerce.PerformanceBenefitSnapshot{SchemaVersion: "1", SourcePolicy: ref, Subscription: sub, QuotaPolicies: []commerce.PerformanceQuotaSnapshot{}}
	for _, quotaKey := range subscription.QuotaPolicyKeys {
		found := false
		for _, q := range definition.QuotaPolicies {
			if q.Key != quotaKey {
				continue
			}
			quota := commerce.PerformanceQuotaSnapshot{Key: q.Key, Capability: string(q.Capability), Scope: q.Scope, OfferKey: q.OfferKey, DailyHardLimit: q.DailyHardLimit, MonthlyHardLimit: q.MonthlyHardLimit, DailyFreeLimit: q.DailyFreeLimit, MonthlyFreeLimit: q.MonthlyFreeLimit}
			if q.ModeKey != nil {
				mode := string(*q.ModeKey)
				quota.ModeKey = &mode
			}
			benefits.QuotaPolicies = append(benefits.QuotaPolicies, quota)
			found = true
			break
		}
		if !found {
			return empty, unavailable()
		}
	}
	raw, err := canonical(mustPolicyJSON(benefits))
	if err != nil || len(raw) > 32768 {
		return empty, unavailable()
	}
	return commerce.ApprovedSubscriptionSnapshot{SourcePolicy: ref, PolicyETag: source.Metadata.ETag, Benefits: benefits, CanonicalBenefitsJSON: raw, BenefitsHash: domain.PerformancePolicyRawHash(raw)}, nil
}

func (p *PublicCore) performanceAccount(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.performanceAccountReady() {
		return PublicResponse{}, unavailable()
	}
	service := p.config.PerformanceAccounts
	actor := performanceActor(r)
	var preferences commerce.ReplacePerformancePreferencesCommand
	var grant commerce.GrantAccountEntitlementCommand
	var revoke commerce.RevokeAccountEntitlementCommand
	var query commerce.PerformanceAccountOriginalQuery
	var err error
	operation := r.OperationID
	switch operation {
	case "replacePerformancePreferences":
		preferences, err = service.DecodePreferences(r.Body, r.IdempotencyKey, r.Parameters["If-Match"])
		query = commerce.PerformanceAccountOriginalQuery{OperationType: "performance_preferences.replace", TargetID: "performance-preferences", IdempotencyKey: r.IdempotencyKey, RequestFingerprint: preferences.RequestFingerprint, OwnerScopeHash: preferences.Request.OwnerScopeHash}
	case "grantAccountEntitlement":
		grant, err = service.DecodeGrant(r.Body, r.IdempotencyKey, r.Parameters["If-Match"])
		query = commerce.PerformanceAccountOriginalQuery{OperationType: "entitlement.grant", TargetID: "account-entitlement-grants", IdempotencyKey: r.IdempotencyKey, RequestFingerprint: grant.RequestFingerprint, IssuerScopeHash: grant.Request.IssuerScopeHash}
	case "revokeAccountEntitlement":
		revoke, err = service.DecodeRevoke(r.Body, r.Parameters["entitlementPeriodId"], r.IdempotencyKey)
		query = commerce.PerformanceAccountOriginalQuery{OperationType: "entitlement.revoke", TargetID: revoke.PeriodID, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: revoke.RequestFingerprint, IssuerScopeHash: revoke.Request.IssuerScopeHash}
	case "readOriginalPerformancePreferenceOperation":
		query, err = service.DecodePreferenceOriginal(r.Body)
	case "readOriginalAccountEntitlementOperation":
		query, err = service.DecodeEntitlementOriginal(r.Body)
	}
	if err != nil {
		return PublicResponse{}, performanceAccountPublicError(err)
	}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.performanceAccountAdmission(tx, r, true); e != nil {
			return e
		}
		if operation == "getPerformanceAccountIssuerContext" {
			hash, e := performanceScopeHash(actor.TenantID, actor.PrincipalID, actor.Region)
			if e != nil {
				return e
			}
			response, e = p.performanceResponse(200, "PerformanceAccountIssuerContextV1", map[string]any{"issuerScopeHash": hash}, "")
			if e != nil {
				return e
			}
			return p.performanceAccountAdmission(tx, r, false)
		}
		readOriginal := operation == "readOriginalPerformancePreferenceOperation" || operation == "readOriginalAccountEntitlementOperation"
		needsPolicy := operation == "getCustomerPerformanceCatalog" || operation == "getCustomerPerformanceAccountState" || operation == "replacePerformancePreferences" || operation == "grantAccountEntitlement"
		if needsPolicy {
			if e := p.config.CustomerPerformance.LockPublishedPolicyRead(tx, ownerScope(r.Subject)); e != nil {
				return e
			}
		}
		if !readOriginal && operation != "getCustomerPerformanceCatalog" {
			target := actor.PrincipalID
			mode := commerce.AccountWriteLock
			switch operation {
			case "getCustomerPerformanceAccountState":
				mode = commerce.AccountReadLock
			case "grantAccountEntitlement":
				target = grant.Request.TargetPrincipalID
			case "revokeAccountEntitlement":
				target = revoke.Request.TargetPrincipalID
			}
			if e := service.LockAccount(tx, actor, target, mode); e != nil {
				return e
			}
		}
		if e := p.performanceAccountAdmission(tx, r, false); e != nil {
			return e
		}
		if query.OperationType != "" {
			original, e := service.InspectOriginal(tx, actor, query)
			if e != nil {
				return e
			}
			if original.Located || readOriginal {
				name := "AccountEntitlementOriginalReadResultV1"
				status := 200
				if actor.RequiredRole == "PLAYER" {
					name = "PerformancePreferenceOriginalReadResultV1"
				}
				if operation == "grantAccountEntitlement" {
					status = 201
				}
				response, e = p.performanceAccountOriginalResponse(name, status, original)
				if e != nil {
					return e
				}
				if original.Located && !readOriginal {
					var envelope struct {
						Receipt struct {
							Metadata struct {
								ETag string `json:"etag"`
							} `json:"metadata"`
						} `json:"receipt"`
					}
					if json.Unmarshal(original.CanonicalResponseJSON, &envelope) != nil || p.config.Validator.Validate("#/$defs/EntityTag", mustPolicyJSON(envelope.Receipt.Metadata.ETag)) != nil {
						return unavailable()
					}
					response.Headers["ETag"] = envelope.Receipt.Metadata.ETag
				}
				return p.performanceAccountAdmission(tx, r, false)
			}
		}
		var catalog CustomerPerformanceCatalog
		var source *domain.PerformancePolicySnapshot
		var e error
		if needsPolicy {
			catalog, source, e = p.config.CustomerPerformance.Current(tx, ownerScope(r.Subject))
			if e != nil {
				return e
			}
		}
		switch operation {
		case "getCustomerPerformanceCatalog":
			response, e = p.performanceResponse(200, "CustomerPerformanceCatalogV1", catalog, catalog.ETag)
		case "getCustomerPerformanceAccountState":
			var inputs commerce.PerformanceAccountInputs
			inputs, e = service.ReadOwnInputs(tx, actor)
			if e == nil {
				response, e = p.customerPerformanceState(catalog, inputs)
			}
		case "replacePerformancePreferences":
			var inputs commerce.PerformanceAccountInputs
			inputs, e = service.ReadOwnInputs(tx, actor)
			if e != nil {
				return e
			}
			if preferences.Request.OwnerScopeHash != inputs.OwnerScopeHash {
				return commerce.ErrPerformanceAccountConflict
			}
			if preferences.IfMatch != inputs.Preferences.Metadata.ETag {
				return commerce.ErrPerformancePreferenceConflict
			}
			if preferences.Request.CatalogTag != catalog.ETag {
				return commerce.ErrPerformanceCatalogConflict
			}
			if preferences.Request.EntitlementRevision != inputs.EntitlementRevision {
				return commerce.ErrPerformanceEntitlementConflict
			}
			inputs.Preferences.Definition = preferences.Request.Definition
			if e = domain.ValidateNewPerformancePreference(customerResolutionInputs(catalog, inputs)); e != nil {
				return e
			}
			catalogJSON, e := canonical(mustPolicyJSON(catalog.Definition))
			if e != nil {
				return e
			}
			admission := commerce.PreferenceAdmissionSnapshot{PublicCatalogTag: catalog.ETag, OwnerScopeHash: inputs.OwnerScopeHash, ExpectedEntitlementRevision: inputs.EntitlementRevision, AcceptedDefinition: preferences.Request.Definition, CanonicalCatalogJSON: catalogJSON}
			if source != nil {
				admission.SourcePolicy = &commerce.PerformancePolicyReference{PolicyID: source.Metadata.PolicyID, Revision: source.Metadata.Revision, ContentHash: source.Metadata.ContentHash}
			}
			var result commerce.PerformancePreferenceWrite
			result, e = service.ReplacePreferences(tx, actor, preferences, admission)
			if e == nil {
				response, e = p.performanceResponse(200, "PerformancePreferenceWriteResultV1", result, result.Receipt.Metadata.ETag)
			}
		case "grantAccountEntitlement":
			approved, e := approvedPerformanceSubscription(source, grant.Request.SubscriptionOfferKey, grant.IfMatch)
			if e != nil {
				return e
			}
			var result commerce.AccountEntitlementWrite
			result, e = service.Grant(tx, actor, grant, approved)
			if e == nil {
				response, e = p.performanceResponse(201, "AccountEntitlementWriteResultV1", result, result.Receipt.Metadata.ETag)
			}
			if e != nil {
				return e
			}
		case "revokeAccountEntitlement":
			var result commerce.AccountEntitlementWrite
			result, e = service.Revoke(tx, actor, revoke)
			if e == nil {
				response, e = p.performanceResponse(200, "AccountEntitlementWriteResultV1", result, result.Receipt.Metadata.ETag)
			}
		default:
			return unavailable()
		}
		if e != nil {
			return e
		}
		return p.performanceAccountAdmission(tx, r, false)
	})
	// Unknown knowledge is handled before any identity probe or error mapping.
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, p.performanceAccountRollbackError(ctx, r, err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
