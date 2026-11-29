package preference

import (
	"crypto/sha256"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/hex"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"unicode/utf8"
)

type Validator interface{ Validate(string, []byte) error }
type Decoder struct{ validator Validator }

func NewDecoder(v Validator) *Decoder { return &Decoder{validator: v} }
func (d *Decoder) DecodeAddress(raw []byte) (domain.DecodedAddressPreference, error) {
	return d.decode(raw, domain.PreferenceSetOperation, "#/$defs/ExplicitPreferenceSettingRequest", "dreamecho.profile.explicit_preference.set.v1")
}
func (d *Decoder) DecodeCorrection(raw []byte) (domain.DecodedAddressPreference, error) {
	return d.decode(raw, domain.PreferenceCorrectionOperation, "#/$defs/ProfileCorrectionRequest", "dreamecho.profile.explicit_preference.correct.v1")
}
func (d *Decoder) decode(raw []byte, kind, schema, envelopeKind string) (domain.DecodedAddressPreference, error) {
	if d == nil || d.validator == nil || len(raw) == 0 || len(raw) > domain.MaxPreferenceRequestBytes || !utf8.Valid(raw) || d.validator.Validate(schema, raw) != nil {
		return domain.DecodedAddressPreference{}, domain.ErrInvalid
	}
	canonical, err := jsoncanonicalizer.Transform(raw)
	if err != nil {
		return domain.DecodedAddressPreference{}, domain.ErrInvalid
	}
	var req struct {
		Facet                   string                      `json:"facet"`
		Value                   struct{ Kind, Text string } `json:"value"`
		ReplacementValue        struct{ Kind, Text string } `json:"replacementValue"`
		FactID                  string                      `json:"factId"`
		ExpectedProfileRevision uint64                      `json:"expectedProfileRevision"`
		Reason                  string                      `json:"reason"`
	}
	if json.Unmarshal(canonical, &req) != nil || req.ExpectedProfileRevision > domain.PreferenceMaxCounter {
		return domain.DecodedAddressPreference{}, domain.ErrInvalid
	}
	text := req.Value.Text
	if kind == domain.PreferenceCorrectionOperation {
		text = req.ReplacementValue.Text
		if !domain.PreferenceID(req.FactID, "fact") || (req.Reason != "inaccurate" && req.Reason != "outdated") {
			return domain.DecodedAddressPreference{}, domain.ErrInvalid
		}
	}
	if !domain.ValidAddress(text) {
		return domain.DecodedAddressPreference{}, domain.ErrInvalid
	}
	envelope, _ := json.Marshal(struct {
		Kind    string          `json:"kind"`
		Request json.RawMessage `json:"request"`
	}{envelopeKind, canonical})
	fp, err := wire.CanonicalHash(envelope)
	if err != nil {
		return domain.DecodedAddressPreference{}, domain.ErrInvalid
	}
	digest := sha256.Sum256([]byte(text))
	return domain.DecodedAddressPreference{OperationType: kind, Text: text, TargetFactID: req.FactID, ExpectedProfileRevision: req.ExpectedProfileRevision, RequestFingerprint: fp, ContentHash: "sha256:" + hex.EncodeToString(digest[:]), CorrectionReason: req.Reason}, nil
}
