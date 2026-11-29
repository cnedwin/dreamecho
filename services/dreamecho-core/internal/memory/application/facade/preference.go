package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type AddressPreferenceCommand = domain.AddressPreferenceCommand
type CorrectAddressPreferenceCommand = domain.CorrectAddressPreferenceCommand
type DecodedAddressPreference = domain.DecodedAddressPreference
type PreferenceReceipt = domain.PreferenceReceipt
type PreferenceWriteResult = domain.PreferenceWriteResult
type AddressPreferenceFact = domain.AddressPreferenceFact
type CurrentPreference = domain.CurrentPreference
type PreferenceSourceQuery = domain.PreferenceSourceQuery
type PreferenceSourceResult = domain.PreferenceSourceResult
type PreferenceCounterError = domain.PreferenceCounterError

const PreferenceSetOperation = domain.PreferenceSetOperation
const PreferenceCorrectionOperation = domain.PreferenceCorrectionOperation
const PreferenceTarget = domain.PreferenceTarget
const PreferencePurpose = domain.PreferencePurpose
const PreferenceMaxCounter = domain.PreferenceMaxCounter

var ErrPreferenceRevisionConflict = domain.ErrPreferenceRevisionConflict
var ErrPreferenceUnmigrated = domain.ErrPreferenceUnmigrated
var ErrPreferenceNotReady = domain.ErrPreferenceNotReady
var ErrPreferenceRegionMismatch = domain.ErrPreferenceRegionMismatch
var ErrPreferenceCounterExhausted = domain.ErrPreferenceCounterExhausted

type PreferenceService struct {
	store   ports.PreferenceStore
	decoder ports.PreferenceDecoder
}

func NewPreferenceService(store ports.PreferenceStore, decoder ports.PreferenceDecoder) *PreferenceService {
	return &PreferenceService{store: store, decoder: decoder}
}
func (s *PreferenceService) ready(scope AccountScope) bool {
	return s != nil && s.store != nil && s.decoder != nil && validAccount(scope)
}
func (s *PreferenceService) DecodeAddress(raw []byte) (DecodedAddressPreference, error) {
	if s == nil || s.decoder == nil {
		return DecodedAddressPreference{}, ErrInvalid
	}
	return s.decoder.DecodeAddress(raw)
}
func (s *PreferenceService) DecodeCorrection(raw []byte) (DecodedAddressPreference, error) {
	if s == nil || s.decoder == nil {
		return DecodedAddressPreference{}, ErrInvalid
	}
	return s.decoder.DecodeCorrection(raw)
}
func (s *PreferenceService) LockPreferenceKey(ctx context.Context, scope AccountScope, kind, key string) error {
	if !s.ready(scope) || !domain.PreferenceOperation(kind) {
		return ErrInvalid
	}
	return s.store.LockPreferenceKey(ctx, scope, kind, key)
}
func (s *PreferenceService) InspectPreference(ctx context.Context, scope AccountScope, kind, key, fp string) (PreferenceWriteResult, error) {
	if !s.ready(scope) || !domain.PreferenceValueOperation(kind) {
		return PreferenceWriteResult{}, ErrInvalid
	}
	return s.store.InspectPreference(ctx, scope, kind, key, fp)
}
func (s *PreferenceService) SetAddressPreference(ctx context.Context, scope AccountScope, c AddressPreferenceCommand) (PreferenceWriteResult, error) {
	if !s.ready(scope) || c.Validate() != nil {
		return PreferenceWriteResult{}, ErrInvalid
	}
	decoded, err := s.DecodeAddress(c.RequestJSON)
	if err != nil {
		return PreferenceWriteResult{}, err
	}
	return s.store.ApplyAddressPreference(ctx, scope, domain.PersistAddressPreference{Command: c, Decoded: decoded})
}
func (s *PreferenceService) CorrectAddressPreference(ctx context.Context, scope AccountScope, c CorrectAddressPreferenceCommand) (PreferenceWriteResult, error) {
	command := AddressPreferenceCommand(c)
	if !s.ready(scope) || command.Validate() != nil {
		return PreferenceWriteResult{}, ErrInvalid
	}
	decoded, err := s.DecodeCorrection(command.RequestJSON)
	if err != nil {
		return PreferenceWriteResult{}, err
	}
	return s.store.ApplyAddressPreference(ctx, scope, domain.PersistAddressPreference{Command: command, Decoded: decoded})
}
func (s *PreferenceService) CurrentPreference(ctx context.Context, scope AccountScope) (CurrentPreference, error) {
	if !s.ready(scope) {
		return CurrentPreference{}, ErrInvalid
	}
	return s.store.CurrentPreference(ctx, scope)
}
func (s *PreferenceService) ReadPreferenceSource(ctx context.Context, scope AccountScope, q PreferenceSourceQuery) (PreferenceSourceResult, error) {
	if !s.ready(scope) || !domain.PreferenceID(q.FactID, "fact") || !domain.PreferenceID(q.Source.SourceID, "source") {
		return PreferenceSourceResult{}, ErrInvalid
	}
	return s.store.ReadPreferenceSource(ctx, scope, q)
}
