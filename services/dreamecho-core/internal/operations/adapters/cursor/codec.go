// Package cursor encrypts and authenticates short-lived stream control tokens.
// It grants no resource authority; Core rechecks the current principal and gate.
package cursor

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

const prefix = "de_cursor_v1_"

var aad = []byte("dreamecho:run-events:cursor:v1")
var ErrInvalid = errors.New("invalid DreamEcho stream cursor")

type Codec struct {
	aead      cipher.AEAD
	validator *wire.Validator
}

func NewCodec(key []byte, v *wire.Validator) (*Codec, error) {
	if len(key) != 32 || v == nil {
		return nil, ErrInvalid
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, ErrInvalid
	}
	aead, e := cipher.NewGCM(block)
	if e != nil {
		return nil, ErrInvalid
	}
	return &Codec{aead, v}, nil
}
func (c *Codec) Seal(value core.StreamCursorBinding) (string, error) {
	if c == nil || c.aead == nil || c.validator == nil {
		return "", ErrInvalid
	}
	raw, e := json.Marshal(value)
	if e != nil || c.validator.Validate("#/$defs/StreamCursorBinding", raw) != nil {
		return "", ErrInvalid
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, e = io.ReadFull(rand.Reader, nonce); e != nil {
		return "", ErrInvalid
	}
	sealed := c.aead.Seal(nonce, nonce, raw, aad)
	token := prefix + base64.RawURLEncoding.EncodeToString(sealed)
	if len(token) > 2048 {
		return "", ErrInvalid
	}
	return token, nil
}
func (c *Codec) Open(token string) (core.StreamCursorBinding, error) {
	empty := core.StreamCursorBinding{}
	if c == nil || c.aead == nil || c.validator == nil || !strings.HasPrefix(token, prefix) || len(token) > 2048 {
		return empty, ErrInvalid
	}
	encoded := strings.TrimPrefix(token, prefix)
	raw, e := base64.RawURLEncoding.DecodeString(encoded)
	if e != nil || base64.RawURLEncoding.EncodeToString(raw) != encoded || len(raw) < c.aead.NonceSize()+c.aead.Overhead() {
		return empty, ErrInvalid
	}
	nonce := raw[:c.aead.NonceSize()]
	plain, e := c.aead.Open(nil, nonce, raw[c.aead.NonceSize():], aad)
	if e != nil || c.validator.Validate("#/$defs/StreamCursorBinding", plain) != nil {
		return empty, ErrInvalid
	}
	var value core.StreamCursorBinding
	if json.Unmarshal(plain, &value) != nil {
		return empty, ErrInvalid
	}
	return value, nil
}
