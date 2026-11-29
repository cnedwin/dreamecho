package facade

import (
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"sync/atomic"
	"time"
)

type AuthorExecutionValidator interface{ Validate(string, []byte) error }
type AuthorExecutionServiceConfig struct {
	Coordinator                  *Service
	BaseUnitOfWork               ports.UnitOfWork
	Store                        ports.AuthorExecutionStore
	Discovery                    ports.AuthorExecutionDiscovery
	Commerce                     *commerce.PerformanceOperationService
	Content                      *content.GenerationSourceService
	EditorProjection             *content.AuthorEditorProjectionService
	Validator                    AuthorExecutionValidator
	Handler                      AuthorSyntheticHandler
	ServiceKey, Region, RunnerID string
	LeaseDuration                time.Duration
}
type AuthorDirectReference struct {
	Source               commerce.PerformanceGenerationSourceReference
	Kind                 string
	CanonicalPayloadJSON []byte
}
type AuthorEditorBaseline struct {
	Source              content.GenerationDependencyReference
	ProjectionKind      string
	CanonicalFieldsJSON []byte
}

// The handler receives complete pure data only. No task, claim, credential,
// writer, lease, service capability, UOW or database context enters this value.
type AuthorSyntheticContext struct {
	SchemaVersion           string
	Capability              string
	RecipeKey               string
	RecipeVersion           string
	ConfigurationHash       string
	CanonicalInputJSON      []byte
	DirectReferences        []AuthorDirectReference
	EditorBaseline          AuthorEditorBaseline
	Locale                  string
	CanonicalParametersJSON []byte
}
type AuthorSyntheticHandlerDescription struct {
	HandlerKey     string
	HandlerVersion string
	RecipeVersion  string
	Capabilities   []string
}
type AuthorSyntheticResult struct{ CanonicalPayloadJSON []byte }

// The unexported marker deliberately closes Core handlers to audited local
// implementations in this facade. Third-party inference remains Runtime-only.
type AuthorSyntheticHandler interface {
	Describe() AuthorSyntheticHandlerDescription
	Generate(AuthorSyntheticContext) (AuthorSyntheticResult, error)
	authorSyntheticLocalHandler()
}
type AuthorExecutionReadinessRequest struct {
	Scope        domain.Scope
	SourcePolicy domain.PerformancePolicySnapshot
}
type AuthorExecutionOfferReadiness struct {
	Capability, OfferKey string
	Available            bool
	Reason               string
}
type AuthorExecutionReadiness struct {
	Available             bool
	Reason                string
	Service               domain.AuthorExecutionServiceRegistration
	Infrastructure        domain.AuthorExecutionInfrastructure
	Offers                []AuthorExecutionOfferReadiness
	ClockAt               time.Time
	ValidUntil            time.Time
	Authority             domain.Authority
	AuthorityEvidence     domain.AuthorityEvidence
	AuthorityIdentityHash string
}
type AuthorExecutionPreflightRequest struct {
	Scope                   domain.Scope
	SourcePolicy            domain.PerformancePolicySnapshot
	Capability, OfferKey    string
	CanonicalInputJSON      []byte
	DirectReferences        []AuthorDirectReference
	EditorBaseline          AuthorEditorBaseline
	Locale                  string
	CanonicalParametersJSON []byte
}
type AuthorExecutionPreflight struct {
	Service                                          domain.AuthorExecutionServiceRegistration
	Readiness                                        AuthorExecutionReadiness
	Context                                          AuthorSyntheticContext
	CanonicalContextJSON                             []byte
	ContextHash                                      string
	ContextCanonicalBytes                            uint64
	CanonicalContextRecipeJSON                       []byte
	CanonicalConfigurationJSON                       []byte
	ConfigurationHash, HandlerVersion, RecipeVersion string
	ClockAt                                          time.Time
	ValidUntil                                       time.Time
	Authority                                        domain.Authority
	AuthorityEvidence                                domain.AuthorityEvidence
	AuthorityIdentityHash                            string
}
type AuthorExecutionClaimResult struct {
	Knowledge   domain.Knowledge
	Disposition string
	Task        domain.AuthorExecutionTask
	Capability  *AuthorExecutionCapability
}
type AuthorExecutionCapability struct{ token *authorExecutionToken }
type authorExecutionToken struct {
	owner   *AuthorExecutionService
	lease   domain.AuthorExecutionLease
	started atomic.Bool
}
type AuthorExecutionPhaseResult struct {
	Knowledge domain.Knowledge
	Task      domain.AuthorExecutionTask
	Terminal  *commerce.PerformanceTerminal
}
type AuthorExecutionExclusionResult struct {
	Task      domain.AuthorExecutionTask
	Actor     commerce.PerformanceTerminalActor
	Current   commerce.StoredPerformanceOperationState
	Negative  commerce.ApprovedPerformanceTerminal
	Exclusion domain.AuthorExecutionExclusion
}

// Closed custom representations preserve real payload JSON without base64
// expansion. Complete-context canonicalization and byte budget are application
// responsibilities; no authority data is mixed into this representation.
func (v AuthorDirectReference) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Source  commerce.PerformanceGenerationSourceReference `json:"source"`
		Kind    string                                        `json:"kind"`
		Payload json.RawMessage                               `json:"payload"`
	}{v.Source, v.Kind, json.RawMessage(v.CanonicalPayloadJSON)})
}
func (v AuthorEditorBaseline) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Source         content.GenerationDependencyReference `json:"source"`
		ProjectionKind string                                `json:"projectionKind"`
		Fields         json.RawMessage                       `json:"fields"`
	}{v.Source, v.ProjectionKind, json.RawMessage(v.CanonicalFieldsJSON)})
}
func (v AuthorSyntheticContext) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		SchemaVersion     string                  `json:"schemaVersion"`
		Capability        string                  `json:"capability"`
		RecipeKey         string                  `json:"recipeKey"`
		RecipeVersion     string                  `json:"recipeVersion"`
		ConfigurationHash string                  `json:"configurationHash"`
		Input             json.RawMessage         `json:"input"`
		DirectReferences  []AuthorDirectReference `json:"directReferences"`
		EditorBaseline    AuthorEditorBaseline    `json:"editorBaseline"`
		Locale            string                  `json:"locale"`
		Parameters        json.RawMessage         `json:"parameters"`
	}{v.SchemaVersion, v.Capability, v.RecipeKey, v.RecipeVersion, v.ConfigurationHash, json.RawMessage(v.CanonicalInputJSON), v.DirectReferences, v.EditorBaseline, v.Locale, json.RawMessage(v.CanonicalParametersJSON)})
}

type AuthorExecutionService struct{ config AuthorExecutionServiceConfig }
