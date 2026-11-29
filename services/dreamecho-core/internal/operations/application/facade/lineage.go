package facade

import (
	"context"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"errors"
)

func lineageIdentity(id Identity, t interaction.ControlSnapshot) memory.LineagePlanIdentity {
	return memory.LineagePlanIdentity{TurnID: id.TurnID, RunID: id.RunID, CommitKey: id.CommitKey, Fence: t.Fence, AuthorityGeneration: t.AuthorityGeneration, PlanRevision: 1}
}

func sameLineageSources(a, b []memory.SourceRef) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]memory.SourceRef, len(a))
	for _, source := range a {
		if _, exists := seen[source.SourceID]; exists {
			return false
		}
		seen[source.SourceID] = source
	}
	for _, source := range b {
		if old, exists := seen[source.SourceID]; !exists || old != source {
			return false
		}
		delete(seen, source.SourceID)
	}
	return len(seen) == 0
}

// D0/component transactions predate paid-engine lineage plans. An absent plan
// is permitted for those internal paths; an existing plan can never be ignored
// or rebound to a different prepared source, context or delivery artifact.
func (s *Service) readLineage(ctx context.Context, v Scope, id Identity, t interaction.ControlSnapshot) (*memory.LineageReservation, error) {
	plan, err := s.config.Memory.InspectLineage(ctx, memoryScope(v), lineageIdentity(id, t))
	if errors.Is(err, memory.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if plan.State != "ACTIVE" || plan.Identity != lineageIdentity(id, t) {
		return nil, ErrConflict
	}
	return &plan, nil
}

func (s *Service) closeLineage(ctx context.Context, v Scope, id Identity, before interaction.ControlSnapshot, outcome string) error {
	plan, err := s.readLineage(ctx, v, id, before)
	if err != nil || plan == nil {
		return err
	}
	return s.config.Memory.CloseLineage(ctx, memoryScope(v), memory.LineageCloseCommand{Identity: plan.Identity, Outcome: outcome})
}
