// Package development provides an explicit loopback-fixture bearer, not a
// production identity provider. Production composition must inject its verifier.
package development

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/platform/wire"
)

type Issuer struct {
	key []byte
	ttl time.Duration
}

func NewIssuer(key []byte, explicitDevelopmentLoopback bool, ttl time.Duration) (*Issuer, error) {
	if !explicitDevelopmentLoopback || len(key) < 32 || ttl <= 0 || ttl > time.Hour {
		return nil, errors.New("explicit loopback development issuer with bounded lifetime is required")
	}
	return &Issuer{append([]byte(nil), key...), ttl}, nil
}

type payload struct {
	Issuer   string         `json:"issuer"`
	Audience string         `json:"audience"`
	Session  domain.Session `json:"session"`
}

func (i *Issuer) sign(raw []byte) []byte {
	mac := hmac.New(sha256.New, i.key)
	_, _ = mac.Write(raw)
	return mac.Sum(nil)
}
func (i *Issuer) Issue(subject domain.Session, now time.Time) (string, error) {
	subject = subject.Clone()
	subject.IssuedAt = now.UTC()
	subject.ExpiresAt = now.UTC().Add(i.ttl)
	if subject.Validate(now) != nil {
		return "", domain.ErrUnauthorized
	}
	raw, err := json.Marshal(payload{"dreamecho-development-loopback", "dreamecho-core", subject})
	if err != nil {
		return "", domain.ErrUnauthorized
	}
	return "de_local_" + base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(i.sign(raw)), nil
}
func (i *Issuer) Verify(token string, now time.Time) (domain.Session, error) {
	if len(token) > 8192 || !strings.HasPrefix(token, "de_local_") || strings.ContainsAny(token, "\r\n \t") {
		return domain.Session{}, domain.ErrUnauthorized
	}
	parts := strings.Split(strings.TrimPrefix(token, "de_local_"), ".")
	if len(parts) != 2 {
		return domain.Session{}, domain.ErrUnauthorized
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return domain.Session{}, domain.ErrUnauthorized
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(signature, i.sign(raw)) {
		return domain.Session{}, domain.ErrUnauthorized
	}
	if _, err = wire.CanonicalHash(raw); err != nil {
		return domain.Session{}, domain.ErrUnauthorized
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var value payload
	if decoder.Decode(&value) != nil || value.Issuer != "dreamecho-development-loopback" || value.Audience != "dreamecho-core" || value.Session.Validate(now) != nil {
		return domain.Session{}, domain.ErrUnauthorized
	}
	return value.Session.Clone(), nil
}
