package facade

import (
	"context"
	"encoding/json"

	asset "dreamecho.local/core/internal/asset/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type ImageVideoObservedCall struct {
	Knowledge Knowledge
	Result    ImageVideoRuntimeResult
	Intent    *domain.ImageVideoStageIntent
}

// InvokeCall cannot be used with an inspected/recovered original. Runtime gets
// the once-only permit minted after a newly committed actual consumption.
func (s *ImageVideoExecutionService) InvokeCall(ctx context.Context, t domain.ImageVideoTask, p ImageVideoPreparedExecution) (ImageVideoObservedCall, error) {
	out := ImageVideoObservedCall{Knowledge: KnownNotCommitted}
	if e := s.ready(); e != nil {
		return out, e
	}
	if p.Knowledge != Committed || p.Permit == nil || p.Request.Authorization.OperationID != t.Receipt.OperationID {
		return out, domain.ErrImageVideoConflict
	}
	raw, transportError := s.config.Runtime.ExecuteImageVideo(ctx, p.Permit)
	result, e := decodeImageVideoRuntimeResult(s.config.Validator, raw, p.Request)
	// Failure to decode, validate or receive a response never becomes no-send.
	if transportError != nil || e != nil {
		result = ImageVideoRuntimeResult{SchemaVersion: "2", OperationID: t.Receipt.OperationID, ProviderCallID: p.Request.Authorization.ProviderCallID, DispatchID: p.Request.Authorization.DispatchID, RequestHash: p.Request.Authorization.RequestHash, PlanHash: t.Receipt.PlanHash, ConfigurationHash: p.Request.Authorization.ConfigurationHash, Action: p.Request.Authorization.Action, Output: mustPolicyJSON(map[string]any{"kind": "unavailable"}), Transport: mustPolicyJSON(map[string]any{"kind": "unknown", "reason": "transport_unavailable"})}
	}
	if !p.Permit.used.Load() {
		return out, domain.ErrImageVideoUnknown
	}
	var output struct{ Kind, ProviderJobID, MimeType, ContentHash string }
	if json.Unmarshal(result.Output, &output) != nil {
		return out, domain.ErrImageVideoInvalid
	}
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		snapshot, e := s.config.Store.LockExecution(tx, t)
		if e != nil {
			return e
		}
		t = snapshot.Task
		if e = s.config.Funding.ReadWorkerCurrent(tx, t); e != nil {
			return e
		}
		current, e := s.config.Source.WorkerCurrent(tx, t)
		if e != nil {
			return e
		}
		if current.InputHash != p.Request.Authorization.OriginalInputHash || current.OutputRightsHash != p.Request.Authorization.OutputRightsHash {
			return domain.ErrImageVideoConflict
		}
		outputHash, e := imageVideoJSONHash(result.Output)
		if e != nil {
			return e
		}
		observation := domain.CapabilityExecutionObservation{ProviderCallID: result.ProviderCallID, RequestHash: result.RequestHash, Outcome: "unknown", OutputHash: outputHash, Transport: result.Transport, RecordedAt: snapshot.ClockAt}
		switch output.Kind {
		case "pending", "proposed":
			observation.Outcome = output.Kind
			observation.ProviderJobID = output.ProviderJobID
		case "unavailable":
		default:
			return domain.ErrImageVideoInvalid
		}
		if output.Kind == "proposed" {
			observation.MIME = output.MimeType
			observation.ContentHash = output.ContentHash
			observation.ByteSize = uint64(len(result.Body))
		}
		if p.Request.Authorization.Action == "poll" && output.Kind != "unavailable" && output.ProviderJobID != p.Request.Authorization.ProviderJobID {
			return domain.ErrImageVideoConflict
		}
		if e = s.config.Store.ObserveExecution(tx, t, observation); e != nil {
			return e
		}
		healthOutcome := "unknown"
		if observation.Outcome == "pending" || observation.Outcome == "proposed" {
			healthOutcome = "success"
		}
		index := p.Request.Authorization.ModelIndex
		if int(index) >= len(snapshot.Health) {
			return domain.ErrImageVideoConflict
		}
		observationHash, e := imageVideoObjectHash(observation)
		if e != nil {
			return e
		}
		health, e := domain.ResolveCapabilityHealth(snapshot.Health[index], t.Plan.CircuitPolicy, observation.ProviderCallID, healthOutcome, observationHash, snapshot.ClockAt)
		if e != nil {
			return e
		}
		if health.Revision != snapshot.Health[index].Revision {
			if e = s.config.Store.ResolveExecutionHealth(tx, t, observation.ProviderCallID, health); e != nil {
				return e
			}
		}
		if output.Kind == "pending" && p.Request.Authorization.Action == "generate" {
			if int(index) >= len(t.Backends) {
				return domain.ErrImageVideoConflict
			}
			job := domain.CapabilityProviderJob{OperationID: t.Receipt.OperationID, PlanHash: t.Receipt.PlanHash, ModelIndex: index, OriginalProviderCallID: observation.ProviderCallID, OriginalRequestHash: observation.RequestHash, ProviderJobID: output.ProviderJobID, ObservationHash: observationHash, RecordedAt: snapshot.ClockAt, MinIntervalMs: t.Backends[index].ReadOnlyPollMinIntervalMs}
			if e = s.config.Store.RegisterProviderJob(tx, t, job); e != nil {
				return e
			}
		}
		if output.Kind == "proposed" {
			if len(result.Body) < 1 || len(result.Body) > domain.MaxPlayerMediaBytes {
				return domain.ErrImageVideoInvalid
			}
			a := p.Request.Authorization
			id := asset.ImageVideoStageIdentity{SchemaVersion: "2", OwnerScopeHash: t.Plan.OwnerScopeHash, OperationID: t.Receipt.OperationID, ProviderCallID: a.ProviderCallID, RequestHash: a.RequestHash, ConfigurationHash: a.ConfigurationHash, InputHash: a.OriginalInputHash, SourceHash: a.SourceHash, OutputRightsHash: a.OutputRightsHash}
			intent := domain.ImageVideoStageIntent{ProviderCallID: a.ProviderCallID, Identity: mustPolicyJSON(id), MIME: output.MimeType, ContentHash: output.ContentHash, ByteSize: uint64(len(result.Body)), State: "pending"}
			if e = s.config.Store.RecordStageIntent(tx, t, intent); e != nil {
				return e
			}
			out.Intent = &intent
		}
		return nil
	})
	out.Knowledge = k
	if e != nil {
		out.Intent = nil
		return out, e
	}
	out.Result = result
	return out, nil
}

type ImageVideoProbedCandidate struct {
	Stage    asset.ImageVideoQuarantineStage
	Evidence asset.ImageVideoByteEvidence
	Intent   domain.ImageVideoStageIntent
}

// QuarantineObserved writes only a durable, already journaled output. It does
// not adopt a saved creator target, publish an asset, or settle a wallet.
func (s *ImageVideoExecutionService) QuarantineObserved(ctx context.Context, t domain.ImageVideoTask, o ImageVideoObservedCall) (ImageVideoProbedCandidate, error) {
	var out ImageVideoProbedCandidate
	if e := s.ready(); e != nil {
		return out, e
	}
	if o.Knowledge != Committed || o.Intent == nil || o.Intent.ProviderCallID != o.Result.ProviderCallID {
		return out, domain.ErrImageVideoUnknown
	}
	var id asset.ImageVideoStageIdentity
	if json.Unmarshal(o.Intent.Identity, &id) != nil || id.OperationID != t.Receipt.OperationID {
		return out, domain.ErrImageVideoInvalid
	}
	stage, e := s.config.Stages.Quarantine(ctx, id, o.Intent.MIME, o.Result.Body)
	if e != nil {
		return out, e
	}
	var task struct{ Parameters domain.ImageVideoParameters }
	if json.Unmarshal(t.CanonicalTaskJSON, &task) != nil {
		return out, domain.ErrImageVideoInvalid
	}
	p := task.Parameters
	frames := uint64(1)
	if p.Kind == "video" {
		frames = (p.DurationMs*uint64(p.FramesPerSecond) + 999) / 1000
	}
	budget := asset.ImageVideoProbeBudget{MaxWidth: p.Width, MaxHeight: p.Height, MaxFrames: frames, MaxDurationMs: p.DurationMs, MaxDecodedPixels: uint64(p.Width) * uint64(p.Height) * frames}
	proof, e := s.config.Stages.Probe(ctx, stage, o.Result.Body, budget)
	if e != nil {
		return out, e
	}
	if proof.Width != p.Width || proof.Height != p.Height {
		return out, domain.ErrImageVideoUnsupported
	}
	_, e = s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		snapshot, e := s.config.Store.LockExecution(tx, t)
		if e != nil {
			return e
		}
		t = snapshot.Task
		if e := s.config.Funding.ReadWorkerCurrent(tx, t); e != nil {
			return e
		}
		current, e := s.config.Source.WorkerCurrent(tx, t)
		if e != nil {
			return e
		}
		if current.OutputRightsHash != id.OutputRightsHash || current.InputHash != id.InputHash {
			return domain.ErrImageVideoConflict
		}
		return nil
	})
	if e != nil {
		return out, e
	}
	return ImageVideoProbedCandidate{Stage: stage, Evidence: proof, Intent: *o.Intent}, nil
}
