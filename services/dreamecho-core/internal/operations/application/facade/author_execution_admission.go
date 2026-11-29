package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func (s *AuthorExecutionService) verifyWriterInTransaction(ctx context.Context, scope domain.Scope, lock bool) (domain.Authority, domain.AuthorityEvidence, string, time.Time, error) {
	var empty domain.Authority
	var proof domain.AuthorityEvidence
	if s == nil || s.config.Store == nil || s.config.Coordinator == nil || s.config.Coordinator.config.Store == nil || s.config.Coordinator.config.Authority == nil || !domain.ValidPerformancePolicyScope(scope) {
		return empty, proof, "", time.Time{}, domain.ErrAuthorExecutionUnavailable
	}
	a, e := s.config.Coordinator.config.Store.Authority(ctx, scope, lock)
	if e != nil {
		return empty, proof, "", time.Time{}, e
	}
	now, e := s.config.Store.ReadClock(ctx)
	if e != nil {
		return empty, proof, "", time.Time{}, e
	}
	if now.IsZero() || !a.Ready || !a.OldWriterFenced || a.Attachment.InRecovery || a.Generation == 0 || !a.ProofExpiresAt.After(now) {
		return empty, proof, "", time.Time{}, domain.ErrAuthority
	}
	proof, e = s.config.Coordinator.config.Authority.Verify(ctx, scope, a)
	if e != nil {
		return empty, proof, "", time.Time{}, e
	}
	// This increment supports the development attached-primary witness only.
	// The writer identity is the verified attachment proof, not a self assertion.
	if proof.Generation != a.Generation || !proof.HistoryVerified || !authorContextHash.MatchString(proof.EvidenceHash) || a.ProofHash != proof.EvidenceHash || a.HistoryScopeHash != proof.EvidenceHash || a.DispatchBudgetScopeHash != proof.EvidenceHash {
		return empty, proof, "", time.Time{}, domain.ErrAuthority
	}
	return a, proof, proof.EvidenceHash, now.UTC(), nil
}

func authorExecutionInfraReason(v domain.AuthorExecutionInfrastructure) string {
	for _, item := range []struct {
		ok     bool
		reason string
	}{{v.ContentGovernance, "content_governance_unavailable"}, {v.OperationControl, "operation_control_unavailable"}, {v.NegativeRecovery, "negative_recovery_unavailable"}, {v.QuotaBackend, "quota_backend_unavailable"}, {v.Funding, "funding_unavailable"}, {v.Execution, "execution_not_configured"}} {
		if !item.ok {
			return item.reason
		}
	}
	return ""
}
func authorExecutionFixtureOffer(def domain.PerformancePolicyDefinitionV1, capability, key string) bool {
	models := map[string]domain.PerformanceModelV1{}
	for _, model := range def.Models {
		models[model.Key] = model
	}
	routes := map[string]domain.PerformanceRouteV1{}
	for _, route := range def.Routes {
		routes[route.Key] = route
	}
	for _, offer := range def.Offers {
		if offer.Key != key || string(offer.Capability) != capability || !offer.Enabled || !offer.UserSelectable {
			continue
		}
		route, ok := routes[offer.RouteKey]
		if !ok || route.Capability != offer.Capability {
			return false
		}
		for _, key := range append([]string{route.PrimaryModelKey}, route.BackupModelKeys...) {
			model, ok := models[key]
			if !ok || !model.Enabled || model.Capability != offer.Capability || model.ProviderProfileKey != "dreamecho_local_synthetic" || model.ProviderModelKey != "dreamecho_local_author_echo_v1" || model.ProviderCostUpperBound != "0" || model.ProviderCostCurrency != "USD" {
				return false
			}
		}
		return true
	}
	return false
}

// Readiness is a single authorized metadata inspection, with no dummy input,
// handler execution, reservation, provider probe or business write.
func (s *AuthorExecutionService) ReadinessInTransaction(ctx context.Context, r AuthorExecutionReadinessRequest) (AuthorExecutionReadiness, error) {
	out := AuthorExecutionReadiness{Offers: []AuthorExecutionOfferReadiness{}}
	if s == nil || s.config.Handler == nil || r.Scope.Region != s.config.Region || r.SourcePolicy.Validate() != nil {
		return out, domain.ErrAuthorExecutionUnavailable
	}
	var definition domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(r.SourcePolicy.DefinitionJSON, &definition) != nil {
		return out, domain.ErrAuthorExecutionInvalid
	}
	if _, e := domain.NewPerformancePolicy(definition); e != nil {
		return out, domain.ErrAuthorExecutionInvalid
	}
	a, proof, identity, now, e := s.verifyWriterInTransaction(ctx, r.Scope, true)
	if e != nil {
		return out, e
	}
	out.Authority, out.AuthorityEvidence, out.AuthorityIdentityHash, out.ClockAt = a, proof, identity, now
	out.ValidUntil = now.Add(30 * time.Second)
	if a.ProofExpiresAt.Before(out.ValidUntil) {
		out.ValidUntil = a.ProofExpiresAt
	}
	infra, e := s.config.Store.ReadInfrastructure(ctx, r.Scope)
	if e != nil {
		return out, e
	}
	out.Infrastructure = infra
	globalReason := authorExecutionInfraReason(infra)
	service, e := s.config.Store.ReadService(ctx, s.config.ServiceKey, r.Scope.Region, 0)
	if e != nil && !errors.Is(e, domain.ErrAuthorExecutionUnavailable) {
		return out, e
	}
	if e == nil {
		out.Service = domain.CloneAuthorExecutionService(service)
	}
	desc := s.config.Handler.Describe()
	configured := e == nil && domain.ValidateAuthorExecutionService(service) == nil && service.ExecutionKind == s.executionKind() && service.Active && service.IsCurrent && service.Region == r.Scope.Region && service.AuthorityIdentityHash == identity && service.HandlerKey == desc.HandlerKey && service.HandlerVersion == desc.HandlerVersion && service.RecipeVersion == desc.RecipeVersion
	if configured {
		canonicalConfig, hash, configErr := AuthorExecutionConfiguration(r.SourcePolicy, desc, service.Capabilities, service.OfferKeys)
		configured = configErr == nil && hash == service.ConfigurationHash && bytes.Equal(canonicalConfig, service.CanonicalConfigurationJSON)
	}
	if globalReason == "" && !configured {
		globalReason = "execution_not_configured"
	}
	out.Reason = globalReason
	for _, offer := range definition.Offers {
		capability := string(offer.Capability)
		if !offer.Enabled || !offer.UserSelectable || (capability != "ugc_text" && capability != "ugc_tags") {
			continue
		}
		item := AuthorExecutionOfferReadiness{Capability: capability, OfferKey: offer.Key, Reason: globalReason}
		if item.Reason == "" && (!domain.AuthorExecutionServiceSupports(service, capability, offer.Key) || !s.installedOffer(ctx, r.Scope, definition, capability, offer.Key)) {
			item.Reason = "execution_not_configured"
		}
		item.Available = item.Reason == ""
		out.Available = out.Available || item.Available
		out.Offers = append(out.Offers, item)
	}
	return out, nil
}

func authorExecutionContextRecipe(v AuthorSyntheticContext, offerKey, handlerVersion string) ([]byte, error) {
	return canonical(mustPolicyJSON(map[string]any{"schemaVersion": "1", "capability": v.Capability, "offerKey": offerKey, "locale": v.Locale, "parameters": json.RawMessage(v.CanonicalParametersJSON), "projectionKind": v.EditorBaseline.ProjectionKind, "recipeKey": v.RecipeKey, "recipeVersion": v.RecipeVersion, "handlerVersion": handlerVersion, "configurationHash": v.ConfigurationHash}))
}
func (s *AuthorExecutionService) PreflightInTransaction(ctx context.Context, r AuthorExecutionPreflightRequest) (AuthorExecutionPreflight, error) {
	empty := AuthorExecutionPreflight{}
	ready, e := s.ReadinessInTransaction(ctx, AuthorExecutionReadinessRequest{Scope: r.Scope, SourcePolicy: r.SourcePolicy})
	if e != nil {
		return empty, e
	}
	available := false
	for _, offer := range ready.Offers {
		if offer.Capability == r.Capability && offer.OfferKey == r.OfferKey && offer.Available {
			available = true
			break
		}
	}
	if !available {
		return empty, domain.ErrAuthorExecutionUnavailable
	}
	desc := s.config.Handler.Describe()
	pure, raw, contextHash, e := compileAuthorContext(s.config.Validator, r, desc, ready.Service.ConfigurationHash)
	if e != nil {
		return empty, e
	}
	if !authorExecutionParametersSupported(ready.Service.CanonicalConfigurationJSON, r.OfferKey, r.Capability, pure.CanonicalParametersJSON) {
		return empty, domain.ErrAuthorExecutionUnsupportedParameters
	}
	// Local fixtures can validate their deterministic output before a hold.
	// Production preflight only compiles the authorized projection: generation
	// requires the later committed, one-use dispatch authorization.
	if s.executionKind() == "synthetic_fixture" {
		result, err := s.config.Handler.Generate(cloneAuthorContext(pure))
		if err != nil || !authorShape(s.config.Validator, "PerformanceAuthorResultPayloadV1", result.CanonicalPayloadJSON, 1048576) {
			return empty, domain.ErrAuthorExecutionInvalid
		}
	}
	recipe, e := authorExecutionContextRecipe(pure, r.OfferKey, desc.HandlerVersion)
	if e != nil {
		return empty, e
	}
	return AuthorExecutionPreflight{Service: domain.CloneAuthorExecutionService(ready.Service), Readiness: ready, Context: pure, CanonicalContextJSON: append([]byte{}, raw...), ContextHash: contextHash, ContextCanonicalBytes: uint64(len(raw)), CanonicalContextRecipeJSON: recipe, CanonicalConfigurationJSON: append([]byte{}, ready.Service.CanonicalConfigurationJSON...), ConfigurationHash: ready.Service.ConfigurationHash, HandlerVersion: desc.HandlerVersion, RecipeVersion: desc.RecipeVersion, ClockAt: ready.ClockAt, ValidUntil: ready.ValidUntil, Authority: ready.Authority, AuthorityEvidence: ready.AuthorityEvidence, AuthorityIdentityHash: ready.AuthorityIdentityHash}, nil
}

func (s *AuthorExecutionService) RegisterAcceptedInTransaction(ctx context.Context, admission commerce.PerformanceAdmissionRecord, pre AuthorExecutionPreflight) (domain.AuthorExecutionTask, error) {
	empty := domain.AuthorExecutionTask{}
	if s == nil || s.config.Commerce == nil {
		return empty, domain.ErrAuthorExecutionUnavailable
	}
	a := admission.Actor
	scope := domain.Scope{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}
	_, proof, identity, now, e := s.verifyWriterInTransaction(ctx, scope, true)
	if e != nil {
		return empty, e
	}
	service, e := s.config.Store.ReadService(ctx, pre.Service.ServiceKey, scope.Region, pre.Service.Version)
	if e != nil {
		return empty, e
	}
	if !service.Active || !service.IsCurrent || domain.ValidateAuthorExecutionService(service) != nil || service.AuthorizationVersion != pre.Service.AuthorizationVersion || service.AuthorityIdentityHash != identity || identity != pre.AuthorityIdentityHash || proof.Generation != pre.AuthorityEvidence.Generation || !now.Before(pre.ValidUntil) || !bytes.Equal(service.CanonicalConfigurationJSON, pre.CanonicalConfigurationJSON) || service.ConfigurationHash != pre.ConfigurationHash {
		return empty, domain.ErrAuthorExecutionUnavailable
	}
	// Obtain the authoritative immutable original again; caller values cannot
	// substitute for an actually stored admission or accepted quote.
	r := admission.Write.Receipt
	original, e := s.config.Commerce.InspectAdmission(ctx, a, commerce.PerformanceAdmissionOriginalQuery{OperationType: r.OperationType, TargetID: admission.Write.Admission.Body.Binding.TargetID, OwnerScopeHash: r.OwnerScopeHash, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: r.RequestFingerprint})
	if e != nil {
		return empty, e
	}
	if !original.Located || original.Record == nil || original.Record.AdmissionHash != admission.AdmissionHash {
		return empty, domain.ErrAuthorExecutionConflict
	}
	admission = *original.Record
	body := admission.Write.Admission.Body
	control := admission.Approved.Control
	if control.WorkerID != service.WorkerID || control.WriterID != service.WriterID || control.AssignedServiceLogin != service.ExecutionLogin || control.AuthorityGeneration != proof.Generation || control.WriterEvidenceHash != proof.EvidenceHash || body.Binding.Task.Selection.Capability != pre.Context.Capability || body.Binding.Task.Selection.OfferKey == "" || body.Binding.Task.InputHash != domain.PerformancePolicyRawHash(pre.Context.CanonicalInputJSON) || body.Binding.Task.InputCanonicalBytes != uint64(len(pre.Context.CanonicalInputJSON)) || pre.ContextHash != domain.PerformancePolicyRawHash(pre.CanonicalContextJSON) || pre.ContextCanonicalBytes != uint64(len(pre.CanonicalContextJSON)) || domain.ValidateAuthorExecutionContextBytes(pre.ContextCanonicalBytes) != nil {
		return empty, domain.ErrAuthorExecutionConflict
	}
	contextRaw, e := canonical(mustPolicyJSON(pre.Context))
	if e != nil || !bytes.Equal(contextRaw, pre.CanonicalContextJSON) {
		return empty, domain.ErrAuthorExecutionConflict
	}
	expectedRecipe, e := authorExecutionContextRecipe(pre.Context, body.Binding.Task.Selection.OfferKey, service.HandlerVersion)
	if e != nil || !bytes.Equal(expectedRecipe, pre.CanonicalContextRecipeJSON) {
		return empty, domain.ErrAuthorExecutionConflict
	}
	deadline, e := time.Parse(time.RFC3339Nano, control.ExecutionDeadlineAt)
	if e != nil || !now.Before(deadline) {
		return empty, domain.ErrAuthorExecutionUnavailable
	}
	id, e := newPublicID("job")
	if e != nil {
		return empty, e
	}
	taskHash, e := canonicalHash(mustPolicyJSON(body.Binding.Task))
	if e != nil {
		return empty, e
	}
	task := domain.AuthorExecutionTask{AuthorExecutionLocator: domain.AuthorExecutionLocator{Scope: scope, TaskID: id, OperationID: body.OperationID}, AdmissionHash: admission.AdmissionHash, AdmissionRequestFingerprint: r.RequestFingerprint, TaskHash: taskHash, ContextHash: pre.ContextHash, ContextCanonicalBytes: pre.ContextCanonicalBytes, ServiceKey: service.ServiceKey, ServiceVersion: service.Version, CurrentServiceAuthorizationVersion: service.AuthorizationVersion, ServiceActive: service.Active, ConfigurationHash: service.ConfigurationHash, HandlerVersion: service.HandlerVersion, RecipeVersion: service.RecipeVersion, CanonicalContextRecipeJSON: append([]byte{}, pre.CanonicalContextRecipeJSON...), CanonicalConfigurationJSON: append([]byte{}, pre.CanonicalConfigurationJSON...), WorkerID: control.WorkerID, AssignmentID: control.AssignmentID, WriterID: control.WriterID, AssignedServiceLogin: control.AssignedServiceLogin, WriterEvidenceHash: control.WriterEvidenceHash, AuthorityGeneration: control.AuthorityGeneration, AuthorityIdentityHash: identity, State: "PENDING", TaskVersion: 1, AvailableAt: now, DeadlineAt: deadline.UTC(), ClockAt: now, ControlVersion: control.ControlVersion, Fence: control.Fence}
	stored, e := s.config.Store.AppendTask(ctx, domain.AuthorExecutionPendingTask{Task: task})
	if e != nil {
		return empty, e
	}
	if stored.TaskID != id || stored.OperationID != task.OperationID || stored.AdmissionHash != task.AdmissionHash || stored.ContextHash != task.ContextHash || stored.State != "PENDING" || stored.TaskVersion != 1 || stored.LeaseEpoch != 0 || stored.RunnerID != "" || stored.ClaimID != "" {
		return empty, domain.ErrAuthorExecutionConflict
	}
	return domain.CloneAuthorExecutionTask(stored), nil
}
func (s *AuthorExecutionService) LocateInTransaction(ctx context.Context, scope domain.Scope, operationID string) (domain.AuthorExecutionLocator, error) {
	if s == nil || s.config.Store == nil || !domain.ValidPerformancePolicyScope(scope) || !domain.ValidPerformancePolicyID(operationID, "perfop") {
		return domain.AuthorExecutionLocator{}, domain.ErrAuthorExecutionInvalid
	}
	actual, e := s.config.Store.LocateTask(ctx, scope, operationID)
	if e != nil {
		return domain.AuthorExecutionLocator{}, e
	}
	if actual.Scope != scope || actual.OperationID != operationID || domain.ValidateAuthorExecutionLocator(actual) != nil {
		return domain.AuthorExecutionLocator{}, domain.ErrAuthorExecutionConflict
	}
	return actual, nil
}
