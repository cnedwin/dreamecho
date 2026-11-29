package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type LearningSettings = domain.LearningSettings
type LearningSettingsCommand = domain.LearningSettingsCommand
type LearningSettingsReceipt = domain.LearningSettingsReceipt

func (s *Service) ReadLearningSettings(ctx context.Context, v Scope) (LearningSettings, error) {
	if !s.ready(v) {
		return LearningSettings{}, ErrInvalid
	}
	r, ok := s.repository.(ports.LearningSettingsRepository)
	if !ok {
		return LearningSettings{}, ErrInvalid
	}
	return r.ReadLearningSettings(ctx, v)
}
func (s *Service) InspectLearningSettings(ctx context.Context, v Scope, key, fingerprint string) (LearningSettingsReceipt, error) {
	if !s.ready(v) || len(key) < 16 || len(key) > 128 || !digest.MatchString(fingerprint) {
		return LearningSettingsReceipt{}, ErrInvalid
	}
	r, ok := s.repository.(ports.LearningSettingsRepository)
	if !ok {
		return LearningSettingsReceipt{}, ErrInvalid
	}
	return r.InspectLearningSettings(ctx, v, key, fingerprint)
}
func (s *Service) SetLearningSettings(ctx context.Context, v Scope, c LearningSettingsCommand) (LearningSettingsReceipt, error) {
	if !s.ready(v) || !typedID(c.OperationID, "operation") || len(c.IdempotencyKey) < 16 || len(c.IdempotencyKey) > 128 || !digest.MatchString(c.RequestFingerprint) {
		return LearningSettingsReceipt{}, ErrInvalid
	}
	r, ok := s.repository.(ports.LearningSettingsRepository)
	if !ok {
		return LearningSettingsReceipt{}, ErrInvalid
	}
	return r.SetLearningSettings(ctx, v, c)
}
