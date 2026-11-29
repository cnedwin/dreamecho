package definition

import (
	"encoding/json"
	"unicode/utf8"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

var _ ports.CharacterDecoder = (*Decoder)(nil)

func (d *Decoder) DecodeCharacterCreate(raw []byte) (domain.DecodedCharacter, error) {
	return d.character("create", "", "", raw)
}
func (d *Decoder) DecodeCharacterUpdate(id, tag string, raw []byte) (domain.DecodedCharacter, error) {
	return d.character("update", id, tag, raw)
}
func (d *Decoder) DecodeCharacterArchive(id, tag string, raw []byte) (domain.DecodedCharacter, error) {
	return d.character("archive", id, tag, raw)
}

func (d *Decoder) character(kind, id, tag string, raw []byte) (domain.DecodedCharacter, error) {
	if kind != "create" {
		if tag == "" {
			return domain.DecodedCharacter{}, domain.ErrPreconditionRequired
		}
		if !domain.TypedID(id, "characterasset") || !domain.ValidCharacterETag(tag) {
			return domain.DecodedCharacter{}, domain.ErrInvalid
		}
	}
	name := map[string]string{"create": "CreateCharacterAssetRequest", "update": "UpdateCharacterAssetRequest", "archive": "ArchiveCharacterAssetRequest"}[kind]
	if d == nil || d.validator == nil || len(raw) == 0 || len(raw) > domain.MaxCharacterRequestBytes || !utf8.Valid(raw) || d.validator.Validate("#/$defs/"+name, raw) != nil {
		return domain.DecodedCharacter{}, domain.ErrInvalid
	}
	if kind != "archive" {
		var original struct {
			Definition json.RawMessage `json:"definition"`
		}
		if json.Unmarshal(raw, &original) != nil || validateCharacterSemantics(original.Definition) != nil {
			return domain.DecodedCharacter{}, domain.ErrInvalid
		}
	}
	canonical, err := jsoncanonicalizer.Transform(raw)
	if err != nil {
		return domain.DecodedCharacter{}, domain.ErrInvalid
	}
	var result domain.DecodedCharacter
	if kind != "archive" {
		var request struct {
			Definition json.RawMessage `json:"definition"`
		}
		if json.Unmarshal(canonical, &request) != nil || len(request.Definition) > domain.MaxCharacterDefinitionBytes {
			return result, domain.ErrInvalid
		}
		result.DefinitionJSON = append([]byte(nil), request.Definition...)
		result.ContentHash, err = wire.CanonicalHash(request.Definition)
		if err != nil {
			return domain.DecodedCharacter{}, domain.ErrInvalid
		}
	}
	envelope := map[string]any{"kind": "dreamecho.content.character_asset." + kind + ".v1", "request": json.RawMessage(canonical)}
	if kind != "create" {
		envelope["characterAssetId"] = id
		envelope["ifMatch"] = tag
	}
	encoded, err := json.Marshal(envelope)
	if err != nil {
		return domain.DecodedCharacter{}, domain.ErrInvalid
	}
	result.RequestFingerprint, err = wire.CanonicalHash(encoded)
	if err != nil {
		return domain.DecodedCharacter{}, domain.ErrInvalid
	}
	return result, nil
}
