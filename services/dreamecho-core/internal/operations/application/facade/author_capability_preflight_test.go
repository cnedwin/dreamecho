package facade

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
)

// Metadata-only registry: preflight must neither execute a handler nor write.
type preflightCapabilityRegistry struct{ backendReads, deploymentReads int }

func (r *preflightCapabilityRegistry) ReadAuthorCapabilityBackend(_ context.Context, _ Scope, model domain.PerformanceModelV1, _ string) (domain.AuthorCapabilityBackend, error) {
	r.backendReads++
	return domain.AuthorCapabilityBackend{Model: domain.CapabilityProcurementModel{LogicalModelKey: model.Key, ProviderProfileKey: model.ProviderProfileKey, ProviderModelKey: model.ProviderModelKey, UpperBoundMinor: 1}}, nil
}
func (r *preflightCapabilityRegistry) ReadAuthorCapabilityInitialDeployment(context.Context, Scope, domain.CapabilityProcurementModel) (domain.AuthorRuntimeDeployment, error) {
	r.deploymentReads++
	return domain.AuthorRuntimeDeployment{}, nil
}
func capabilityPreflightFixture(t *testing.T) (*AuthorExecutionService, *authorAdmissionPorts, *preflightCapabilityRegistry, AuthorExecutionPreflightRequest) {
	t.Helper()
	s, store, _, _, request := authorAdmissionFixture(t)
	registry := &preflightCapabilityRegistry{}
	s.config.Handler = &authorCapabilityProjection{registry: registry}
	desc := s.config.Handler.Describe()
	store.service.ExecutionKind = "production"
	store.service.HandlerKey, store.service.HandlerVersion, store.service.RecipeVersion = desc.HandlerKey, desc.HandlerVersion, desc.RecipeVersion
	var err error
	store.service.CanonicalConfigurationJSON, store.service.ConfigurationHash, err = AuthorExecutionConfiguration(request.SourcePolicy, desc, store.service.Capabilities, store.service.OfferKeys)
	if err != nil {
		t.Fatal(err)
	}
	return s, store, registry, request
}
func TestAuthorCapabilityProductionPreflightProjectsWithoutGenerationOrWrites(t *testing.T) {
	s, store, registry, request := capabilityPreflightFixture(t)
	pre, err := s.PreflightInTransaction(context.Background(), request)
	if err != nil {
		t.Fatal("production preflight", err)
	}
	if pre.ContextCanonicalBytes == 0 || pre.ContextHash != domain.PerformancePolicyRawHash(pre.CanonicalContextJSON) || store.appends != 0 || registry.backendReads == 0 || registry.deploymentReads == 0 {
		t.Fatal("missing read-only production context or registry inspection")
	}
}
func TestAuthorCapabilityProductionPreflightRejectsWrongRegistrationKind(t *testing.T) {
	s, store, _, request := capabilityPreflightFixture(t)
	store.service.ExecutionKind = "synthetic_fixture"
	if _, err := s.PreflightInTransaction(context.Background(), request); !errors.Is(err, domain.ErrAuthorExecutionUnavailable) || store.appends != 0 {
		t.Fatal("wrong registration kind accepted", err)
	}
}
func TestAuthorCapabilityProductionPreflightRejectsUnsupportedParameters(t *testing.T) {
	s, store, _, request := capabilityPreflightFixture(t)
	var definition domain.PerformancePolicyDefinitionV1
	if err := json.Unmarshal(request.SourcePolicy.DefinitionJSON, &definition); err != nil {
		t.Fatal(err)
	}
	for i := range definition.Models {
		if definition.Models[i].Capability == domain.PerformanceUGCText {
			definition.Models[i].MaxOutputTokens = 1
		}
	}
	request.SourcePolicy.DefinitionJSON, _ = canonical(mustPolicyJSON(definition))
	request.SourcePolicy.Metadata.ContentHash = domain.PerformancePolicyRawHash(request.SourcePolicy.DefinitionJSON)
	request.SourcePolicy.Metadata.ETag = domain.PerformancePolicyETag(request.SourcePolicy.Metadata)
	var err error
	store.service.CanonicalConfigurationJSON, store.service.ConfigurationHash, err = AuthorExecutionConfiguration(request.SourcePolicy, s.config.Handler.Describe(), store.service.Capabilities, store.service.OfferKeys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PreflightInTransaction(context.Background(), request); !errors.Is(err, domain.ErrAuthorExecutionUnsupportedParameters) || store.appends != 0 {
		t.Fatal("unsupported production parameters accepted", err)
	}
}
