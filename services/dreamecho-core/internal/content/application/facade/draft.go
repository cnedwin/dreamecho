package facade

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type Scope = domain.Scope
type Metadata = domain.Metadata
type Snapshot = domain.Snapshot
type CreationReceipt = domain.CreationReceipt
type Creation = domain.Creation
type CreateCommand = domain.CreateCommand
type DecodedCreate = domain.DecodedCreate
type ErasureCommand = domain.ErasureCommand
type ErasureResult = domain.ErasureResult

var ErrInvalid = domain.ErrInvalid
var ErrUnsupportedDraft = domain.ErrUnsupportedDraft
var ErrNotFound = domain.ErrNotFound
var ErrConflict = domain.ErrConflict
var ErrSuppressed = domain.ErrSuppressed

type Service struct {
	store   ports.Store
	decoder ports.Decoder
}

func NewService(store ports.Store, decoder ports.Decoder) *Service { return &Service{store, decoder} }
func (s *Service) DecodeCreate(raw []byte) (DecodedCreate, error) {
	if s == nil || s.decoder == nil {
		return DecodedCreate{}, ErrInvalid
	}
	return s.decoder.DecodeCreate(raw)
}
func (s *Service) LockCreationKey(ctx context.Context, scope Scope, key string) error {
	if s == nil || s.store == nil || scope.Validate() != nil || !domain.ValidKey(key) {
		return ErrInvalid
	}
	return s.store.LockCreationKey(ctx, scope, key)
}
func (s *Service) InspectCreation(ctx context.Context, scope Scope, key, fp string) (Creation, error) {
	if s == nil || s.store == nil || scope.Validate() != nil || !domain.ValidKey(key) || !domain.ValidHash(fp) {
		return Creation{}, ErrInvalid
	}
	return s.store.InspectCreation(ctx, scope, key, fp)
}
func (s *Service) Create(ctx context.Context, scope Scope, command CreateCommand) (Creation, error) {
	if s == nil || s.store == nil || scope.Validate() != nil || command.Validate() != nil {
		return Creation{}, ErrInvalid
	}
	decoded, err := s.DecodeCreate(command.RequestJSON)
	if err != nil {
		return Creation{}, err
	}
	meta := Metadata{PackageID: command.PackageID, DraftID: command.DraftID, Revision: 1, ContentHash: decoded.ContentHash, Locale: decoded.Locale}
	meta.ETag = domain.DraftETag(meta)
	if meta.Validate() != nil {
		return Creation{}, ErrInvalid
	}
	return s.store.CreateSnapshot(ctx, scope, domain.PersistCreation{Command: command, Decoded: decoded, Metadata: meta})
}
func (s *Service) GetSnapshot(ctx context.Context, scope Scope, id string) (Snapshot, error) {
	if s == nil || s.store == nil || scope.Validate() != nil || !domain.TypedID(id, "package") {
		return Snapshot{}, ErrInvalid
	}
	return s.store.GetSnapshot(ctx, scope, id)
}
func (s *Service) EraseSnapshot(ctx context.Context, scope Scope, c ErasureCommand) (ErasureResult, error) {
	if s == nil || s.store == nil || scope.Validate() != nil || !domain.TypedID(c.PackageID, "package") || !domain.TypedID(c.ErasureID, "erasure") {
		return ErasureResult{}, ErrInvalid
	}
	return s.store.EraseSnapshot(ctx, scope, c)
}
