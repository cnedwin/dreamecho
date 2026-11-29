package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type DecodedAddressPreferenceForget = domain.DecodedAddressPreferenceForget
type ForgetAddressPreferenceCommand = domain.ForgetAddressPreferenceCommand
type PreferenceForgetReceipt = domain.PreferenceForgetReceipt
type PreferenceForgetWriteResult = domain.PreferenceForgetWriteResult

const PreferenceForgetOperation = domain.PreferenceForgetOperation

var ErrPreferenceFactNotActive = domain.ErrPreferenceFactNotActive

func (s *PreferenceService) DecodeForget(raw []byte) (DecodedAddressPreferenceForget, error) {
	if s == nil {
		return DecodedAddressPreferenceForget{}, ErrInvalid
	}
	if s.decoder == nil {
		return DecodedAddressPreferenceForget{}, ErrInvalid
	}
	return s.decoder.DecodeForget(raw)
}
func (s *PreferenceService) InspectPreferenceForget(ctx context.Context, scope AccountScope, key, fp string) (PreferenceForgetWriteResult, error) {
	if !s.ready(scope) {
		return PreferenceForgetWriteResult{}, ErrInvalid
	}
	return s.store.InspectPreferenceForget(ctx, scope, key, fp)
}
func (s *PreferenceService) ForgetAddressPreference(ctx context.Context, scope AccountScope, c ForgetAddressPreferenceCommand) (PreferenceForgetWriteResult, error) {
	if !s.ready(scope) || c.Validate() != nil {
		return PreferenceForgetWriteResult{}, ErrInvalid
	}
	decoded, err := s.DecodeForget(c.RequestJSON)
	if err != nil {
		return PreferenceForgetWriteResult{}, err
	}
	return s.store.ApplyAddressPreferenceForget(ctx, scope, domain.PersistAddressPreferenceForget{Command: c, Decoded: decoded})
}
