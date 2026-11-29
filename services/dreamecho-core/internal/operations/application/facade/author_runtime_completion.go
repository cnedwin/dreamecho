package facade

import (
	"bytes"
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
)

// The installed sender owns authenticated HTTP, exact endpoint binding and the
// one-shot permit consumption. No method accepts caller supplied result JSON as
// a grant to write sources or settle money.
type AuthorRuntimeSender interface {
	SendAuthorRuntime(context.Context, *AuthorRuntimePermit) ([]byte, error)
}
type AuthorRuntimeCompletionServiceConfig struct {
	Runtime *AuthorRuntimeService
	Sender  AuthorRuntimeSender
	Store   ports.AuthorRuntimeCompletionStore
}
type AuthorRuntimeCompletionService struct {
	config AuthorRuntimeCompletionServiceConfig
}
type AuthorRuntimeCompletionResult struct {
	Knowledge domain.Knowledge
	Outcome   string
	Terminal  *commerce.PerformanceTerminal
}
type AuthorRuntimeCompletionInspection struct {
	Knowledge domain.Knowledge
	Original  domain.AuthorRuntimeCompletionOriginal
}

func NewAuthorRuntimeCompletionService(c AuthorRuntimeCompletionServiceConfig) (*AuthorRuntimeCompletionService, error) {
	if c.Runtime == nil || c.Runtime.config.Execution == nil || !routingDependencyPresent(c.Sender) || !routingDependencyPresent(c.Store) {
		return nil, domain.ErrRoutingNotConfigured
	}
	return &AuthorRuntimeCompletionService{config: c}, nil
}

func (s *AuthorRuntimeCompletionService) Run(ctx context.Context, p *AuthorRuntimePermit) (AuthorRuntimeCompletionResult, error) {
	out := AuthorRuntimeCompletionResult{Knowledge: domain.KnownNotCommitted, Outcome: "unknown"}
	if s == nil || p == nil || p.owner != s.config.Runtime || p.consumed.Load() {
		return out, domain.ErrRoutingAuthorityLost
	}
	raw, e := s.config.Sender.SendAuthorRuntime(ctx, p)
	// An incomplete/failed actual HTTP exchange is not a candidate or a zero-send
	// proof. The durable consumption remains; never create a replacement permit.
	if e != nil {
		return out, e
	}
	if !p.consumed.Load() {
		return out, domain.ErrRoutingAuthorityLost
	}
	r := s.config.Runtime
	candidate, e := DecodeAuthorRuntimeCandidate(r.config.Routing.config.Validator, bytes.Clone(raw), p.request)
	if e != nil {
		return out, e
	}
	if candidate.Status != "proposed" {
		out.Outcome = candidate.Status
		return out, domain.ErrRoutingFallbackUnsafe
	}
	execution := r.config.Execution
	lease := p.lease
	k, e := execution.config.BaseUnitOfWork.Within(ctx, lease.Scope, func(tx context.Context) error {
		source, e := execution.authorRuntimeSourceInTransaction(tx, lease)
		if e != nil {
			return e
		}
		if source.Task.ContextHash != p.request.Authorization.ContextHash || source.Task.TaskHash != p.request.Authorization.TaskHash || source.ManifestHash != p.request.Authorization.DependencyManifestHash || source.Task.ConfigurationHash != p.request.Authorization.ConfigurationHash {
			return domain.ErrRoutingInvalid
		}
		metadata, e := canonical(mustPolicyJSON(map[string]any{"schemaVersion": "1", "requestHash": p.request.Authorization.RequestHash, "status": "proposed", "candidateHash": candidate.CandidateHash, "resultHash": domain.PerformancePolicyRawHash(candidate.CanonicalResultJSON), "transport": json.RawMessage(candidate.CanonicalTransportJSON)}))
		if e != nil {
			return e
		}
		if e = r.config.Store.RecordAuthorRuntimeObservation(tx, domain.AuthorRuntimeObservationCommand{Scope: lease.Scope, OperationID: lease.OperationID, Outcome: "proposed", CanonicalObservationJSON: metadata}); e != nil {
			return e
		}
		stage := domain.AuthorRuntimeCompletionStage{Lease: lease, RequestHash: p.request.Authorization.RequestHash, CandidateHash: candidate.CandidateHash}
		if e = s.config.Store.StageAuthorRuntimeCompletion(tx, stage); e != nil {
			return e
		}
		task := source.Task
		actor := authorExecutionActor(task)
		current, e := execution.config.Commerce.ReadWorkerCurrent(tx, actor, task.OperationID)
		if e != nil {
			return e
		}
		accepted := current.Admission.Write.Admission.Body
		inputRef := authorSourceRef(accepted.InputSource)
		governance, e := execution.config.Content.LockGovernance(tx, authorExecutionSourceActor(task, actor, "worker_input"), content.GenerationWriteLock)
		if e != nil {
			return e
		}
		sourceID, e := newPublicID("gensource")
		if e != nil {
			return e
		}
		resultID, e := newPublicID("perfresult")
		if e != nil {
			return e
		}
		resultActor := authorExecutionSourceActor(task, actor, "result_prepare")
		write, e := execution.config.Content.PrepareSource(resultActor, sourceID, task.OperationID, content.GenerationResult, candidate.CanonicalCandidateJSON, []content.GenerationDependencyReference{{Kind: "generation_source", Source: &inputRef}}, governance.Revision)
		if e != nil {
			return e
		}
		record, e := execution.config.Content.Write(tx, resultActor, write)
		if e != nil {
			return e
		}
		var payload struct{ Kind string }
		if json.Unmarshal(candidate.CanonicalCandidateJSON, &payload) != nil {
			return domain.ErrRoutingInvalid
		}
		ref := commerce.PerformanceGeneratedResultReference{ResultID: resultID, Kind: payload.Kind, Source: commerce.PerformanceGenerationSourceReference{OwnerScopeHash: record.Metadata.Reference.OwnerScopeHash, SourceID: record.Metadata.Reference.SourceID, SourceRevision: record.Metadata.Reference.SourceRevision, ContentHash: record.Metadata.Reference.ContentHash}, ContentHash: record.Metadata.Reference.ContentHash, CanonicalBytes: record.Metadata.CanonicalBytes}
		manifest, e := commerce.PerformanceGenerationManifestHash(task.OperationID, accepted.InputSource, ref, record.Metadata.DependencyManifestHash)
		if e != nil {
			return e
		}
		prepared, e := execution.config.Commerce.PrepareResult(tx, actor, ref, manifest)
		if e != nil {
			return e
		}
		actor.ControlVersion = prepared.ControlVersion
		input, e := execution.config.Content.Read(tx, authorExecutionSourceActor(task, actor, "worker_input"), inputRef)
		if e != nil {
			return e
		}
		record, e = execution.config.Content.Read(tx, authorExecutionSourceActor(task, actor, "worker_result"), authorSourceRef(ref.Source))
		if e != nil {
			return e
		}
		iw, e := authorGenerationContentWitness(input)
		if e != nil {
			return e
		}
		rw, e := authorGenerationContentWitness(record)
		if e != nil {
			return e
		}
		terminal, e := execution.config.Commerce.ApplyTerminal(tx, actor, commerce.ApprovedPerformanceTerminal{Kind: "committed", Input: iw, Result: &ref, ResultWitness: &rw, GenerationManifestHash: manifest, CanonicalResultJSON: candidate.CanonicalCandidateJSON})
		if e != nil {
			return e
		}
		done, e := s.config.Store.FinishAuthorRuntimeCompletion(tx, domain.AuthorRuntimeCompletionWrite{Stage: stage, ResultSourceID: sourceID, TerminalHash: terminal.Metadata.ContentHash})
		if e != nil {
			return e
		}
		_, proof, identity, now, e := execution.verifyWriterInTransaction(tx, lease.Scope, false)
		if e != nil {
			return e
		}
		if identity != lease.AuthorityIdentityHash || proof.Generation != lease.AuthorityGeneration || !now.Before(lease.LeaseUntil) || !now.Before(task.DeadlineAt) || done.State != "DONE" || done.TerminalHash == nil || *done.TerminalHash != terminal.Metadata.ContentHash {
			return domain.ErrRoutingAuthorityLost
		}
		out.Terminal = &terminal
		out.Outcome = "committed"
		return nil
	})
	out.Knowledge = k
	if k != domain.Committed {
		out.Terminal = nil
		out.Outcome = "unknown"
	}
	if e = routingOutcomeError(k, e); e != nil {
		return out, e
	}
	return out, nil
}

// Explicit metadata-only recovery. No sender, fresh source, live user session,
// execution lease or registry readiness is consulted or restored here.
func (s *AuthorRuntimeCompletionService) InspectOriginal(ctx context.Context, l domain.AuthorExecutionLocator) (AuthorRuntimeCompletionInspection, error) {
	out := AuthorRuntimeCompletionInspection{Knowledge: domain.KnownNotCommitted}
	if s == nil || domain.ValidateAuthorExecutionLocator(l) != nil {
		return out, domain.ErrRoutingInvalid
	}
	k, e := s.config.Runtime.config.Execution.config.BaseUnitOfWork.Within(ctx, l.Scope, func(tx context.Context) error {
		var e error
		out.Original, e = s.config.Store.ReadAuthorRuntimeCompletion(tx, l)
		return e
	})
	out.Knowledge = k
	if k != domain.Committed {
		out.Original = domain.AuthorRuntimeCompletionOriginal{}
	}
	return out, routingOutcomeError(k, e)
}
