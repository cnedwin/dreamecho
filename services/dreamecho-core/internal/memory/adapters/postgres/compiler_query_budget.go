package postgres

import (
	"context"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
)

const (
	optionalContextQueries         = domain.ContextOptionalQueries
	optionalContextAdmissionWindow = domain.ContextQueryAdmissionMilliseconds * time.Millisecond
	maxEvidenceGroupSources        = domain.ContextGroupSourceLimit
)

// Only complete authorized groups leave this function. A budget interruption
// cannot leak a partially checked correction, restriction, or source identity.
// No positive/negative permission result is cached across time or observers.
func (r *Repository) compileGroupRefs(ctx context.Context, s domain.Scope, c domain.CompileCommand, g domain.Governance, group domain.EvidenceGroup, recent bool) (map[string]domain.SourceRef, bool, error) {
	refs := map[string]domain.SourceRef{}
	wanted := map[string]domain.SourceRef{}
	for _, component := range components(group.Components) {
		prior, found := wanted[component.Source.SourceID]
		if found && (prior.ContentHash != component.Source.ContentHash || prior.SourceRevision != component.Source.SourceRevision) {
			return nil, false, domain.ErrConflict
		}
		wanted[component.Source.SourceID] = component.Source
	}
	if len(wanted) > maxEvidenceGroupSources {
		return nil, false, nil
	}
	for _, component := range components(group.Components) {
		if _, found := refs[component.Source.SourceID]; found {
			continue
		}
		ref, err := r.readSource(ctx, s, component.Source.SourceID, g.Revision)
		if err != nil {
			if err == domain.ErrNotFound {
				return nil, false, nil
			}
			return nil, false, err
		}
		if ref.ContentHash != component.Source.ContentHash || ref.SourceRevision != component.Source.SourceRevision {
			return nil, false, domain.ErrConflict
		}
		var allowed bool
		if recent {
			allowed, err = r.recentContextEligible(ctx, s, ref, c)
		} else {
			allowed, err = r.eligible(ctx, s, ref, c)
		}
		if err != nil || !allowed {
			return nil, false, err
		}
		refs[ref.SourceID] = ref
	}
	return refs, true, nil
}

func optionalContextQueryScope(ctx context.Context) (context.Context, error) {
	return platform.WithQueryBudget(ctx, optionalContextQueries, optionalContextAdmissionWindow)
}
