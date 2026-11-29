package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type ActorPublicDeclassification = domain.ActorPublicDeclassification
type ActorPrivateContextCommand = domain.ActorPrivateContextCommand

func (s *Service) LockActorPrivatePlanningGovernance(ctx context.Context, scope Scope, actor, release string) (domain.Governance, error) {
	if !s.ready(scope) || !typedID(actor, "character") || !digest.MatchString(release) {
		return domain.Governance{}, ErrBlocked
	}
	r, ok := s.repository.(ports.ActorPrivatePlanningRepository)
	if !ok {
		return domain.Governance{}, ErrBlocked
	}
	return r.LockActorPrivatePlanningGovernance(ctx, scope, actor, release)
}

func (s *Service) CompileActorPrivatePlanning(ctx context.Context, scope Scope, c ActorPrivateContextCommand) (CompiledContext, error) {
	if !s.ready(scope) {
		return CompiledContext{}, ErrBlocked
	}
	r, ok := s.repository.(ports.ActorPrivatePlanningRepository)
	if !ok || !s.ready(scope) || c.Compile.Role != "actor" || c.Compile.Projection != "private" || c.Compile.Purpose != "character_response" || !typedID(c.Compile.ObserverID, "character") || !digest.MatchString(c.ReleaseHash) {
		return CompiledContext{}, ErrBlocked
	}
	return r.CompileActorPrivatePlanning(ctx, scope, c)
}
func (s *Service) SealActorPublicDeclassification(ctx context.Context, scope Scope, c ActorPublicDeclassification) (SourceRef, error) {
	if !s.ready(scope) {
		return SourceRef{}, ErrBlocked
	}
	r, ok := s.repository.(ports.ActorPrivatePlanningRepository)
	if !ok || !s.ready(scope) || !typedID(c.ActorCharacterID, "character") || !typedID(c.CertificateID, "publiccert") || !typedID(c.PublicSourceID, "source") || len(c.ErasureDependencies) > 256 || c.ExpiresAt.IsZero() {
		return SourceRef{}, ErrBlocked
	}
	return r.SealActorPublicDeclassification(ctx, scope, c)
}
func (s *Service) ReadActorPublicDeclassification(ctx context.Context, scope Scope, id string) (SourceContent, error) {
	if !s.ready(scope) {
		return SourceContent{}, ErrBlocked
	}
	r, ok := s.repository.(ports.ActorPrivatePlanningRepository)
	if !ok || !s.ready(scope) || !typedID(id, "publiccert") {
		return SourceContent{}, ErrBlocked
	}
	return r.ReadActorPublicDeclassification(ctx, scope, id)
}
