package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	asset "dreamecho.local/core/internal/asset/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

type ImageVideoRuntimeInvoker interface {
	ExecuteImageVideo(context.Context, *ImageVideoRuntimePermit) ([]byte, error)
}
type ImageVideoExecutionConfig struct {
	Enabled             bool
	AdmissionUnitOfWork ports.UnitOfWork
	WorkerUnitOfWork    ports.UnitOfWork
	Store               ports.ImageVideoExecutionStore
	Identity            *identity.Service
	Source              *ImageVideoExistingSource
	Funding             *ImageVideoExistingFunding
	Runtime             ImageVideoRuntimeInvoker
	ResolutionReader    ports.CapabilityExecutionResolutionReader
	Stages              *asset.ImageVideoAssetStageService
	Validator           CanonicalValidator
	SigningKey          []byte
	WorkerID            string
	LeaseDuration       time.Duration
	Now                 func() time.Time
}
type ImageVideoExecutionService struct {
	config       ImageVideoExecutionConfig
	erasureMu    sync.Mutex
	erasureAfter map[string]string
}

func NewImageVideoExecutionService(c ImageVideoExecutionConfig) (*ImageVideoExecutionService, error) {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Enabled && (c.AdmissionUnitOfWork == nil || c.WorkerUnitOfWork == nil || c.Store == nil || c.Identity == nil || c.Source == nil || c.Source.Coordinator == nil || c.Funding == nil || c.Runtime == nil || c.Stages == nil || c.Validator == nil || len(c.SigningKey) < 32 || len(c.SigningKey) > 64 || !domain.ValidPerformancePolicyID(c.WorkerID, "worker") || c.LeaseDuration < time.Second || c.LeaseDuration > 90*time.Second) {
		return nil, domain.ErrImageVideoUnavailable
	}
	c.SigningKey = bytes.Clone(c.SigningKey)
	return &ImageVideoExecutionService{config: c, erasureAfter: map[string]string{}}, nil
}
func (s *ImageVideoExecutionService) ready() error {
	if s == nil || !s.config.Enabled {
		return domain.ErrImageVideoUnavailable
	}
	return nil
}
func (s *ImageVideoExecutionService) transaction(ctx context.Context, u ports.UnitOfWork, scope Scope, fn func(context.Context) error) (Knowledge, error) {
	k, e := u.Within(ctx, scope, func(tx context.Context) error {
		if _, e := s.config.Source.Coordinator.authority(tx, scope, false); e != nil {
			return e
		}
		if e := fn(tx); e != nil {
			return e
		}
		_, e := s.config.Source.Coordinator.authority(tx, scope, false)
		return e
	})
	if k == Reconciling {
		return k, errors.Join(domain.ErrImageVideoUnknown, e)
	}
	if e != nil {
		return k, e
	}
	if k != Committed {
		return k, domain.ErrImageVideoUnavailable
	}
	return k, nil
}
func validImageVideoQuoteMode(role string, mode *string) bool {
	if role == "AUTHOR" {
		return mode == nil
	}
	if role != "PLAYER" || mode == nil {
		return false
	}
	switch *mode {
	case "quick_chat", "deep_story", "soul_mate":
		return true
	default:
		return false
	}
}
func (s *ImageVideoExecutionService) Quote(ctx context.Context, sub identity.Subject, role string, q domain.ImageVideoQuoteRequest, key string) (domain.ImageVideoQuote, error) {
	var out domain.ImageVideoQuote
	if e := s.ready(); e != nil {
		return out, e
	}
	if !validImageVideoQuoteMode(role, q.ModeKey) || q.SchemaVersion != "2" || domain.ValidateImageVideoSelector(q.Source, role) != nil || domain.ValidateImageVideoParameters(q.Parameters, q.Capability) != nil || role == "AUTHOR" && (q.Capability != "ugc_image" && q.Capability != "ugc_video") || role == "PLAYER" && (q.Capability != "story_image" && q.Capability != "story_video") {
		return out, domain.ErrImageVideoInvalid
	}
	if q.Parameters.Kind == "video" && !s.config.Stages.SupportsVideo() {
		return out, domain.ErrImageVideoUnsupported
	}
	scope, e := s.config.Source.Locate(ctx, sub, role, q.Source)
	if e != nil {
		return out, e
	}
	_, e = s.transaction(ctx, s.config.AdmissionUnitOfWork, scope, func(tx context.Context) error {
		until, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, role, s.config.Now().UTC())
		if e != nil {
			return e
		}
		source, e := s.config.Source.QuoteCurrent(tx, sub, scope, q)
		if e != nil {
			return e
		}
		source.ValidUntil = mediaLeaseLimit(s.config.Now(), source.ValidUntil, until)
		financial, e := s.config.Funding.Quote(tx, sub, source, q, key)
		if e != nil {
			return e
		}
		expires, e := time.Parse(time.RFC3339Nano, financial.Result.Quote.Metadata.ExpiresAt)
		if e != nil {
			return domain.ErrImageVideoConflict
		}
		if financial.Frozen != nil {
			frozen := financial.Frozen
			out = domain.ImageVideoQuote{SchemaVersion: "2", Quote: frozen.QuoteJSON, ProcurementPlan: frozen.Plan, PlanHash: frozen.PlanHash, ExpiresAt: expires}
			return nil
		}
		planHash, e := imageVideoObjectHash(financial.Plan)
		if e != nil {
			return e
		}
		frozen := domain.ImageVideoFrozenQuote{Scope: scope, Request: q, Source: source, Plan: financial.Plan, PlanHash: planHash, Backends: financial.Backends, QuoteJSON: mustPolicyJSON(financial.Result)}
		if e = s.config.Store.StoreFrozenQuote(tx, frozen); e != nil {
			return e
		}
		out = domain.ImageVideoQuote{SchemaVersion: "2", Quote: frozen.QuoteJSON, ProcurementPlan: frozen.Plan, PlanHash: planHash, ExpiresAt: expires}
		return nil
	})
	return out, e
}
func (s *ImageVideoExecutionService) Create(ctx context.Context, sub identity.Subject, role string, q domain.ImageVideoCreateRequest, key string) (domain.ImageVideoOriginal, error) {
	var out domain.ImageVideoOriginal
	if e := s.ready(); e != nil {
		return out, e
	}
	if q.SchemaVersion != "2" || domain.ValidateImageVideoSelector(q.Source, role) != nil || !domain.ValidPerformancePolicyID(q.ClientMessageID, "clientmsg") || !engineHash(q.PlanHash) {
		return out, domain.ErrImageVideoInvalid
	}
	scope, e := s.config.Source.Locate(ctx, sub, role, q.Source)
	if e != nil {
		return out, e
	}
	fp, e := imageVideoObjectHash(map[string]any{"kind": "dreamecho.image_video.create.v2", "requiredRole": role, "request": q})
	if e != nil {
		return out, e
	}
	_, e = s.transaction(ctx, s.config.AdmissionUnitOfWork, scope, func(tx context.Context) error {
		until, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, role, s.config.Now().UTC())
		if e != nil {
			return e
		}
		out, e = s.config.Store.InspectOriginal(tx, scope, domain.ImageVideoOriginalQuery{SchemaVersion: "2", IdempotencyKey: key, RequestFingerprint: fp})
		if e != nil || out.Kind == "located" {
			return e
		}
		frozen, e := s.config.Store.ReadFrozenQuote(tx, scope, q.PlanHash)
		if e != nil {
			return e
		}
		if frozen.Plan.RequiredRole != role {
			return domain.ErrImageVideoConflict
		}
		source, e := s.config.Source.QuoteCurrent(tx, sub, scope, frozen.Request)
		if e != nil {
			return e
		}
		source.ValidUntil = mediaLeaseLimit(s.config.Now(), source.ValidUntil, until)
		review, e := s.config.Funding.Review(tx, sub, source, q, frozen)
		if e != nil {
			return e
		}
		operation, e := newPublicID("perfop")
		if e != nil {
			return e
		}
		taskID, e := newPublicID("job")
		if e != nil {
			return e
		}
		reservation, e := newPublicID("reservation")
		if e != nil {
			return e
		}
		admission, e := s.config.Funding.Admit(tx, sub, source, q, key, operation, reservation, frozen, review)
		if e != nil {
			return e
		}
		c := admission.Control
		receipt := domain.ImageVideoReceipt{SchemaVersion: "2", OperationID: operation, TaskID: taskID, IdempotencyKey: key, RequestFingerprint: fp, AdmissionHash: admission.Write.Admission.Metadata.ContentHash, PlanHash: q.PlanHash, Source: q.Source, State: "accepted", AcceptedAt: s.config.Now().UTC()}
		task := domain.ImageVideoTask{Scope: scope, Receipt: receipt, Source: admission.Source, Plan: frozen.Plan, CanonicalTaskJSON: mustCanonicalPolicyJSON(review.Quote.Result.Quote.Terms.Task), AssignedServiceLogin: c.AssignedServiceLogin, WorkerID: c.WorkerID, WriterID: c.WriterID, AssignmentID: c.AssignmentID, AuthorityGeneration: c.AuthorityGeneration, WriterEvidenceHash: c.WriterEvidenceHash, ControlVersion: c.ControlVersion, Fence: c.Fence, TaskVersion: 1, DeadlineAt: admission.DeadlineAt, State: "PENDING", CommitKey: c.CommitKey, Backends: frozen.Backends}
		if task.WorkerID != s.config.WorkerID {
			return domain.ErrImageVideoUnavailable
		}
		if e = s.config.Store.AppendTask(tx, task); e != nil {
			return e
		}
		out = domain.ImageVideoOriginal{Kind: "located", Receipt: &receipt}
		return nil
	})
	return out, e
}
func (s *ImageVideoExecutionService) Inspect(ctx context.Context, sub identity.Subject, role string, q domain.ImageVideoOriginalQuery) (domain.ImageVideoOriginal, error) {
	var out domain.ImageVideoOriginal
	if e := s.ready(); e != nil {
		return out, e
	}
	if q.SchemaVersion != "2" || (role != "PLAYER" && role != "AUTHOR") {
		return out, domain.ErrImageVideoInvalid
	}
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, ownerScope(sub), func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, role, s.config.Now().UTC()); e != nil {
			return e
		}
		var e error
		out, e = s.config.Store.InspectOriginal(tx, ownerScope(sub), q)
		if e != nil {
			return e
		}
		if out.Receipt != nil && domain.ValidateImageVideoSelector(out.Receipt.Source, role) != nil {
			return domain.ErrImageVideoConflict
		}
		return nil
	})
	return out, e
}

type ImageVideoPreparedExecution struct {
	Knowledge Knowledge
	Request   ImageVideoRuntimeRequest
	Permit    *ImageVideoRuntimePermit
}

// PrepareCall requires an already claimed durable job. Recovering a consumed
// dispatch or an unknown local COMMIT cannot reconstruct a permit.
func (s *ImageVideoExecutionService) PrepareCall(ctx context.Context, t domain.ImageVideoTask, action, originalCall string) (ImageVideoPreparedExecution, error) {
	out := ImageVideoPreparedExecution{Knowledge: KnownNotCommitted}
	if e := s.ready(); e != nil {
		return out, e
	}
	if action != "generate" && action != "poll" {
		return out, domain.ErrImageVideoInvalid
	}
	inserted := false
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		snapshot, e := s.config.Store.LockExecution(tx, t)
		if e != nil {
			return e
		}
		t = snapshot.Task
		if e = s.config.Funding.ReadWorkerCurrent(tx, t); e != nil {
			return e
		}
		source, e := s.config.Source.WorkerCurrent(tx, t)
		if e != nil {
			return e
		}
		now := snapshot.ClockAt
		var modelIndex, attempt, pollSequence uint32
		kind := "normal"
		upper := uint64(0)
		var job domain.CapabilityProviderJob
		if action == "generate" {
			health := make([]domain.CapabilityCircuitWitness, len(snapshot.Health))
			if len(health) != len(t.Plan.Models) {
				return domain.ErrImageVideoUnavailable
			}
			for i, h := range snapshot.Health {
				m := t.Plan.Models[i]
				if h.Identity.TenantID != t.Scope.TenantID || h.Identity.Region != t.Scope.Region || h.Identity.Capability != t.Plan.Capability || h.Identity.ProviderProfileKey != m.ProviderProfileKey || h.Identity.DeploymentID != m.DeploymentID {
					return domain.ErrImageVideoConflict
				}
				health[i] = domain.CapabilityCircuitWitness{ModelIndex: uint32(i), Revision: h.Revision, Generation: h.Generation, State: h.State, CooldownUntil: h.CooldownUntil, ProbeID: h.ProbeCallID}
			}
			decision, e := domain.DecideCapabilityProcurementWithHealth(t.Plan, t.Receipt.PlanHash, snapshot.Generation, health, now)
			if e != nil {
				return e
			}
			modelIndex = decision.ModelIndex
			attempt = decision.AttemptNumber
			kind = decision.BudgetKind
			upper = t.Plan.Models[modelIndex].UpperBoundMinor
		} else {
			found := false
			for _, j := range snapshot.Jobs {
				if j.OriginalProviderCallID == originalCall {
					job = j
					found = true
					break
				}
			}
			if !found {
				return domain.ErrImageVideoConflict
			}
			polls := []domain.CapabilityPollHistory{}
			for _, p := range snapshot.Polls {
				if p.OriginalProviderCallID == originalCall {
					polls = append(polls, p)
				}
			}
			decision, e := domain.DecideCapabilityPoll(t.Plan, t.Receipt.PlanHash, job, snapshot.Generation, polls, now)
			if e != nil {
				return e
			}
			modelIndex = job.ModelIndex
			pollSequence = decision.Sequence
			kind = "poll"
			upper = t.Plan.Pool.ReadOnlyPollUpperBoundMinor
			attempt = uint32(len(snapshot.Generation))
		}
		if int(modelIndex) >= len(t.Backends) || int(modelIndex) >= len(snapshot.Health) {
			return domain.ErrImageVideoUnavailable
		}
		model := t.Plan.Models[modelIndex]
		backend := t.Backends[modelIndex]
		call, e := newPublicID("providercall")
		if e != nil {
			return e
		}
		dispatch, e := newPublicID("dispatch")
		if e != nil {
			return e
		}
		routeAttempt, e := newPublicID("routeattempt")
		if e != nil {
			return e
		}
		// Exact backend rate is frozen by infrastructure; zero is unavailable.
		health, e := domain.ConsumeCapabilityHealth(snapshot.Health[modelIndex], t.Plan.CircuitPolicy, call, backend.MaxCallsPerMinute, now)
		if e != nil {
			return e
		}
		provenance := mustPolicyJSON(map[string]any{"kind": source.Kind, "sourceManifest": json.RawMessage(source.SourceManifest), "creatorLease": json.RawMessage(source.CreatorLease), "outputAudience": json.RawMessage(source.OutputAudience), "outputRightsHash": source.OutputRightsHash})
		var task struct{ Parameters json.RawMessage }
		if json.Unmarshal(t.CanonicalTaskJSON, &task) != nil {
			return domain.ErrImageVideoInvalid
		}
		sourceHash, e := imageVideoJSONHash(provenance)
		if e != nil {
			return e
		}
		input := mustPolicyJSON(map[string]any{"kind": "generate", "prompt": source.Prompt, "parameters": task.Parameters, "sourceHash": sourceHash, "outputRightsHash": source.OutputRightsHash})
		taskHash, e := imageVideoJSONHash(t.CanonicalTaskJSON)
		if e != nil {
			return e
		}
		originalInputHash, e := imageVideoJSONHash(source.CanonicalInputJSON)
		if e != nil {
			return e
		}
		inputHash, e := imageVideoJSONHash(input)
		if e != nil {
			return e
		}
		audienceHash, e := imageVideoJSONHash(source.OutputAudience)
		if e != nil {
			return e
		}
		permission := "media.generate"
		if action == "poll" {
			permission = "media.job.read"
			input = mustPolicyJSON(map[string]any{"kind": "poll", "jobId": job.ProviderJobID, "originalProviderCallId": job.OriginalProviderCallID, "originalRequestHash": job.OriginalRequestHash})
		}
		until := mediaLeaseLimit(now, source.ValidUntil, t.LeaseUntil, t.DeadlineAt, model.ValidUntil, now.Add(120*time.Second))
		if !now.Before(until) {
			return domain.ErrImageVideoUnavailable
		}
		auth := ImageVideoRuntimeAuthorization{SchemaVersion: "2", Kind: "dreamecho.image_video.consumption.v2", Audience: "dreamecho-image-video-runtime", Permission: permission, Action: action, RequiredRole: t.Plan.RequiredRole, Region: t.Scope.Region, Capability: t.Plan.Capability, OwnerScopeHash: t.Plan.OwnerScopeHash, OperationID: t.Receipt.OperationID, TaskID: t.Receipt.TaskID, TaskHash: taskHash, AdmissionHash: t.Receipt.AdmissionHash, PlanHash: t.Receipt.PlanHash, OriginalInputHash: originalInputHash, InputHash: inputHash, SourceHash: sourceHash, OutputRightsHash: source.OutputRightsHash, OutputAudienceHash: audienceHash, ModelIndex: modelIndex, DeploymentID: model.DeploymentID, DeploymentRevision: model.DeploymentRevision, ConfigurationHash: model.ConfigurationHash, PhysicalBindingHash: model.PhysicalBindingHash, ProviderIdentity: model.ProviderIdentity, ProviderProfileKey: model.ProviderProfileKey, ProviderModelKey: model.ProviderModelKey, RoutingAttemptID: routeAttempt, DispatchID: dispatch, ProviderCallID: call, ProviderIdempotencyKey: "dreamecho-provider-" + call, WorkerID: t.WorkerID, AssignmentID: t.AssignmentID, WriterID: t.WriterID, ControlVersion: t.ControlVersion, ExecutionFence: t.Fence, AuthorityGeneration: t.AuthorityGeneration, WriterEvidenceHash: t.WriterEvidenceHash, ClaimID: t.ClaimID, LeaseEpoch: t.LeaseEpoch, AttemptNumber: attempt, BudgetKind: kind, IssuedAt: now, ExpiresAt: until, AdapterKey: domain.ImageVideoAdapterKey}
		if action == "poll" {
			auth.ProviderJobID = job.ProviderJobID
			auth.OriginalProviderCallID = job.OriginalProviderCallID
			auth.OriginalRequestHash = job.OriginalRequestHash
			auth.PollSequence = pollSequence
		}
		request, e := sealImageVideoRuntimeRequest(s.config.Validator, s.config.SigningKey, ImageVideoRuntimeRequest{SchemaVersion: "2", Task: t.CanonicalTaskJSON, OriginalInput: source.CanonicalInputJSON, Provenance: provenance, ProcurementPlan: t.Plan, Input: input, Authorization: auth})
		if e != nil {
			return e
		}
		consumed := domain.CapabilityExecutionDispatch{Scope: t.Scope, OperationID: t.Receipt.OperationID, TaskID: t.Receipt.TaskID, SourceKind: source.Kind, RequiredRole: t.Plan.RequiredRole, Action: action, AttemptID: routeAttempt, DispatchID: dispatch, ProviderCallID: call, ProviderIdempotencyKey: auth.ProviderIdempotencyKey, PlanHash: t.Receipt.PlanHash, RequestHash: request.Authorization.RequestHash, ModelIndex: modelIndex, AttemptNumber: attempt, BudgetKind: kind, OriginalProviderCallID: job.OriginalProviderCallID, ProviderJobID: job.ProviderJobID, PollSequence: pollSequence, SupplierUpperBoundMinor: upper, ClaimID: t.ClaimID, LeaseEpoch: t.LeaseEpoch, ControlVersion: t.ControlVersion, Fence: t.Fence, AuthorityGeneration: t.AuthorityGeneration, CanonicalRequestJSON: request.CanonicalJSON, ExpiresAt: until, ConsumedAt: now}
		inserted, e = s.config.Store.ConsumeExecution(tx, consumed, health)
		if e != nil {
			return e
		}
		out.Request = request
		return nil
	})
	out.Knowledge = k
	if e != nil {
		out.Request = ImageVideoRuntimeRequest{}
		if k == Reconciling {
			// Record uncertainty under the same lease even if the request that
			// lost its COMMIT acknowledgement has ended. This never mints a permit
			// or resets the original dispatch; failure to mark stays unknown.
			reconcile, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			_, markError := s.transaction(reconcile, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
				return s.config.Store.MarkReconciling(tx, t)
			})
			e = errors.Join(e, markError)
		}
		return out, e
	}
	if inserted {
		out.Permit = &ImageVideoRuntimePermit{request: out.Request}
	}
	return out, nil
}
