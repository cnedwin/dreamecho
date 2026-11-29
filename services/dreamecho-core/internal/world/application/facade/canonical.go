package facade

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

// CreationFingerprint binds every canonical public request field, its business
// operation and collection target. It is pure and owns no transport or storage.
func CreationFingerprint(request []byte) (string, error) {
	canonical, err := jsoncanonicalizer.Transform(request)
	if err != nil {
		return "", ErrInvalid
	}
	envelope := struct {
		Version   string          `json:"fingerprintVersion"`
		Operation string          `json:"operationType"`
		Target    string          `json:"targetId"`
		Body      json.RawMessage `json:"body"`
	}{"1", "world.create", "world-instances", canonical}
	raw, err := json.Marshal(envelope)
	if err != nil {
		return "", ErrInvalid
	}
	canonical, err = jsoncanonicalizer.Transform(raw)
	if err != nil {
		return "", ErrInvalid
	}
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func hashCanonicalWorldJSON(raw []byte) (string, error) {
	canonical, e := jsoncanonicalizer.Transform(raw)
	if e != nil {
		return "", ErrInvalid
	}
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
