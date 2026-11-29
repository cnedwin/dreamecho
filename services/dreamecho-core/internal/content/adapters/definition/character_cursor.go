package definition

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"time"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
)

type CharacterCursor struct {
	aead cipher.AEAD
	ttl  time.Duration
}

var _ ports.CharacterCursorCodec = (*CharacterCursor)(nil)

type characterCursorEnvelope struct {
	Kind             string                   `json:"kind"`
	Scope            domain.Scope             `json:"scope"`
	QueryFingerprint string                   `json:"queryFingerprint"`
	Position         domain.CharacterPosition `json:"position"`
	ExpiresAt        time.Time                `json:"expiresAt"`
}

const characterCursorPurpose = "dreamecho.content.character_asset.cursor.v1"

func NewCharacterCursorCodec(key []byte, ttl time.Duration) (*CharacterCursor, error) {
	if len(key) != 32 || ttl <= 0 || ttl > 15*time.Minute {
		return nil, domain.ErrCharacterUnavailable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, domain.ErrCharacterUnavailable
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, domain.ErrCharacterUnavailable
	}
	return &CharacterCursor{aead: aead, ttl: ttl}, nil
}
func characterQueryFingerprint(q domain.CharacterListQuery) (string, error) {
	tags := append([]string{}, q.Tags...)
	raw, err := json.Marshal(map[string]any{"search": q.Search, "tags": tags, "status": q.Status, "limit": q.Limit})
	if err != nil {
		return "", err
	}
	return wire.CanonicalHash(raw)
}
func validCharacterPosition(p domain.CharacterPosition) bool {
	return p.Watermark > 0 && p.Watermark <= domain.MaxRevision && !p.LastCreatedAt.IsZero() && domain.TypedID(p.LastAssetID, "characterasset")
}
func (c *CharacterCursor) Encode(s domain.Scope, q domain.CharacterListQuery, p domain.CharacterPosition) (string, error) {
	if c == nil || c.aead == nil {
		return "", domain.ErrCharacterUnavailable
	}
	if s.Validate() != nil || domain.ValidateCharacterList(q) != nil || !validCharacterPosition(p) {
		return "", domain.ErrCharacterCursor
	}
	fp, err := characterQueryFingerprint(q)
	if err != nil {
		return "", domain.ErrCharacterCursor
	}
	raw, err := json.Marshal(characterCursorEnvelope{Kind: characterCursorPurpose, Scope: s, QueryFingerprint: fp, Position: p, ExpiresAt: time.Now().UTC().Add(c.ttl)})
	if err != nil {
		return "", domain.ErrCharacterCursor
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", domain.ErrCharacterUnavailable
	}
	sealed := c.aead.Seal(nonce, nonce, raw, []byte(characterCursorPurpose))
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}
func (c *CharacterCursor) Decode(s domain.Scope, q domain.CharacterListQuery, token string) (domain.CharacterPosition, error) {
	if c == nil || c.aead == nil {
		return domain.CharacterPosition{}, domain.ErrCharacterUnavailable
	}
	if s.Validate() != nil || domain.ValidateCharacterList(q) != nil || len(token) < 32 || len(token) > 4096 {
		return domain.CharacterPosition{}, domain.ErrCharacterCursor
	}
	sealed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(sealed) < c.aead.NonceSize()+c.aead.Overhead() {
		return domain.CharacterPosition{}, domain.ErrCharacterCursor
	}
	raw, err := c.aead.Open(nil, sealed[:c.aead.NonceSize()], sealed[c.aead.NonceSize():], []byte(characterCursorPurpose))
	if err != nil {
		return domain.CharacterPosition{}, domain.ErrCharacterCursor
	}
	var envelope characterCursorEnvelope
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&envelope) != nil || decoder.Decode(new(any)) != io.EOF {
		return domain.CharacterPosition{}, domain.ErrCharacterCursor
	}
	fp, err := characterQueryFingerprint(q)
	if err != nil || envelope.Kind != characterCursorPurpose || envelope.Scope != s || envelope.QueryFingerprint != fp || !envelope.ExpiresAt.After(time.Now().UTC()) || !validCharacterPosition(envelope.Position) {
		return domain.CharacterPosition{}, domain.ErrCharacterCursor
	}
	return envelope.Position, nil
}
