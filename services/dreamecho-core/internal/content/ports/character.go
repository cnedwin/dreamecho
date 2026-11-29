package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

type CharacterDecoder interface {
	DecodeCharacterCreate([]byte) (domain.DecodedCharacter, error)
	DecodeCharacterUpdate(string, string, []byte) (domain.DecodedCharacter, error)
	DecodeCharacterArchive(string, string, []byte) (domain.DecodedCharacter, error)
}
type CharacterCursorCodec interface {
	Encode(domain.Scope, domain.CharacterListQuery, domain.CharacterPosition) (string, error)
	Decode(domain.Scope, domain.CharacterListQuery, string) (domain.CharacterPosition, error)
}
type CharacterStore interface {
	LockCharacterOwner(context.Context, domain.Scope) error
	LockCharacterKey(context.Context, domain.Scope, string) error
	InspectCharacter(context.Context, domain.Scope, domain.CharacterOriginalQuery) (domain.CharacterWrite, error)
	WriteCharacter(context.Context, domain.Scope, domain.PersistCharacter) (domain.CharacterWrite, error)
	GetCharacterHead(context.Context, domain.Scope, string) (domain.CharacterHead, error)
	GetCharacterVersion(context.Context, domain.Scope, string, uint64) (domain.CharacterSnapshot, error)
	ListCharacterVersions(context.Context, domain.Scope, domain.CharacterScan) (domain.CharacterScanPage, error)
	EraseCharacterVersion(context.Context, domain.Scope, domain.CharacterErasureCommand) (domain.ErasureResult, error)
}
