package definition

import (
	"encoding/json"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

var _ ports.RevisionDecoder = (*Decoder)(nil)

// DecodeUpdate applies the same complete definition admission as creation.
// Only the original request fingerprint changes: target and original strong
// If-Match participate; current head, new revision, key and owner do not.
func (d *Decoder) DecodeUpdate(packageID, ifMatch string, raw []byte) (domain.DecodedCreate, error) {
	if ifMatch == "" {
		return domain.DecodedCreate{}, domain.ErrPreconditionRequired
	}
	if !domain.TypedID(packageID, "package") || !domain.ValidDraftETag(ifMatch) {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	decoded, err := d.DecodeCreate(raw)
	if err != nil {
		return domain.DecodedCreate{}, err
	}
	request, err := jsoncanonicalizer.Transform(raw)
	if err != nil {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	envelope, err := json.Marshal(struct {
		Kind      string          `json:"kind"`
		PackageID string          `json:"packageId"`
		IfMatch   string          `json:"ifMatch"`
		Request   json.RawMessage `json:"request"`
	}{Kind: "dreamecho.content.package.update.v1", PackageID: packageID, IfMatch: ifMatch, Request: request})
	if err != nil {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	fingerprint, err := wire.CanonicalHash(envelope)
	if err != nil {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	decoded.RequestFingerprint = fingerprint
	return decoded, nil
}
