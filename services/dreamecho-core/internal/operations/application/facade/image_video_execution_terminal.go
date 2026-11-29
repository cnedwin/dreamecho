package facade

import (
	"context"
	asset "dreamecho.local/core/internal/asset/application/facade"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"fmt"
)

func visualProbeBudget(t domain.ImageVideoTask) asset.ImageVideoProbeBudget {
	var task struct{ Parameters domain.ImageVideoParameters }
	if json.Unmarshal(t.CanonicalTaskJSON, &task) != nil {
		return asset.ImageVideoProbeBudget{}
	}
	p := task.Parameters
	frames := uint64(1)
	if p.Kind == "video" {
		frames = (p.DurationMs*uint64(p.FramesPerSecond) + 999) / 1000
	}
	return asset.ImageVideoProbeBudget{MaxWidth: p.Width, MaxHeight: p.Height, MaxFrames: frames, MaxDurationMs: p.DurationMs, MaxDecodedPixels: uint64(p.Width) * uint64(p.Height) * frames}
}

func visualGenerationWorker(t domain.ImageVideoTask, purpose string) content.GenerationSourceActor {
	a := content.GenerationSourceActor{Scope: content.Scope{TenantID: t.Scope.TenantID, PrincipalID: t.Scope.PrincipalID, Region: t.Scope.Region}, Purpose: purpose, Worker: &content.GenerationWorkerWitness{OperationID: t.Receipt.OperationID, ServiceLogin: t.AssignedServiceLogin, WorkerID: t.WorkerID, AssignmentID: t.AssignmentID, WriterID: t.WriterID, Fence: t.Fence, ControlVersion: t.ControlVersion, AuthorityGeneration: t.AuthorityGeneration, AuthorityEvidenceHash: t.WriterEvidenceHash}}
	if t.Plan.RequiredRole == "PLAYER" {
		a.RequiredRole = "PLAYER"
		a.InstanceID = t.Scope.InstanceID
		a.BranchID = t.Scope.BranchID
	}
	return a
}

// Commit uses the existing immutable Content RESULT, operation CAS and sole
// Commerce funding reducer. Caller holds one actual worker transaction.
func (s *ImageVideoExistingFunding) Commit(ctx context.Context, t domain.ImageVideoTask, asset domain.ImageVideoProducedAsset) (domain.ImageVideoFinancialTerminal, error) {
	var out domain.ImageVideoFinancialTerminal
	if s == nil || s.Sources == nil || s.Operations == nil {
		return out, domain.ErrImageVideoUnavailable
	}
	a := visualGenerationWorker(t, "result_prepare")
	g, e := s.Sources.LockGovernance(ctx, a, content.GenerationWriteLock)
	if e != nil {
		return out, e
	}
	var inputRef content.GenerationSourceReference
	if json.Unmarshal(t.Source.GenerationInputSource, &inputRef) != nil || inputRef.Validate() != nil {
		return out, domain.ErrImageVideoInvalid
	}
	resultID, e := newPublicID("perfresult")
	if e != nil {
		return out, e
	}
	sourceID, e := newPublicID("gensource")
	if e != nil {
		return out, e
	}
	prepared, e := s.Sources.PrepareSource(a, sourceID, t.Receipt.OperationID, content.GenerationResult, asset.CanonicalPayloadJSON, []content.GenerationDependencyReference{{Kind: "generation_source", Source: &inputRef}}, g.Revision)
	if e != nil {
		return out, e
	}
	result, e := s.Sources.Write(ctx, a, prepared)
	if e != nil {
		return out, e
	}
	input, e := s.Sources.Read(ctx, visualGenerationWorker(t, "worker_input"), inputRef)
	if e != nil {
		return out, e
	}
	iw, e := authorGenerationContentWitness(input)
	if e != nil {
		return out, e
	}
	rw, e := authorGenerationContentWitness(result)
	if e != nil {
		return out, e
	}
	ref := commerce.PerformanceGeneratedResultReference{ResultID: resultID, Kind: "media", Source: rw.Source, ContentHash: rw.Source.ContentHash, CanonicalBytes: rw.CanonicalBytes}
	manifest, e := commerce.PerformanceGenerationManifestHash(t.Receipt.OperationID, iw.Source, ref, rw.DependencyManifestHash)
	if e != nil {
		return out, fmt.Errorf("visual result manifest: %w", e)
	}
	worker := visualFinancialWorker(t)
	control, e := s.Operations.PrepareResult(ctx, worker, ref, manifest)
	if e != nil {
		return out, fmt.Errorf("visual result preparation: %w", e)
	}
	worker.ControlVersion = control.ControlVersion
	t.ControlVersion = control.ControlVersion
	input, e = s.Sources.Read(ctx, visualGenerationWorker(t, "worker_input"), inputRef)
	if e != nil {
		return out, e
	}
	result, e = s.Sources.Read(ctx, visualGenerationWorker(t, "worker_result"), result.Metadata.Reference)
	if e != nil {
		return out, e
	}
	iw, e = authorGenerationContentWitness(input)
	if e != nil {
		return out, e
	}
	rw, e = authorGenerationContentWitness(result)
	if e != nil {
		return out, e
	}
	p, e := s.Operations.PrepareTerminal(ctx, worker, commerce.ApprovedPerformanceTerminal{Kind: "committed", Input: iw, Result: &ref, ResultWitness: &rw, GenerationManifestHash: manifest, CanonicalResultJSON: asset.CanonicalPayloadJSON})
	if e != nil {
		return out, fmt.Errorf("visual terminal preparation: %w", e)
	}
	terminal, e := s.Operations.CommitPrepared(ctx, worker, p)
	if e != nil {
		return out, fmt.Errorf("visual terminal commit: %w", e)
	}
	var body struct{ Funding json.RawMessage }
	if json.Unmarshal(terminal.Body, &body) != nil {
		return out, ErrInconsistent
	}
	return domain.ImageVideoFinancialTerminal{Hash: terminal.Metadata.ContentHash, Funding: body.Funding, ResultSource: mustPolicyJSON(result.Metadata.Reference), ControlVersion: control.ControlVersion}, nil
}

// FinalizeCandidate performs registration, RESULT, settlement and stage adoption
// atomically. A local unknown COMMIT returns no asset and never erases its bytes.
func (s *ImageVideoExecutionService) FinalizeCandidate(ctx context.Context, t domain.ImageVideoTask, c ImageVideoProbedCandidate) (domain.ImageVideoProducedAsset, Knowledge, error) {
	var out domain.ImageVideoProducedAsset
	if e := s.ready(); e != nil {
		return out, KnownNotCommitted, e
	}
	if c.Intent.ProviderCallID != c.Stage.Identity.ProviderCallID || c.Stage.Identity.OperationID != t.Receipt.OperationID || c.Evidence.ContentHash != c.Stage.Object.ContentHash || c.Evidence.ByteSize != uint64(c.Stage.Object.Bytes) {
		return out, KnownNotCommitted, domain.ErrImageVideoConflict
	}
	// Re-read and decode the exact physical stage just before entering the commit.
	recovered, body, e := s.config.Stages.Recover(ctx, c.Stage.Identity, c.Evidence.MIME, c.Evidence.ContentHash, int64(c.Evidence.ByteSize))
	if e != nil {
		return out, KnownNotCommitted, e
	}
	proof, e := s.config.Stages.Probe(ctx, recovered, body, visualProbeBudget(t))
	for i := range body {
		body[i] = 0
	}
	if e != nil {
		return out, KnownNotCommitted, e
	}
	if !jsonEqual(mustPolicyJSON(proof), mustPolicyJSON(c.Evidence)) {
		return out, KnownNotCommitted, domain.ErrImageVideoConflict
	}
	assetID, e := newPublicID("asset")
	if e != nil {
		return out, KnownNotCommitted, e
	}
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		snap, e := s.config.Store.LockExecution(tx, t)
		if e != nil {
			return e
		}
		t = snap.Task
		if e = s.config.Funding.ReadWorkerCurrent(tx, t); e != nil {
			return e
		}
		current, e := s.config.Source.WorkerCurrent(tx, t)
		if e != nil {
			return e
		}
		if current.InputHash != c.Stage.Identity.InputHash || current.OutputRightsHash != c.Stage.Identity.OutputRightsHash {
			return domain.ErrImageVideoConflict
		}
		out = domain.ImageVideoProducedAsset{Reference: domain.ImageVideoAssetReference{Kind: "generated_visual", AssetID: assetID, AssetVersion: 1, OwnerScopeHash: t.Plan.OwnerScopeHash, ContentHash: proof.ContentHash}, ProviderCallID: c.Intent.ProviderCallID, StageJSON: mustPolicyJSON(recovered), ProbeJSON: mustPolicyJSON(proof), CreatedAt: snap.ClockAt}
		provenance := map[string]any{"kind": current.Kind, "sourceManifest": json.RawMessage(current.SourceManifest), "creatorLease": json.RawMessage(current.CreatorLease), "outputAudience": json.RawMessage(current.OutputAudience), "outputRightsHash": current.OutputRightsHash}
		provenanceHash, e := imageVideoObjectHash(provenance)
		if e != nil {
			return e
		}
		if provenanceHash != c.Stage.Identity.SourceHash {
			return domain.ErrImageVideoConflict
		}
		out.CanonicalPayloadJSON, e = canonical(mustPolicyJSON(map[string]any{"kind": "media", "asset": out.Reference, "provenance": provenance, "mimeType": proof.MIME, "width": proof.Width, "height": proof.Height, "frameCount": proof.Frames, "durationMs": proof.DurationMs, "byteSize": proof.ByteSize, "providerCallId": out.ProviderCallID, "requestHash": c.Stage.Identity.RequestHash}))
		if e != nil {
			return e
		}
		schema := "ImageVideoAuthorPerformanceAuthorResultPayloadV1V2"
		if t.Plan.RequiredRole == "PLAYER" {
			schema = "ImageVideoPlayerPerformanceAuthorResultPayloadV1V2"
		}
		if s.config.Validator.Validate("#/$defs/"+schema, out.CanonicalPayloadJSON) != nil {
			return domain.ErrImageVideoInvalid
		}
		if e = s.config.Store.RegisterProducedAsset(tx, t, out); e != nil {
			return e
		}
		terminal, e := s.config.Funding.Commit(tx, t, out)
		if e != nil {
			return e
		}
		out.ResultSourceJSON = terminal.ResultSource
		out.TerminalHash = terminal.Hash
		out.FundingJSON = terminal.Funding
		return s.config.Store.CompleteProducedAsset(tx, t, out, terminal.ControlVersion)
	})
	if e != nil || k != Committed {
		return domain.ImageVideoProducedAsset{}, k, e
	}
	return out, k, nil
}
