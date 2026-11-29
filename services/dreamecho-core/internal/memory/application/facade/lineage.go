package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type LineagePlanIdentity = domain.LineagePlanIdentity
type LineagePlan = domain.LineagePlan
type LineageReservation = domain.LineageReservation
type LineageCloseCommand = domain.LineageCloseCommand

var ErrLineageCapacity = domain.ErrLineageCapacity

func validLineageIdentity(i LineagePlanIdentity) bool {
	return typedID(i.TurnID, "turn") && typedID(i.RunID, "run") && typedID(i.CommitKey, "commit") && i.Fence > 0 && i.Fence <= 9007199254740991 && i.AuthorityGeneration > 0 && i.AuthorityGeneration <= 9007199254740991 && i.PlanRevision == 1
}

func (s *Service) ReserveLineage(ctx context.Context, scope Scope, plan LineagePlan) (LineageReservation, error) {
	if !s.ready(scope) {
		return LineageReservation{}, ErrInvalid
	}
	repository, ok := s.repository.(ports.LineageRepository)
	if !s.ready(scope) || !ok || !validLineageIdentity(plan.Identity) || !typedID(plan.CandidateSourceID, "source") || !typedID(plan.DeliverySourceID, "source") || plan.CandidateSourceID == plan.DeliverySourceID || !digest.MatchString(plan.ContextBindingHash) || len(plan.Sources) < 1 || len(plan.Sources) > 256 {
		return LineageReservation{}, ErrInvalid
	}
	seen := map[string]bool{}
	for _, ref := range plan.Sources {
		if !typedID(ref.SourceID, "source") || ref.SourceID == plan.CandidateSourceID || ref.SourceID == plan.DeliverySourceID || seen[ref.SourceID] || ref.SourceRevision == 0 || ref.SourceRevision > 9007199254740991 || !digest.MatchString(ref.ContentHash) {
			return LineageReservation{}, ErrInvalid
		}
		seen[ref.SourceID] = true
	}
	return repository.ReserveLineage(ctx, scope, plan)
}

func (s *Service) InspectLineage(ctx context.Context, scope Scope, identity LineagePlanIdentity) (LineageReservation, error) {
	if !s.ready(scope) {
		return LineageReservation{}, ErrInvalid
	}
	repository, ok := s.repository.(ports.LineageRepository)
	if !s.ready(scope) || !ok || !validLineageIdentity(identity) {
		return LineageReservation{}, ErrInvalid
	}
	return repository.InspectLineage(ctx, scope, identity)
}

func (s *Service) CloseLineage(ctx context.Context, scope Scope, command LineageCloseCommand) error {
	if !s.ready(scope) {
		return ErrInvalid
	}
	repository, ok := s.repository.(ports.LineageRepository)
	if !s.ready(scope) || !ok || !validLineageIdentity(command.Identity) || (command.Outcome != "COMMITTED" && command.Outcome != "ABORTED") {
		return ErrInvalid
	}
	return repository.CloseLineage(ctx, scope, command)
}
