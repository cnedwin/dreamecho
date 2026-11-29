package facade

import (
	"bytes"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

func Canonical(v any) ([]byte, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return jsoncanonicalizer.Transform(raw)
}
func ClosedJSON(raw []byte, v any) error {
	canonical, e := jsoncanonicalizer.Transform(raw)
	if e != nil {
		return ErrInvalid
	}
	dec := json.NewDecoder(bytes.NewReader(canonical))
	dec.DisallowUnknownFields()
	if e = dec.Decode(v); e != nil {
		return ErrInvalid
	}
	return nil
}
