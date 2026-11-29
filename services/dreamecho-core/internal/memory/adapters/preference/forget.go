package preference

import (
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"unicode/utf8"
)

func (d *Decoder) DecodeForget(raw []byte) (domain.DecodedAddressPreferenceForget, error) {
	if d == nil || d.validator == nil || len(raw) == 0 || len(raw) > domain.MaxPreferenceRequestBytes || !utf8.Valid(raw) || d.validator.Validate("#/$defs/ExplicitPreferenceForgetRequest", raw) != nil {
		return domain.DecodedAddressPreferenceForget{}, domain.ErrInvalid
	}
	canonical, err := jsoncanonicalizer.Transform(raw)
	if err != nil {
		return domain.DecodedAddressPreferenceForget{}, domain.ErrInvalid
	}
	var req struct {
		FactID                  string `json:"factId"`
		ExpectedProfileRevision uint64 `json:"expectedProfileRevision"`
		Reason                  string `json:"reason"`
	}
	if json.Unmarshal(canonical, &req) != nil || !domain.PreferenceID(req.FactID, "fact") || req.ExpectedProfileRevision > domain.PreferenceMaxCounter || req.Reason != "user_requested" {
		return domain.DecodedAddressPreferenceForget{}, domain.ErrInvalid
	}
	envelope, _ := json.Marshal(struct {
		Kind    string          `json:"kind"`
		Request json.RawMessage `json:"request"`
	}{"dreamecho.profile.explicit_preference.forget.v1", canonical})
	fp, err := wire.CanonicalHash(envelope)
	if err != nil {
		return domain.DecodedAddressPreferenceForget{}, domain.ErrInvalid
	}
	return domain.DecodedAddressPreferenceForget{OperationType: domain.PreferenceForgetOperation, TargetFactID: req.FactID, ExpectedProfileRevision: req.ExpectedProfileRevision, Reason: req.Reason, RequestFingerprint: fp}, nil
}
