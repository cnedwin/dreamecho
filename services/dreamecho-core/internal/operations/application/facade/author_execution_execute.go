package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"errors"
)

func authorExecutionSourceActor(task domain.AuthorExecutionTask, actor commerce.PerformanceTerminalActor, purpose string) content.GenerationSourceActor {
	return content.GenerationSourceActor{Scope: content.Scope{TenantID: task.Scope.TenantID, PrincipalID: task.Scope.PrincipalID, Region: task.Scope.Region}, Purpose: purpose, Worker: &content.GenerationWorkerWitness{OperationID: task.OperationID, WorkerID: actor.WorkerID, AssignmentID: actor.AssignmentID, WriterID: actor.WriterID, ServiceLogin: actor.AssignedServiceLogin, Fence: actor.Fence, ControlVersion: actor.ControlVersion, AuthorityGeneration: actor.AuthorityGeneration, AuthorityEvidenceHash: actor.WriterEvidenceHash}}
}
func authorSourceRef(v commerce.PerformanceGenerationSourceReference) content.GenerationSourceReference {
	return content.GenerationSourceReference{OwnerScopeHash: v.OwnerScopeHash, SourceID: v.SourceID, SourceRevision: v.SourceRevision, ContentHash: v.ContentHash}
}
func authorExecutionBindingHash(task domain.AuthorExecutionTask, lease domain.AuthorExecutionLease, kind string, resultHash, terminalHash *string) (string, error) {
	return canonicalHash(mustPolicyJSON(map[string]any{"kind": "dreamecho.author.execution.binding.v1", "eventKind": kind, "taskId": task.TaskID, "operationId": task.OperationID, "admissionHash": task.AdmissionHash, "admissionRequestFingerprint": task.AdmissionRequestFingerprint, "taskHash": task.TaskHash, "contextHash": task.ContextHash, "contextCanonicalBytes": task.ContextCanonicalBytes, "configurationHash": task.ConfigurationHash, "serviceKey": task.ServiceKey, "serviceVersion": task.ServiceVersion, "lease": lease, "writerEvidenceHash": task.WriterEvidenceHash, "resultHash": resultHash, "terminalHash": terminalHash}))
}
func authorExecutionResultSupported(v AuthorExecutionValidator, capability string, parameters, payload []byte) bool {
	if !authorShape(v, "PerformanceAuthorResultPayloadV1", payload, 1048576) {
		return false
	}
	var body struct {
		Kind string
		Tags []string
	}
	var params struct {
		Kind    string
		MaxTags uint64
	}
	if json.Unmarshal(payload, &body) != nil || json.Unmarshal(parameters, &params) != nil {
		return false
	}
	if capability == "ugc_text" {
		return params.Kind == "text" && body.Kind == "text"
	}
	return capability == "ugc_tags" && params.Kind == "tags" && body.Kind == "tags" && params.MaxTags >= 1 && params.MaxTags <= 16 && uint64(len(body.Tags)) <= params.MaxTags
}

// ExecuteLocal is deliberately one short transaction. Its reversible pure
// computation has no supplier send; RESULT, preparation, financial terminal,
// local completion and task DONE are either all committed or all rolled back.
// A lost COMMIT reply returns UNKNOWN without another transaction or body.
func (s *AuthorExecutionService) ExecuteLocal(ctx context.Context, cap *AuthorExecutionCapability) (AuthorExecutionPhaseResult, error) {
	out := AuthorExecutionPhaseResult{Knowledge: domain.KnownNotCommitted}
	token, e := s.token(cap)
	if e != nil {
		return out, e
	}
	if !token.started.CompareAndSwap(false, true) {
		return out, domain.ErrAuthorExecutionConflict
	}
	lease := token.lease
	k, e := s.config.BaseUnitOfWork.Within(ctx, lease.Scope, func(tx context.Context) error {
		_, proof, identity, now, e := s.verifyWriterInTransaction(tx, lease.Scope, true)
		if e != nil {
			return e
		}
		before, e := s.config.Store.ReadTask(tx, lease.AuthorExecutionLocator)
		if e != nil {
			return e
		}
		if !authorTaskMetadata(before, lease.AuthorExecutionLocator) || identity != lease.AuthorityIdentityHash || proof.Generation != lease.AuthorityGeneration || !domain.AuthorExecutionCanCompute(before, lease, now) {
			return domain.ErrAuthorExecutionConflict
		}
		service, e := s.config.Store.ReadService(tx, before.ServiceKey, before.Scope.Region, before.ServiceVersion)
		if e != nil {
			return e
		}
		desc := s.config.Handler.Describe()
		if !service.Active || service.AuthorizationVersion != lease.ServiceAuthorizationVersion || service.HandlerVersion != desc.HandlerVersion || service.RecipeVersion != desc.RecipeVersion || service.ConfigurationHash != before.ConfigurationHash || string(service.CanonicalConfigurationJSON) != string(before.CanonicalConfigurationJSON) {
			return domain.ErrAuthorExecutionConflict
		}
		if e = s.config.Store.BindClaim(tx, lease); e != nil {
			return e
		}
		actor := authorExecutionActor(before)
		sourceActor := authorExecutionSourceActor(before, actor, "worker_input")
		// Take EXCLUSIVE up front: RESULT writes later reenter these exact held
		// locks, never upgrade SHARED governance after obtaining op/task controls.
		governance, e := s.config.Content.LockGovernance(tx, sourceActor, content.GenerationWriteLock)
		if e != nil {
			return e
		}
		task, e := s.config.Store.LockTask(tx, lease.AuthorExecutionLocator)
		if e != nil {
			return e
		}
		now, e = s.config.Store.ReadClock(tx)
		if e != nil {
			return e
		}
		if !authorTaskMetadata(task, lease.AuthorExecutionLocator) || !domain.AuthorExecutionCanCompute(task, lease, now) {
			return domain.ErrAuthorExecutionConflict
		}
		actor = authorExecutionActor(task)
		sourceActor = authorExecutionSourceActor(task, actor, "worker_input")
		current, e := s.config.Commerce.ReadWorkerCurrent(tx, actor, task.OperationID)
		if e != nil {
			return e
		}
		if current.Terminal != nil || current.Admission.AdmissionHash != task.AdmissionHash || current.Admission.BindingHash != task.AdmissionRequestFingerprint || current.Control.Status != "accepted" && current.Control.Status != "running" {
			return domain.ErrAuthorExecutionConflict
		}
		accepted := current.Admission.Write.Admission.Body
		inputRef := authorSourceRef(accepted.InputSource)
		input, e := s.config.Content.Read(tx, sourceActor, inputRef)
		if e != nil {
			return e
		}
		if input.ResolvedState == content.GenerationErased {
			closed, e := s.closeNegativeInTransaction(tx, task, "source_unavailable")
			if e == nil {
				out = closed
			}
			return e
		}
		if input.Metadata.Kind != content.GenerationInput || input.Metadata.OperationID != task.OperationID || input.CurrentGovernanceEpoch != governance.Revision || input.Metadata.Reference != inputRef || domain.PerformancePolicyRawHash(input.CanonicalBody) != accepted.Binding.Task.InputHash {
			return domain.ErrAuthorExecutionConflict
		}
		query, locale, e := authorGenerationEditorProjection(accepted.Binding.Task.Purpose, accepted.Binding.Task.Selection.Capability)
		if e != nil {
			return e
		}
		query.OwnInput = &inputRef
		baseline, e := s.config.EditorProjection.Read(tx, sourceActor, query)
		if errors.Is(e, content.ErrGenerationSourceErased) {
			closed, closeErr := s.closeNegativeInTransaction(tx, task, "source_unavailable")
			if closeErr == nil {
				out = closed
			}
			return closeErr
		}
		if e != nil {
			return e
		}
		if baseline.CurrentGovernanceEpoch != governance.Revision {
			return domain.ErrAuthorExecutionConflict
		}
		var typedInput commerce.PerformanceAuthorInstructionInput
		if json.Unmarshal(input.CanonicalBody, &typedInput) != nil || typedInput.ReferenceSources == nil {
			return domain.ErrAuthorExecutionInvalid
		}
		refs := make([]AuthorDirectReference, 0, len(typedInput.ReferenceSources))
		for _, reference := range typedInput.ReferenceSources {
			r, e := s.config.Content.Read(tx, authorExecutionSourceActor(task, actor, "worker_reference"), authorSourceRef(reference))
			if e != nil {
				return e
			}
			if r.ResolvedState == content.GenerationErased {
				closed, e := s.closeNegativeInTransaction(tx, task, "source_unavailable")
				if e == nil {
					out = closed
				}
				return e
			}
			if r.CurrentGovernanceEpoch != governance.Revision {
				return domain.ErrAuthorExecutionConflict
			}
			refs = append(refs, AuthorDirectReference{Source: reference, Kind: r.Metadata.Kind, CanonicalPayloadJSON: append([]byte{}, r.CanonicalBody...)})
		}
		pure, raw, contextHash, e := compileAuthorContext(s.config.Validator, AuthorExecutionPreflightRequest{Scope: task.Scope, Capability: accepted.Binding.Task.Selection.Capability, OfferKey: accepted.Binding.Task.Selection.OfferKey, CanonicalInputJSON: input.CanonicalBody, DirectReferences: refs, EditorBaseline: AuthorEditorBaseline{Source: baseline.Source, ProjectionKind: baseline.ProjectionKind, CanonicalFieldsJSON: baseline.CanonicalFieldsJSON}, Locale: locale, CanonicalParametersJSON: accepted.Binding.Task.Parameters}, desc, task.ConfigurationHash)
		if e != nil {
			return e
		}
		recipe, e := authorExecutionContextRecipe(pure, accepted.Binding.Task.Selection.OfferKey, desc.HandlerVersion)
		if e != nil {
			return e
		}
		if contextHash != task.ContextHash || uint64(len(raw)) != task.ContextCanonicalBytes || string(recipe) != string(task.CanonicalContextRecipeJSON) || !authorExecutionParametersSupported(task.CanonicalConfigurationJSON, accepted.Binding.Task.Selection.OfferKey, pure.Capability, pure.CanonicalParametersJSON) {
			return domain.ErrAuthorExecutionConflict
		}
		authorizationHash, e := authorExecutionBindingHash(task, lease, "LOCAL_AUTHORIZED", nil, nil)
		if e != nil {
			return e
		}
		eventID, e := newPublicID("operation")
		if e != nil {
			return e
		}
		if e = s.config.Store.AppendLocalEvent(tx, domain.AuthorExecutionLocalEvent{Lease: lease, EventID: eventID, Kind: "LOCAL_AUTHORIZED", BindingHash: authorizationHash, ContextHash: contextHash, ContextCanonicalBytes: uint64(len(raw))}); e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		result, e := s.config.Handler.Generate(cloneAuthorContext(pure))
		if e != nil {
			return e
		}
		if !authorExecutionResultSupported(s.config.Validator, pure.Capability, pure.CanonicalParametersJSON, result.CanonicalPayloadJSON) {
			return domain.ErrAuthorExecutionInvalid
		}
		resultSourceID, e := newPublicID("gensource")
		if e != nil {
			return e
		}
		resultID, e := newPublicID("perfresult")
		if e != nil {
			return e
		}
		resultActor := authorExecutionSourceActor(task, actor, "result_prepare")
		write, e := s.config.Content.PrepareSource(resultActor, resultSourceID, task.OperationID, content.GenerationResult, result.CanonicalPayloadJSON, []content.GenerationDependencyReference{{Kind: "generation_source", Source: &inputRef}}, governance.Revision)
		if e != nil {
			return e
		}
		record, e := s.config.Content.Write(tx, resultActor, write)
		if e != nil {
			return e
		}
		var payloadKind struct{ Kind string }
		if json.Unmarshal(result.CanonicalPayloadJSON, &payloadKind) != nil {
			return domain.ErrAuthorExecutionInvalid
		}
		resultRef := commerce.PerformanceGeneratedResultReference{ResultID: resultID, Kind: payloadKind.Kind, Source: commerce.PerformanceGenerationSourceReference{OwnerScopeHash: record.Metadata.Reference.OwnerScopeHash, SourceID: record.Metadata.Reference.SourceID, SourceRevision: record.Metadata.Reference.SourceRevision, ContentHash: record.Metadata.Reference.ContentHash}, ContentHash: record.Metadata.Reference.ContentHash, CanonicalBytes: record.Metadata.CanonicalBytes}
		manifest, e := commerce.PerformanceGenerationManifestHash(task.OperationID, accepted.InputSource, resultRef, record.Metadata.DependencyManifestHash)
		if e != nil {
			return e
		}
		prepared, e := s.config.Commerce.PrepareResult(tx, actor, resultRef, manifest)
		if e != nil {
			return e
		}
		actor.ControlVersion = prepared.ControlVersion
		// These are reentries of the EXCLUSIVE governance retained above. Read
		// current certificates after our own RESULT advanced the owner epoch.
		input, e = s.config.Content.Read(tx, authorExecutionSourceActor(task, actor, "worker_input"), inputRef)
		if e != nil {
			return e
		}
		record, e = s.config.Content.Read(tx, authorExecutionSourceActor(task, actor, "worker_result"), authorSourceRef(resultRef.Source))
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
		terminal, e := s.config.Commerce.ApplyTerminal(tx, actor, commerce.ApprovedPerformanceTerminal{Kind: "committed", Input: iw, Result: &resultRef, ResultWitness: &rw, GenerationManifestHash: manifest, CanonicalResultJSON: result.CanonicalPayloadJSON})
		if e != nil {
			return e
		}
		resultHash, terminalHash := resultRef.ContentHash, terminal.Metadata.ContentHash
		completionHash, e := authorExecutionBindingHash(task, lease, "LOCAL_COMPLETED", &resultHash, &terminalHash)
		if e != nil {
			return e
		}
		completionID, e := newPublicID("operation")
		if e != nil {
			return e
		}
		if e = s.config.Store.AppendLocalEvent(tx, domain.AuthorExecutionLocalEvent{Lease: lease, EventID: completionID, Kind: "LOCAL_COMPLETED", BindingHash: completionHash, ContextHash: contextHash, ContextCanonicalBytes: uint64(len(raw)), ResultHash: &resultHash, TerminalHash: &terminalHash}); e != nil {
			return e
		}
		done, e := s.config.Store.FinishTask(tx, domain.AuthorExecutionCompletion{AuthorExecutionLocator: task.AuthorExecutionLocator, ExpectedTaskVersion: task.TaskVersion, Lease: &lease, TerminalHash: terminalHash, LocalAuthorizationHash: &authorizationHash, LocalCompletionHash: &completionHash})
		if e != nil {
			return e
		}
		if done.State != "DONE" || done.TerminalHash == nil || *done.TerminalHash != terminalHash || done.AuthorExecutionLocator != task.AuthorExecutionLocator {
			return domain.ErrAuthorExecutionConflict
		}
		_, after, afterIdentity, at, e := s.verifyWriterInTransaction(tx, lease.Scope, false)
		if e != nil {
			return e
		}
		if after.Generation != proof.Generation || afterIdentity != identity || !at.Before(lease.LeaseUntil) || !at.Before(task.DeadlineAt) {
			return domain.ErrAuthorExecutionConflict
		}
		out.Task = domain.CloneAuthorExecutionTask(done)
		out.Terminal = &terminal
		return nil
	})
	out.Knowledge = k
	if k != domain.Committed {
		out.Task = domain.AuthorExecutionTask{}
		out.Terminal = nil
	}
	return out, e
}
