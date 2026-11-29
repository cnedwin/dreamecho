package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// ResolveActorPrivateOriginal is an internal bodyless recovery entry for a lost
// worker process. It obtains only an evidence context for the original assigned
// job. It never returns WorkerCapability, claims/renews a job, remints a dispatch
// permit, changes a fence, invokes a model, or refunds a turn on its own.
// Root's original-inspection worker may call this with a reviewed audit reader.
func (w *WorkerService) ResolveActorPrivateOriginal(ctx context.Context, locator WorkerLocator, call string, reader ActorPrivateResolutionReader, validator CanonicalValidator) (Knowledge, error) {
	if w == nil || w.execution == nil || !domain.ValidPerformancePolicyID(call, "providercall") {
		return KnownNotCommitted, domain.ErrActorPrivateUnavailable
	}
	witness, e := w.witness(ctx, locator.Scope)
	if e != nil {
		return KnownNotCommitted, e
	}
	var original WorkerJob
	k, e := w.config.BaseUnitOfWork.Within(ctx, locator.Scope, func(tx context.Context) error {
		var e error
		original, e = w.store.GetJob(tx, locator.Scope, locator.Identity, locator.JobID)
		if e != nil {
			return e
		}
		if original.ServiceLogin != witness.ServiceLogin || !original.ServiceActive || !original.HasConsumedDispatch {
			return ErrAuthority
		}
		return nil
	})
	if k == Reconciling || e != nil {
		return k, e
	}
	evidence := context.WithValue(ctx, workerContextKey{}, workerContext{token: &workerToken{owner: w, job: original}, mode: "evidence"})
	return w.execution.ResolveActorPrivateDispatch(evidence, locator.Scope, Identity(locator.Identity), call, reader, validator)
}
