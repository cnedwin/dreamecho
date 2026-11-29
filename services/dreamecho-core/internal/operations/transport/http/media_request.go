package httptransport

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"

	asset "dreamecho.local/core/internal/asset/application/facade"
	"dreamecho.local/core/platform/wire"
)

// Validate the original bytes before unmarshalling: reconstructing a Go value
// loses required zero/false fields, nulls, and original timestamp spellings.
func mediaDecodeRaw(r *http.Request, limit int64, out any, validator *wire.Validator, definition string) ([]byte, error) {
	if r == nil || validator == nil || definition == "" || limit < 1 || limit > 1048576 || r.Header.Get("Content-Encoding") != "" {
		return nil, asset.ErrInvalid
	}
	typ, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || typ != "application/json" {
		return nil, asset.ErrInvalid
	}
	for key, value := range params {
		if key != "charset" || !strings.EqualFold(value, "utf-8") {
			return nil, asset.ErrInvalid
		}
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil || int64(len(raw)) > limit || validator.Validate("#/$defs/"+definition, raw) != nil {
		return nil, asset.ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil {
		return nil, asset.ErrInvalid
	}
	return raw, nil
}

func mediaDecodeContract(r *http.Request, limit int64, out any, validator *wire.Validator, definition string) error {
	_, err := mediaDecodeRaw(r, limit, out, validator, definition)
	return err
}
