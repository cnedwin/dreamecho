package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

// Independent proof never calls a provider generation/job endpoint. Failures
// leave the original unknown, with its liability and physical occupancy held.
func (s *ImageVideoExecutionService) resolveVisualExecution(ctx context.Context, t domain.ImageVideoTask, call string) error {
	store, ok := s.config.Store.(ports.CapabilityExecutionResolutionStore)
	if !ok || s.config.ResolutionReader == nil {
		return domain.ErrCapabilityFallbackUnproven
	}
	var lookup domain.CapabilityExecutionResolutionLookup
	_, e := s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		var e error
		lookup, e = store.ReadResolutionLookup(tx, t.Scope, call)
		return e
	})
	if e != nil {
		return e
	}
	raw, e := s.config.ResolutionReader.LookupExecutionResolution(ctx, lookup)
	if e != nil {
		return e
	}
	verified, e := domain.VerifyCapabilityExecutionResolution(s.config.Validator, canonical, raw, lookup.Authority, lookup.Binding, s.config.Now().UTC())
	if e != nil {
		return e
	}
	_, e = s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		current, e := store.ReadResolutionLookup(tx, t.Scope, call)
		if e != nil {
			return e
		}
		verified, e = domain.VerifyCapabilityExecutionResolution(s.config.Validator, canonical, raw, current.Authority, current.Binding, s.config.Now().UTC())
		if e != nil {
			return e
		}
		return store.RecordExecutionResolution(tx, t.Scope, verified)
	})
	return e
}
