package presentation

import (
	"crypto/rand"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"dreamecho.local/core/platform/wire/generated"
	"encoding/base32"
	"encoding/json"
	"time"
)

type Admitter struct {
	validator *wire.Validator
	now       func() time.Time
}

func NewAdmitter(v *wire.Validator, now func() time.Time) *Admitter {
	if now == nil {
		now = time.Now
	}
	return &Admitter{v, now}
}
func includes(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
func (a *Admitter) Admit(capabilitiesJSON, requirementsJSON []byte) ([]byte, error) {
	if a == nil || a.validator == nil || a.validator.Validate("#/$defs/ClientCapabilities", capabilitiesJSON) != nil || a.validator.Validate("#/$defs/CompatibilityRequirements", requirementsJSON) != nil {
		return nil, core.ErrInvalid
	}
	var capabilities struct {
		ClientKind                                                                                    string
		Renderers, SupportedCueKinds, SupportedDecisionSemantics, SupportedFallbackSemanticIdentities []string
	}
	var requirements struct {
		MinReaderProtocol, PresentationSchemaVersion, DecisionSemantics, ApprovedFallbackSemanticIdentity string
		RequiredCueKinds                                                                                  []string
	}
	if json.Unmarshal(capabilitiesJSON, &capabilities) != nil || json.Unmarshal(requirementsJSON, &requirements) != nil {
		return nil, core.ErrInvalid
	}
	var nonce [16]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		return nil, e
	}
	id := "de_request_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(nonce[:])
	capabilitiesHash, e := wire.CanonicalHash(capabilitiesJSON)
	if e != nil {
		return nil, e
	}
	requirementsHash, e := wire.CanonicalHash(requirementsJSON)
	if e != nil {
		return nil, e
	}
	expiry := a.now().UTC().Add(5 * time.Minute).Format(time.RFC3339Nano)
	reason := ""
	if requirements.MinReaderProtocol != "1" || requirements.PresentationSchemaVersion != "1" {
		reason = "unsupported_protocol"
	}
	if !includes(capabilities.SupportedDecisionSemantics, requirements.DecisionSemantics) {
		reason = "unsupported_decision_semantics"
	}
	for _, kind := range requirements.RequiredCueKinds {
		if !includes(capabilities.SupportedCueKinds, kind) {
			reason = "unsupported_cue"
		}
	}
	// D1 implements only this explicit renderer policy; a claimed hash alone can
	// never install an unknown fallback or drop unsupported interactions.
	if !includes(capabilities.Renderers, "static_2d") || requirements.ApprovedFallbackSemanticIdentity != generated.Static2DSemanticIdentity || !includes(capabilities.SupportedFallbackSemanticIdentities, requirements.ApprovedFallbackSemanticIdentity) {
		reason = "unapproved_fallback"
	}
	var result map[string]any
	if reason != "" {
		result = map[string]any{"admissionId": id, "status": "upgrade_required", "capabilitiesHash": capabilitiesHash, "requirementsHash": requirementsHash, "minReaderProtocol": "1", "reason": reason, "expiresAt": expiry}
	} else {
		result = map[string]any{"admissionId": id, "protocolVersion": "1", "presentationSchemaVersion": "1", "clientKind": capabilities.ClientKind, "status": "admitted", "selectedRenderer": "static_2d", "fallbacks": []string{}, "capabilitiesHash": capabilitiesHash, "expiresAt": expiry, "requirementsHash": requirementsHash, "admittedMinReaderProtocol": "1", "decisionSemantics": requirements.DecisionSemantics, "selectedCueKinds": requirements.RequiredCueKinds, "approvedFallbackSemanticIdentity": requirements.ApprovedFallbackSemanticIdentity}
	}
	raw, e := json.Marshal(result)
	if e != nil {
		return nil, e
	}
	if a.validator.Validate("#/$defs/CompatibilityAdmission", raw) != nil {
		return nil, core.ErrInconsistent
	}
	return raw, nil
}
