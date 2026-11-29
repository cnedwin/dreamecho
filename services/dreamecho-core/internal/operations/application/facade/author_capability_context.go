package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"errors"
	"time"
)

type authorCapabilitySource struct {
	Task                 domain.AuthorExecutionTask
	CanonicalTaskJSON    []byte
	CanonicalContextJSON []byte
	ManifestHash         string
	TargetField          string
	ClockAt              time.Time
}

// Reuses the complete governed source read set and original claimed lease.
// No synthetic handler is invoked and no LOCAL execution event is appended.
func (s *AuthorExecutionService) authorCapabilitySourceInTransaction(tx context.Context, lease domain.AuthorExecutionLease) (authorCapabilitySource, error) {
	empty := authorCapabilitySource{}
	_, proof, identity, now, e := s.verifyWriterInTransaction(tx, lease.Scope, true)
	if e != nil {
		return empty, e
	}
	before, e := s.config.Store.ReadTask(tx, lease.AuthorExecutionLocator)
	if e != nil {
		return empty, e
	}
	if !authorTaskMetadata(before, lease.AuthorExecutionLocator) || identity != lease.AuthorityIdentityHash || proof.Generation != lease.AuthorityGeneration || !authorCapabilityCanProject(before, lease, now) {
		return empty, domain.ErrAuthorExecutionConflict
	}
	service, e := s.config.Store.ReadService(tx, before.ServiceKey, before.Scope.Region, before.ServiceVersion)
	if e != nil {
		return empty, e
	}
	desc := s.config.Handler.Describe()
	if !service.Active || service.AuthorizationVersion != lease.ServiceAuthorizationVersion || service.HandlerVersion != desc.HandlerVersion || service.RecipeVersion != desc.RecipeVersion || service.ConfigurationHash != before.ConfigurationHash || string(service.CanonicalConfigurationJSON) != string(before.CanonicalConfigurationJSON) {
		return empty, domain.ErrAuthorExecutionConflict
	}
	if e = s.config.Store.BindClaim(tx, lease); e != nil {
		return empty, e
	}
	actor := authorExecutionActor(before)
	sourceActor := authorExecutionSourceActor(before, actor, "worker_input")
	// Take EXCLUSIVE up front: RESULT writes later reenter these exact held
	// locks, never upgrade SHARED governance after obtaining op/task controls.
	governance, e := s.config.Content.LockGovernance(tx, sourceActor, content.GenerationWriteLock)
	if e != nil {
		return empty, e
	}
	task, e := s.config.Store.LockTask(tx, lease.AuthorExecutionLocator)
	if e != nil {
		return empty, e
	}
	now, e = s.config.Store.ReadClock(tx)
	if e != nil {
		return empty, e
	}
	if !authorTaskMetadata(task, lease.AuthorExecutionLocator) || !authorCapabilityCanProject(task, lease, now) {
		return empty, domain.ErrAuthorExecutionConflict
	}
	actor = authorExecutionActor(task)
	sourceActor = authorExecutionSourceActor(task, actor, "worker_input")
	current, e := s.config.Commerce.ReadWorkerCurrent(tx, actor, task.OperationID)
	if e != nil {
		return empty, e
	}
	if current.Terminal != nil || current.Admission.AdmissionHash != task.AdmissionHash || current.Admission.BindingHash != task.AdmissionRequestFingerprint || current.Control.Status != "accepted" && current.Control.Status != "running" {
		return empty, domain.ErrAuthorExecutionConflict
	}
	accepted := current.Admission.Write.Admission.Body
	inputRef := authorSourceRef(accepted.InputSource)
	input, e := s.config.Content.Read(tx, sourceActor, inputRef)
	if e != nil {
		return empty, e
	}
	if input.ResolvedState == content.GenerationErased {
		return empty, domain.ErrRoutingSourceErased
	}
	if input.Metadata.Kind != content.GenerationInput || input.Metadata.OperationID != task.OperationID || input.CurrentGovernanceEpoch != governance.Revision || input.Metadata.Reference != inputRef || domain.PerformancePolicyRawHash(input.CanonicalBody) != accepted.Binding.Task.InputHash {
		return empty, domain.ErrAuthorExecutionConflict
	}
	query, locale, e := authorGenerationEditorProjection(accepted.Binding.Task.Purpose, accepted.Binding.Task.Selection.Capability)
	if e != nil {
		return empty, e
	}
	query.OwnInput = &inputRef
	baseline, e := s.config.EditorProjection.Read(tx, sourceActor, query)
	if errors.Is(e, content.ErrGenerationSourceErased) {
		return empty, domain.ErrRoutingSourceErased
	}
	if e != nil {
		return empty, e
	}
	if baseline.CurrentGovernanceEpoch != governance.Revision {
		return empty, domain.ErrAuthorExecutionConflict
	}
	var typedInput commerce.PerformanceAuthorInstructionInput
	if json.Unmarshal(input.CanonicalBody, &typedInput) != nil || typedInput.ReferenceSources == nil {
		return empty, domain.ErrAuthorExecutionInvalid
	}
	refs := make([]AuthorDirectReference, 0, len(typedInput.ReferenceSources))
	for _, reference := range typedInput.ReferenceSources {
		r, e := s.config.Content.Read(tx, authorExecutionSourceActor(task, actor, "worker_reference"), authorSourceRef(reference))
		if e != nil {
			return empty, e
		}
		if r.ResolvedState == content.GenerationErased {
			return empty, domain.ErrRoutingSourceErased
		}
		if r.CurrentGovernanceEpoch != governance.Revision {
			return empty, domain.ErrAuthorExecutionConflict
		}
		refs = append(refs, AuthorDirectReference{Source: reference, Kind: r.Metadata.Kind, CanonicalPayloadJSON: append([]byte{}, r.CanonicalBody...)})
	}
	pure, raw, contextHash, e := compileAuthorContext(s.config.Validator, AuthorExecutionPreflightRequest{Scope: task.Scope, Capability: accepted.Binding.Task.Selection.Capability, OfferKey: accepted.Binding.Task.Selection.OfferKey, CanonicalInputJSON: input.CanonicalBody, DirectReferences: refs, EditorBaseline: AuthorEditorBaseline{Source: baseline.Source, ProjectionKind: baseline.ProjectionKind, CanonicalFieldsJSON: baseline.CanonicalFieldsJSON}, Locale: locale, CanonicalParametersJSON: accepted.Binding.Task.Parameters}, desc, task.ConfigurationHash)
	if e != nil {
		return empty, e
	}
	recipe, e := authorExecutionContextRecipe(pure, accepted.Binding.Task.Selection.OfferKey, desc.HandlerVersion)
	if e != nil {
		return empty, e
	}
	if contextHash != task.ContextHash || uint64(len(raw)) != task.ContextCanonicalBytes || string(recipe) != string(task.CanonicalContextRecipeJSON) || !authorExecutionParametersSupported(task.CanonicalConfigurationJSON, accepted.Binding.Task.Selection.OfferKey, pure.Capability, pure.CanonicalParametersJSON) {
		return empty, domain.ErrAuthorExecutionConflict
	}

	target := "publicDescription"
	if pure.EditorBaseline.ProjectionKind == "world_synopsis_v1" {
		target = "synopsis"
	} else if pure.Capability == "ugc_tags" {
		target = "tags"
	}
	taskJSON, e := canonical(mustPolicyJSON(accepted.Binding.Task))
	if e != nil {
		return empty, e
	}
	return authorCapabilitySource{Task: domain.CloneAuthorExecutionTask(task), CanonicalTaskJSON: taskJSON, CanonicalContextJSON: append([]byte{}, raw...), ManifestHash: input.Metadata.DependencyManifestHash, TargetField: target, ClockAt: now}, nil
}

// This predicate authorizes only rebuilding current governed source projection.
// New sends still require a fresh bounded, durable capability consumption.
func authorCapabilityCanProject(t domain.AuthorExecutionTask, l domain.AuthorExecutionLease, now time.Time) bool {
	return domain.ValidateAuthorExecutionTask(t) == nil && !now.IsZero() && t.State == "LEASED" && t.TerminalHash == nil && !t.HasPrepared && t.LocalAuthorizationHash == nil && t.ServiceActive && t.LeaseEpoch > 0 && t.TaskVersion > 0 && t.CurrentServiceAuthorizationVersion == t.LeaseServiceAuthorizationVersion && now.Before(t.LeaseUntil) && now.Before(t.DeadlineAt) && domain.AuthorExecutionLeaseMatches(t, l)
}
