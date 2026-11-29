package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"regexp"
	"time"
)

var playerTextAuthorizationID = regexp.MustCompile(`^de_worldtextauth_[0-9a-hjkmnp-tv-z]{26}$`)
var playerTextLogicalModelKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

type PlayerTextFactoryInput struct {
	ConfigurationHash                                      string
	Model                                                  domain.PerformanceModelV1
	Route                                                  domain.PerformanceRouteV1
	EffectiveMaxOutputTokens                               uint64
	ProviderIdentity, ProviderProfileKey, ProviderModelKey string
	DeadlineAt                                             time.Time
}
type PlayerTextFactory func(PlayerTextFactoryInput) (RuntimeStepFactory, string, error)
type PlayerTextExecutionConfig struct {
	Funding             *commerce.PlayerTurnExecutionReader
	Store               ports.PlayerTextExecutionStore
	Validator           CanonicalValidator
	ModelAuthorizations map[string]string
	BuildFactory        PlayerTextFactory
	Runtime             RuntimeInvoker
	LocalReserve        time.Duration
}
type PlayerTextExecutionService struct{ config PlayerTextExecutionConfig }
type preparedPlayerTextExecution struct {
	owner                      *PlayerTextExecutionService
	budget                     PreparedPlayerTextBudget
	authorization              domain.PlayerTextRuntimeAuthorization
	job                        domain.PlayerTextJobBinding
	prepare                    RuntimeStepFactory
	routeHash                  string
	deadline                   time.Time
	perCall                    time.Duration
	personaLearningPolicy      string
	relationshipLearningPolicy string
}
type playerTextDispatchContext struct {
	execution *preparedPlayerTextExecution
	actor     string
	context   memory.CompiledContext
}

func NewPlayerTextExecutionService(c PlayerTextExecutionConfig) (*PlayerTextExecutionService, error) {
	if c.Funding == nil || !routingDependencyPresent(c.Store) || !routingValidatorConfigured(c.Validator) || c.BuildFactory == nil || !routingDependencyPresent(c.Runtime) || c.LocalReserve < time.Second || c.LocalReserve > time.Minute || len(c.ModelAuthorizations) < 1 || len(c.ModelAuthorizations) > 128 {
		return nil, ErrPlayerTextBudgetUnavailable
	}
	models := make(map[string]string, len(c.ModelAuthorizations))
	for key, id := range c.ModelAuthorizations {
		if !playerTextLogicalModelKey.MatchString(key) || !playerTextAuthorizationID.MatchString(id) {
			return nil, ErrPlayerTextBudgetUnavailable
		}
		models[key] = id
	}
	c.ModelAuthorizations = models
	return &PlayerTextExecutionService{config: c}, nil
}

// resolve runs inside the actual guarded worker transaction. It only reads the
// original accepted funding/route and assigned registration; it cannot send.
func (s *PlayerTextExecutionService) resolve(ctx context.Context, coordinator *Service, scope Scope, id Identity, initial interaction.ControlSnapshot, actors []string, deadline time.Time) (*preparedPlayerTextExecution, error) {
	if s == nil || coordinator.worker == nil {
		return nil, ErrPlayerTextBudgetUnavailable
	}
	auth, ok := ctx.Value(workerContextKey{}).(workerContext)
	if !ok || auth.mode != "execution" || auth.token == nil || auth.token.owner != coordinator.worker || auth.token.job.Scope != scope || auth.token.job.Identity != domain.Identity(id) {
		return nil, ErrAuthority
	}
	job := auth.token.job
	if job.DeadlineAt.Before(deadline) {
		deadline = job.DeadlineAt
	}
	if job.LeaseUntil.Before(deadline) {
		deadline = job.LeaseUntil
	}
	original, e := s.config.Funding.Read(ctx, commerce.PlayerTurnScope(scope), commerce.PlayerTurnIdentity{TurnID: id.TurnID, RunID: id.RunID, OperationID: initial.Accepted.OperationID, CommitKey: id.CommitKey, RequestFingerprint: id.InputFingerprint})
	if e != nil {
		return nil, e
	}
	if original.Command.InputSourceID != initial.Accepted.InputSourceID || original.Command.AuthorityGeneration != initial.AuthorityGeneration || original.Command.Acceptance.QuoteID != initial.Accepted.RetailQuoteID {
		return nil, ErrConflict
	}
	var frozen struct {
		SchemaVersion            string
		Model                    domain.PerformanceModelV1
		Route                    domain.PerformanceRouteV1
		EffectiveMaxOutputTokens uint64
	}
	if json.Unmarshal(original.Command.CanonicalRouteJSON, &frozen) != nil || frozen.SchemaVersion != "1" || !frozen.Model.Enabled || frozen.Model.Capability != domain.PerformanceChatText || frozen.Route.Capability != domain.PerformanceChatText || frozen.Route.PrimaryModelKey != frozen.Model.Key || frozen.EffectiveMaxOutputTokens < 1 || frozen.EffectiveMaxOutputTokens > frozen.Model.MaxOutputTokens {
		return nil, ErrInvalid
	}
	authorizationID, ok := s.config.ModelAuthorizations[frozen.Model.Key]
	if !ok {
		return nil, ErrPlayerTextBudgetUnavailable
	}
	registration, e := s.config.Store.ReadPlayerTextAuthorization(ctx, scope, authorizationID)
	if e != nil {
		return nil, e
	}
	if registration.WorkerID != job.LeaseOwner || registration.ProviderProfileKey != frozen.Model.ProviderProfileKey || registration.ProviderModelKey != frozen.Model.ProviderModelKey || registration.SupplierCurrency != frozen.Model.ProviderCostCurrency || frozen.EffectiveMaxOutputTokens > registration.MaxOutputTokens {
		return nil, ErrPlayerTextBudgetUnavailable
	}
	perCall := time.Duration(frozen.Model.RequestTimeoutMs) * time.Millisecond
	// Select the speaking subset using each call's configured hard maximum,
	// before freezing a plan or compiling any actor context. No later latency
	// assumption can enlarge the accepted plan.
	now := coordinator.config.Now()
	if e = playerTextPlanWindow(now, deadline, 1, perCall, s.config.LocalReserve); e != nil {
		return nil, e
	}
	maxSpeakers := int((deadline.Sub(now) - s.config.LocalReserve) / perCall)
	if maxSpeakers > 3 {
		maxSpeakers = 3
	}
	if len(actors) > maxSpeakers {
		actors = actors[:maxSpeakers]
	}
	if e = playerTextPlanWindow(now, deadline, len(actors), perCall, s.config.LocalReserve); e != nil {
		return nil, e
	}
	budget, e := CompilePlayerTextBudget(s.config.Validator, PlayerTextBudgetInput{Scope: scope, Identity: id, QuoteID: original.Command.Acceptance.QuoteID, TaskHash: original.Command.Acceptance.TaskHash, AcceptedRouteHash: original.RouteHash, InputSourceID: original.Command.InputSourceID, InputHash: original.Command.InputHash, ExecutionFence: initial.Fence, AuthorityGeneration: initial.AuthorityGeneration, AcceptedAt: original.CreatedAt.UTC().Format(time.RFC3339Nano), DeadlineAt: deadline.UTC().Format(time.RFC3339Nano), ActorCharacterIDs: actors, PerCallMaxOutputTokens: frozen.EffectiveMaxOutputTokens, PerCallSupplierUpperBoundMinor: registration.SupplierUpperBoundMinor, SupplierCurrency: registration.SupplierCurrency})
	if e != nil {
		return nil, e
	}
	prepare, routeHash, e := s.config.BuildFactory(PlayerTextFactoryInput{ConfigurationHash: registration.Reference.ConfigurationHash, Model: frozen.Model, Route: frozen.Route, EffectiveMaxOutputTokens: frozen.EffectiveMaxOutputTokens, ProviderIdentity: registration.ProviderIdentity, ProviderProfileKey: registration.ProviderProfileKey, ProviderModelKey: registration.ProviderModelKey, DeadlineAt: deadline})
	if e != nil || prepare == nil || !engineHash(routeHash) {
		return nil, ErrPlayerTextBudgetUnavailable
	}
	personaPolicy := ""
	if frozen.Model.PersonaLearningPolicy != "" {
		if frozen.Model.PersonaLearningPolicy != privatePersonaPolicy || frozen.Model.RelationshipLearningPolicy != "" {
			return nil, ErrPlayerTextBudgetUnavailable
		}
		if frozen.EffectiveMaxOutputTokens >= 2048 {
			personaPolicy = frozen.Model.PersonaLearningPolicy
		}
	}
	learningPolicy := ""
	if frozen.Model.RelationshipLearningPolicy != "" {
		if frozen.Model.RelationshipLearningPolicy != "dreamecho.relationship_learning.public_evidence.v1" {
			return nil, ErrPlayerTextBudgetUnavailable
		}
		// Learning is an optional output within the original token ceiling.
		// A smaller accepted budget retains dialogue-only; it is never enlarged.
		if frozen.EffectiveMaxOutputTokens >= 1024 {
			learningPolicy = frozen.Model.RelationshipLearningPolicy
		}
	}
	return &preparedPlayerTextExecution{owner: s, budget: budget, authorization: registration, job: domain.PlayerTextJobBinding{JobID: job.JobID, ClaimID: job.ClaimID, WorkerID: job.LeaseOwner, LeaseGeneration: job.LeaseGeneration, LeaseServiceVersion: job.LeaseServiceVersion}, prepare: prepare, routeHash: routeHash, deadline: deadline, perCall: perCall, relationshipLearningPolicy: learningPolicy, personaLearningPolicy: personaPolicy}, nil
}

func (s *Service) bindPlayerTextDispatch(ctx context.Context, scope Scope, c DispatchCommand, requestHash string, draft []byte) error {
	p := c.playerText
	if p == nil || p.execution == nil || p.execution.owner == nil {
		return ErrPlayerTextBudgetUnavailable
	}
	execution := p.execution
	var request struct {
		Steps []struct {
			SentDispatch struct{ AuthorizedAt, ExpiresAt string }
		}
	}
	if json.Unmarshal(draft, &request) != nil || len(request.Steps) != 1 {
		return ErrInvalid
	}
	sent := request.Steps[0].SentDispatch
	raw, e := json.Marshal(domain.PlayerTextDispatchBinding{SchemaVersion: "1", Budget: execution.budget.Value(), ActorCharacterID: p.actor, RuntimeRequestHash: requestHash, FactoryRouteHash: execution.routeHash, PhysicalBindingHash: execution.authorization.PhysicalBindingHash, ProviderIdentity: execution.authorization.ProviderIdentity, WorldAuthorization: execution.authorization.Reference, Job: execution.job, AuthorizedAt: sent.AuthorizedAt, ExpiresAt: sent.ExpiresAt})
	if e != nil {
		return e
	}
	binding, e := DecodePlayerTextDispatchBinding(execution.owner.config.Validator, raw)
	if e != nil {
		return e
	}
	manifestJSON, e := canonical(mustPolicyJSON(memory.SourceManifest{ManifestHash: c.ManifestHash, Sources: c.Sources, GovernanceRevision: c.GovernanceRevision}))
	if e != nil {
		return e
	}
	contextJSON, e := canonical(p.context.JSON)
	if e != nil {
		return e
	}
	return execution.owner.config.Store.BindPlayerTextDispatch(ctx, scope, domain.PlayerTextDispatchRecord{BindingJSON: binding.CanonicalJSON(), ContextPackJSON: contextJSON, ExecutionManifestJSON: manifestJSON, ContextID: contextID(contextJSON), ContextHash: p.context.ContextHash, ManifestHash: c.ManifestHash})
}

// Only the actual current claim can request this zero-send abort. The existing
// Abort barrier independently excludes every consumed/unknown original call.
func (e *TurnEngine) abortPlayerTextBeforeDispatch(ctx context.Context, scope Scope, id Identity, initial interaction.ControlSnapshot, cause error) (PhaseResult, error) {
	s := e.config.Coordinator
	auth, ok := ctx.Value(workerContextKey{}).(workerContext)
	if s.worker == nil || !ok || auth.mode != "execution" || auth.token == nil || auth.token.owner != s.worker || auth.token.job.Scope != scope || auth.token.job.Identity != domain.Identity(id) {
		return PhaseResult{Knowledge: Reconciling, Snapshot: initial}, ErrAuthority
	}
	result, err := s.Abort(ctx, scope, AbortCommand{Identity: id, DecisionID: engineID("decision", id.TurnID, "player_text_unavailable"), AbortDecisionID: engineID("abortdecision", id.TurnID, "player_text_unavailable"), OutboxEventID: engineID("event", id.TurnID, "player_text_unavailable"), Reason: "FAILED", AutomaticFailure: &AutomaticFailureGuard{owner: s, scope: scope, identity: id, fence: initial.Fence, generation: initial.AuthorityGeneration, beforeDispatch: true}})
	if err != nil {
		return result, err
	}
	return result, cause
}

func playerTextPlanWindow(now, deadline time.Time, actors int, perCall, localReserve time.Duration) error {
	if now.IsZero() || deadline.IsZero() || actors < 1 || actors > 3 || perCall <= 0 || perCall > 120*time.Second || localReserve <= 0 || localReserve > time.Minute || !now.Before(deadline) {
		return domain.ErrRoutingBudget
	}
	remaining := deadline.Sub(now)
	if localReserve > remaining || perCall > (remaining-localReserve)/time.Duration(actors) {
		return domain.ErrRoutingBudget
	}
	return nil
}

func contextID(raw []byte) string {
	var p struct{ ContextID string }
	if json.Unmarshal(raw, &p) != nil {
		return ""
	}
	return p.ContextID
}

// The transport evidence is retained independently of the player's business
// outcome. It carries hashes and bounded usage only, never model prose.
func (s *Service) finalizePlayerTextObservation(ctx context.Context, scope Scope, id Identity, execution *preparedPlayerTextExecution, result RuntimeExecution) (Knowledge, error) {
	if execution == nil || execution.owner == nil || len(result.TextObservations) != 1 {
		return KnownNotCommitted, ErrInvalid
	}
	o := result.TextObservations[0]
	var transport map[string]any
	switch {
	case o.Transport.NotSent != nil:
		n := o.Transport.NotSent
		transport = map[string]any{"state": "not_sent", "reason": n.Reason, "providerRequestHash": nil}
		if n.ProviderRequestHash != nil {
			transport["providerRequestHash"] = *n.ProviderRequestHash
		}
	case o.Transport.Response != nil:
		r := o.Transport.Response
		usage := map[string]any{"kind": "absent"}
		if r.Usage.Reported != nil {
			u := r.Usage.Reported
			usage = map[string]any{"kind": "reported", "inputTokens": u.InputTokens, "outputTokens": u.OutputTokens, "totalTokens": u.TotalTokens, "cachedInputTokens": nil}
			if u.CachedInputTokens != nil {
				usage["cachedInputTokens"] = *u.CachedInputTokens
			}
		}
		transport = map[string]any{"state": "response_received", "outputState": r.OutputState, "providerRequestHash": r.ProviderRequestHash, "providerResponseHash": r.ProviderResponseHash, "httpStatus": r.HTTPStatus, "usage": usage, "billingItemId": nil}
		if r.BillingItemID != nil {
			transport["billingItemId"] = *r.BillingItemID
		}
	case o.Transport.Unknown != nil:
		u := o.Transport.Unknown
		transport = map[string]any{"state": "unknown", "outputState": u.OutputState, "reason": u.Reason, "observedResponseBytes": u.ObservedResponseBytes, "providerRequestHash": nil, "observedResponseBytesHash": nil}
		if u.ProviderRequestHash != nil {
			transport["providerRequestHash"] = *u.ProviderRequestHash
		}
		if u.ObservedResponseBytesHash != nil {
			transport["observedResponseBytesHash"] = *u.ObservedResponseBytesHash
		}
	default:
		return KnownNotCommitted, ErrInvalid
	}
	raw, e := canonical(mustPolicyJSON(map[string]any{"schemaVersion": "1", "providerIdentity": o.ProviderIdentity, "providerCallId": o.ProviderCallID, "dispatchAuthorizationId": o.DispatchAuthorizationID, "runtimeRequestHash": o.RuntimeRequestHash, "executionFence": o.ExecutionFence, "authorityGeneration": o.AuthorityGeneration, "transport": transport}))
	if e != nil || execution.owner.config.Validator.Validate("#/$defs/RuntimeTextExecutionObservationV1", raw) != nil {
		return KnownNotCommitted, ErrInvalid
	}
	if o.DispatchAuthorizationID != result.Outcome.DispatchID || o.RuntimeRequestHash != result.Outcome.RequestHash {
		return KnownNotCommitted, ErrConflict
	}
	// Evidence can arrive after the execution lease ends, using the existing
	// original-identity evidence path; this never restores dispatch authority.
	if s.worker != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(s.worker.evidenceContext(ctx)), 5*time.Second)
		defer cancel()
	}
	return s.config.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		if _, e := s.authority(tx, scope, true); e != nil {
			return e
		}
		if _, e := s.config.Memory.LockGovernanceMetadata(tx, memoryScope(scope)); e != nil {
			return e
		}
		if _, e := s.config.World.LockBranch(tx, worldScope(scope)); e != nil {
			return e
		}
		turn, e := s.config.Interaction.LockTurn(tx, interactionScope(scope), id)
		if e != nil {
			return e
		}
		if s.worker != nil {
			if e = s.worker.authorizePhase(tx, scope, id, turn, "evidence"); e != nil {
				return e
			}
		}
		return execution.owner.config.Store.AppendPlayerTextObservation(tx, scope, domain.PlayerTextObservationRecord{Identity: domain.Identity(id), DispatchID: o.DispatchAuthorizationID, CanonicalJSON: raw})
	})
}
