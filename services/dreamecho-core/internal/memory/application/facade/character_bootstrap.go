package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type ApprovedCharacterBootstrap = domain.ApprovedCharacterBootstrap
type CharacterBootstrapProjection = domain.CharacterBootstrapProjection
type CharacterBootstrapAuthority = ports.CharacterBootstrapAuthority

func bootstrapAuthorityMissing(authority CharacterBootstrapAuthority) bool {
	if authority == nil {
		return true
	}
	value := reflect.ValueOf(authority)
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return value.IsNil()
	}
	return false
}

// BootstrapFrom installs the trusted saved role configuration in the same UOW
// as the actual entry. No route accepts this authority from public JSON.
func (s *Service) BootstrapFrom(ctx context.Context, scope Scope, characterID string, authority CharacterBootstrapAuthority) (CharacterBootstrapProjection, error) {
	if !s.ready(scope) || !typedID(characterID, "character") || bootstrapAuthorityMissing(authority) {
		return CharacterBootstrapProjection{}, ErrInvalid
	}
	repository, ok := s.repository.(ports.CharacterBootstrapRepository)
	if !ok {
		return CharacterBootstrapProjection{}, ErrNotFound
	}
	if original, err := repository.ReadCharacterBootstrap(ctx, scope, characterID); err == nil {
		return original, nil
	} else if !errors.Is(err, ErrNotFound) {
		return CharacterBootstrapProjection{}, err
	}
	approved, err := authority.ReadCharacterBootstrapConfiguration(ctx, scope, characterID)
	if err != nil {
		return CharacterBootstrapProjection{}, err
	}
	if approved.CharacterID != characterID || len(approved.BehaviorJSON) == 0 || len(approved.BehaviorJSON) > 122880 || !json.Valid(approved.BehaviorJSON) || len(approved.InitialKnowledgeSources) > 64 {
		return CharacterBootstrapProjection{}, ErrInvalid
	}
	approved.BehaviorJSON = bytes.Clone(approved.BehaviorJSON)
	approved.InitialKnowledgeSources = append([]SourceRef{}, approved.InitialKnowledgeSources...)
	return repository.InstallCharacterBootstrap(ctx, scope, approved)
}

func (s *Service) ReadCharacterBootstrap(ctx context.Context, scope Scope, characterID string) (CharacterBootstrapProjection, error) {
	if !s.ready(scope) || !typedID(characterID, "character") {
		return CharacterBootstrapProjection{}, ErrInvalid
	}
	repository, ok := s.repository.(ports.CharacterBootstrapRepository)
	if !ok {
		return CharacterBootstrapProjection{}, ErrNotFound
	}
	return repository.ReadCharacterBootstrap(ctx, scope, characterID)
}
