package facade

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type CharacterMetadata = domain.CharacterMetadata
type CharacterSnapshot = domain.CharacterSnapshot
type CharacterHead = domain.CharacterHead
type CharacterReceipt = domain.CharacterReceipt
type CharacterWrite = domain.CharacterWrite
type CharacterCreateCommand = domain.CharacterCreateCommand
type CharacterUpdateCommand = domain.CharacterUpdateCommand
type CharacterArchiveCommand = domain.CharacterArchiveCommand
type CharacterOriginalQuery = domain.CharacterOriginalQuery
type CharacterListQuery = domain.CharacterListQuery
type CharacterPage = domain.CharacterPage
type CharacterErasureCommand = domain.CharacterErasureCommand
type DecodedCharacter = domain.DecodedCharacter

var ErrCharacterArchived = domain.ErrCharacterArchived
var ErrCharacterCursor = domain.ErrCharacterCursor
var ErrCharacterTargetMismatch = domain.ErrCharacterTargetMismatch
var ErrCharacterUnavailable = domain.ErrCharacterUnavailable
var ErrCharacterCatalogLimit = domain.ErrCharacterCatalogLimit

type CharacterService struct {
	store   ports.CharacterStore
	decoder ports.CharacterDecoder
	cursors ports.CharacterCursorCodec
}

func NewCharacterService(st ports.CharacterStore, d ports.CharacterDecoder, c ports.CharacterCursorCodec) *CharacterService {
	return &CharacterService{st, d, c}
}
func (s *CharacterService) ready(scope Scope) error {
	if s == nil || s.store == nil {
		return ErrCharacterUnavailable
	}
	if scope.Validate() != nil {
		return ErrInvalid
	}
	return nil
}
func (s *CharacterService) LockOwner(ctx context.Context, scope Scope) error {
	if e := s.ready(scope); e != nil {
		return e
	}
	return s.store.LockCharacterOwner(ctx, scope)
}
func (s *CharacterService) LockKey(ctx context.Context, scope Scope, key string) error {
	if e := s.ready(scope); e != nil {
		return e
	}
	return s.store.LockCharacterKey(ctx, scope, key)
}
func (s *CharacterService) DecodeCreate(raw []byte) (DecodedCharacter, error) {
	if s == nil || s.decoder == nil {
		return DecodedCharacter{}, ErrCharacterUnavailable
	}
	return s.decoder.DecodeCharacterCreate(raw)
}
func (s *CharacterService) DecodeUpdate(id, tag string, raw []byte) (DecodedCharacter, error) {
	if s == nil || s.decoder == nil {
		return DecodedCharacter{}, ErrCharacterUnavailable
	}
	return s.decoder.DecodeCharacterUpdate(id, tag, raw)
}
func (s *CharacterService) DecodeArchive(id, tag string, raw []byte) (DecodedCharacter, error) {
	if s == nil || s.decoder == nil {
		return DecodedCharacter{}, ErrCharacterUnavailable
	}
	return s.decoder.DecodeCharacterArchive(id, tag, raw)
}
func (s *CharacterService) Create(ctx context.Context, scope Scope, c CharacterCreateCommand) (CharacterWrite, error) {
	return s.write(ctx, scope, domain.CharacterCreate, c)
}
func (s *CharacterService) Update(ctx context.Context, scope Scope, c CharacterUpdateCommand) (CharacterWrite, error) {
	return s.write(ctx, scope, domain.CharacterUpdate, c)
}
func (s *CharacterService) Archive(ctx context.Context, scope Scope, c CharacterArchiveCommand) (CharacterWrite, error) {
	return s.write(ctx, scope, domain.CharacterArchive, c)
}
func (s *CharacterService) write(ctx context.Context, scope Scope, kind string, c domain.CharacterCommand) (CharacterWrite, error) {
	if s == nil || s.store == nil || s.decoder == nil {
		return CharacterWrite{}, ErrCharacterUnavailable
	}
	if scope.Validate() != nil {
		return CharacterWrite{}, ErrInvalid
	}
	if err := domain.ValidateCharacterCommand(c, kind); err != nil {
		return CharacterWrite{}, err
	}
	var decoded DecodedCharacter
	var err error
	switch kind {
	case domain.CharacterCreate:
		decoded, err = s.DecodeCreate(c.RequestJSON)
	case domain.CharacterUpdate:
		decoded, err = s.DecodeUpdate(c.CharacterAssetID, c.IfMatch, c.RequestJSON)
	case domain.CharacterArchive:
		decoded, err = s.DecodeArchive(c.CharacterAssetID, c.IfMatch, c.RequestJSON)
	default:
		return CharacterWrite{}, ErrInvalid
	}
	if err != nil {
		return CharacterWrite{}, err
	}
	return s.store.WriteCharacter(ctx, scope, domain.PersistCharacter{Kind: kind, Command: c, Decoded: decoded})
}
func (s *CharacterService) Inspect(ctx context.Context, scope Scope, q CharacterOriginalQuery) (CharacterWrite, error) {
	if e := s.ready(scope); e != nil {
		return CharacterWrite{}, e
	}
	return s.store.InspectCharacter(ctx, scope, q)
}
func (s *CharacterService) GetHead(ctx context.Context, scope Scope, id string) (CharacterHead, error) {
	if e := s.ready(scope); e != nil {
		return CharacterHead{}, e
	}
	return s.store.GetCharacterHead(ctx, scope, id)
}
func (s *CharacterService) GetVersion(ctx context.Context, scope Scope, id string, revision uint64) (CharacterSnapshot, error) {
	if e := s.ready(scope); e != nil {
		return CharacterSnapshot{}, e
	}
	return s.store.GetCharacterVersion(ctx, scope, id, revision)
}
func (s *CharacterService) List(ctx context.Context, scope Scope, q CharacterListQuery) (CharacterPage, error) {
	if s == nil || s.store == nil || s.cursors == nil {
		return CharacterPage{}, ErrCharacterUnavailable
	}
	if scope.Validate() != nil || domain.ValidateCharacterList(q) != nil {
		return CharacterPage{}, ErrInvalid
	}
	q.Tags = append([]string{}, q.Tags...)
	scan := domain.CharacterScan{Query: q}
	if q.Cursor != "" {
		var err error
		scan.Position, err = s.cursors.Decode(scope, q, q.Cursor)
		if err != nil {
			return CharacterPage{}, err
		}
		scan.Initialized = true
	}
	page, err := s.store.ListCharacterVersions(ctx, scope, scan)
	if err != nil {
		return CharacterPage{}, err
	}
	out := CharacterPage{Items: page.Items, Watermark: page.Watermark}
	if page.HasMore {
		out.NextCursor, err = s.cursors.Encode(scope, q, page.Last)
		if err != nil {
			return CharacterPage{}, err
		}
	}
	// A cursor admitted before an owner-lock wait may have expired meanwhile.
	// Never expose the page or a replacement cursor after that authority ends.
	if q.Cursor != "" {
		if _, err = s.cursors.Decode(scope, q, q.Cursor); err != nil {
			return CharacterPage{}, err
		}
	}
	return out, nil
}
func (s *CharacterService) EraseVersion(ctx context.Context, scope Scope, c CharacterErasureCommand) (ErasureResult, error) {
	if e := s.ready(scope); e != nil {
		return ErasureResult{}, e
	}
	return s.store.EraseCharacterVersion(ctx, scope, c)
}
