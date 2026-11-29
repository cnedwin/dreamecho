package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

// The routing service cannot acquire the financial or local-compute mutation
// methods of the concrete Commerce facade/author task store through this API.
type RoutingAcceptedOperationReader interface {
	ReadWorkerCurrent(context.Context, commerce.PerformanceTerminalActor, string) (commerce.StoredPerformanceOperationState, error)
}
type PerformanceRoutingServiceConfig struct {
	BaseUnitOfWork    ports.UnitOfWork
	Store             ports.PerformanceRoutingStore
	AuthorityStore    ports.RoutingAuthorityReader
	AuthorityVerifier ports.AuthorityVerifier
	Commerce          RoutingAcceptedOperationReader
	AuthorTasks       ports.RoutingAuthorTaskReader
	Validator         CanonicalValidator
	FixtureFactory    *DevelopmentRoutingFixtureFactory
}
type PerformanceRoutingService struct {
	config        PerformanceRoutingServiceConfig
	codec         *RoutingCodec
	authorRuntime bool
}
type RoutingAdmissionOutcome struct {
	Knowledge                domain.Knowledge
	OriginalQuery            domain.RoutingAttemptOriginalQuery
	Original                 *domain.RoutingAttempt
	CreatedInThisTransaction bool // exact-XID audit only, never InsertedThisCall or a permit
}
type RoutingOriginalOutcome struct {
	Knowledge domain.Knowledge
	Result    *domain.RoutingAttemptOriginalResult
}
type RoutingCurrentOutcome struct {
	Knowledge domain.Knowledge
	Current   *domain.RoutingAttemptCurrent
}
type RoutingFixtureScenario string
type RoutingFixtureEvidenceCommand struct {
	OriginalQuery domain.RoutingAttemptOriginalQuery
	EvidenceID    string
	EventID       string
	Scenario      RoutingFixtureScenario
}
type RoutingFixtureEvidenceOutcome struct {
	Knowledge     domain.Knowledge
	OriginalQuery domain.RoutingAttemptOriginalQuery
	EvidenceID    string
	EventID       string
	Receipt       *domain.RoutingExecutionEvidenceReceipt
	Health        *domain.RoutingHealthRecord
}
