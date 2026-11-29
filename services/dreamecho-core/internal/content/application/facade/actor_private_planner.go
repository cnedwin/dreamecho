package facade

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"encoding/json"
)

type ActorPrivateConfigurationCommand = domain.ActorPrivateConfigurationCommand
type actorPrivateConfigurationStore interface {
	SaveActorPrivateConfiguration(context.Context, domain.Scope, domain.ActorPrivateConfigurationCommand) (json.RawMessage, error)
	ReadActorPrivateConfiguration(context.Context, domain.Scope, string, string) (json.RawMessage, error)
	ReadActorPrivateConfigurationOriginal(context.Context, domain.Scope, string, string) (json.RawMessage, error)
}

func (s *PublicationUGCService) SaveActorPrivateConfiguration(ctx context.Context, scope Scope, c ActorPrivateConfigurationCommand) (json.RawMessage, error) {
	if s == nil || scope.Validate() != nil || !domain.TypedID(c.OperationID, "operation") || !domain.ValidHash(c.RequestFingerprint) || len(c.RequestJSON) > 8192 || !json.Valid(c.RequestJSON) {
		return nil, ErrInvalid
	}
	st, ok := s.store.(actorPrivateConfigurationStore)
	if !ok {
		return nil, ErrPublicationUGCUnavailable
	}
	return st.SaveActorPrivateConfiguration(ctx, scope, c)
}
func (s *PublicationUGCService) ReadActorPrivateConfiguration(ctx context.Context, scope Scope, release, actor string) (json.RawMessage, error) {
	if s == nil || scope.Validate() != nil || !domain.ValidHash(release) || !domain.TypedID(actor, "character") {
		return nil, ErrInvalid
	}
	st, ok := s.store.(actorPrivateConfigurationStore)
	if !ok {
		return nil, ErrPublicationUGCUnavailable
	}
	return st.ReadActorPrivateConfiguration(ctx, scope, release, actor)
}
func (s *PublicationUGCService) ReadActorPrivateConfigurationOriginal(ctx context.Context, scope Scope, key, fp string) (json.RawMessage, error) {
	if s == nil || scope.Validate() != nil || !domain.ValidHash(fp) {
		return nil, ErrInvalid
	}
	st, ok := s.store.(actorPrivateConfigurationStore)
	if !ok {
		return nil, ErrPublicationUGCUnavailable
	}
	return st.ReadActorPrivateConfigurationOriginal(ctx, scope, key, fp)
}
