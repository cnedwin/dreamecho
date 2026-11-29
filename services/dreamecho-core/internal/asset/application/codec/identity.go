package codec

import (
	"crypto/sha256"
	"dreamecho.local/core/internal/asset/domain"
	"encoding/hex"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

func canonicalHash(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", domain.ErrInvalid
	}
	raw, err = jsoncanonicalizer.Transform(raw)
	if err != nil {
		return "", domain.ErrInvalid
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
func ImageVideoIdentityHash(v domain.ImageVideoStageIdentity) (string, error) {
	if err := domain.ValidateImageVideoStageIdentity(v); err != nil {
		return "", err
	}
	return canonicalHash(v)
}
func BuiltinVoiceFingerprint(kind string, v any) (string, error) {
	return canonicalHash(map[string]any{"kind": kind, "request": v})
}
