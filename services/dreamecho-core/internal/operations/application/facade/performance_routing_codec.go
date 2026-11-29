package facade

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"unicode/utf8"

	"dreamecho.local/core/internal/operations/domain"
)

const (
	routingOriginalResultRawBytes = 65536
	routingFrozenSelectionBytes   = 262144
	routingAdmissionHashKind      = "dreamecho.operations.routing_attempt.admit.v1"
	routingOriginalHashKind       = "dreamecho.operations.routing_attempt.original.v1"
	routingEvidenceHashKind       = "dreamecho.operations.routing_execution_evidence.v1"
)

// RoutingCodec decodes private metadata only. Its validator checks the actual
// canonical raw contract before JSON number spellings or object keys change.
type RoutingCodec struct{ validator CanonicalValidator }

func NewRoutingCodec(validator CanonicalValidator) *RoutingCodec {
	return &RoutingCodec{validator: validator}
}

func (c *RoutingCodec) DecodeAdmission(raw []byte) (DecodedRoutingAdmission, error) {
	canonicalRequest, err := c.decode(raw, "RoutingAdmissionRequestV1", domain.MaxRoutingAdmissionBytes)
	if err != nil {
		return DecodedRoutingAdmission{}, err
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(canonicalRequest, &object) != nil {
		return DecodedRoutingAdmission{}, domain.ErrRoutingInvalid
	}
	if len(object["frozenSelection"]) > routingFrozenSelectionBytes {
		return DecodedRoutingAdmission{}, domain.ErrRoutingBudget
	}
	for _, entry := range []struct {
		field string
		kind  string
		limit int
	}{
		{"priorAttempt", routingOriginalHashKind, domain.MaxRoutingOriginalBytes},
		{"priorExecutionEvidence", routingEvidenceHashKind, domain.MaxRoutingEvidenceBytes},
	} {
		if value := object[entry.field]; !bytes.Equal(value, []byte("null")) {
			if err := routingVerifyEnvelope(value, entry.kind, entry.limit); err != nil {
				return DecodedRoutingAdmission{}, err
			}
		}
	}
	var request domain.RoutingAdmissionRequest
	if json.Unmarshal(canonicalRequest, &request) != nil {
		return DecodedRoutingAdmission{}, domain.ErrRoutingInvalid
	}
	// Only this transport command key is excluded. Every business field, including
	// claimed configuration, prior metadata and physical-attempt IDs, stays bound.
	delete(object, "commandIdempotencyKey")
	fingerprintJSON, err := json.Marshal(struct {
		Kind    string                     `json:"kind"`
		Request map[string]json.RawMessage `json:"request"`
	}{routingAdmissionHashKind, object})
	if err != nil {
		return DecodedRoutingAdmission{}, domain.ErrRoutingInvalid
	}
	fingerprint, err := canonicalHash(fingerprintJSON)
	if err != nil {
		return DecodedRoutingAdmission{}, domain.ErrRoutingInvalid
	}
	return DecodedRoutingAdmission{Request: request, CanonicalRequestJSON: append([]byte{}, canonicalRequest...), RequestFingerprint: fingerprint}, nil
}

func (c *RoutingCodec) DecodeEvidence(raw []byte) (DecodedRoutingEvidence, error) {
	canonicalReceipt, err := c.decode(raw, "RoutingExecutionEvidenceReceiptV1", domain.MaxRoutingEvidenceBytes)
	if err != nil {
		return DecodedRoutingEvidence{}, err
	}
	if err := routingVerifyEnvelope(canonicalReceipt, routingEvidenceHashKind, domain.MaxRoutingEvidenceBytes); err != nil {
		return DecodedRoutingEvidence{}, err
	}
	var receipt domain.RoutingExecutionEvidenceReceipt
	if json.Unmarshal(canonicalReceipt, &receipt) != nil {
		return DecodedRoutingEvidence{}, domain.ErrRoutingInvalid
	}
	return DecodedRoutingEvidence{Receipt: receipt, CanonicalReceiptJSON: append([]byte{}, canonicalReceipt...)}, nil
}

func (c *RoutingCodec) DecodeOriginal(raw []byte) (DecodedRoutingOriginal, error) {
	canonicalResult, err := c.decode(raw, "RoutingAttemptOriginalResultV1", routingOriginalResultRawBytes)
	if err != nil {
		return DecodedRoutingOriginal{}, err
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(canonicalResult, &object) != nil {
		return DecodedRoutingOriginal{}, domain.ErrRoutingInvalid
	}
	if original, located := object["original"]; located {
		if err := routingVerifyEnvelope(original, routingOriginalHashKind, domain.MaxRoutingOriginalBytes); err != nil {
			return DecodedRoutingOriginal{}, err
		}
	}
	var result domain.RoutingAttemptOriginalResult
	if json.Unmarshal(canonicalResult, &result) != nil {
		return DecodedRoutingOriginal{}, domain.ErrRoutingInvalid
	}
	return DecodedRoutingOriginal{Result: result, CanonicalResultJSON: append([]byte{}, canonicalResult...)}, nil
}

func (c *RoutingCodec) decode(raw []byte, definition string, limit int) ([]byte, error) {
	if c == nil || !routingValidatorConfigured(c.validator) {
		return nil, domain.ErrRoutingNotConfigured
	}
	if len(raw) > limit {
		return nil, domain.ErrRoutingBudget
	}
	// Capture caller-owned bytes before invoking any dependency. Validation,
	// normalization and fingerprinting must observe one immutable input.
	raw = bytes.Clone(raw)
	if err := routingScanInput(raw, limit); err != nil {
		return nil, err
	}
	if c.validator.Validate("#/$defs/"+definition, raw) != nil {
		return nil, domain.ErrRoutingInvalid
	}
	value, err := canonical(raw)
	if err != nil {
		return nil, domain.ErrRoutingInvalid
	}
	if len(value) > limit {
		return nil, domain.ErrRoutingBudget
	}
	return value, nil
}

func routingValidatorConfigured(validator CanonicalValidator) bool {
	if validator == nil {
		return false
	}
	// An interface can contain a nil concrete dependency. Check only nilable
	// kinds here; a failed dependency must not reach the validator's method.
	value := reflect.ValueOf(validator)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
		return !value.IsNil()
	default:
		return true
	}
}

// routingScanInput bounds this private protocol before schema validation or JCS.
// Object keys do not count as JSON values; raw keys and number lexemes remain
// untouched for the actual validator's duplicate, Unicode and shape checks.
func routingScanInput(raw []byte, limit int) error {
	if len(raw) > limit {
		return domain.ErrRoutingBudget
	}
	if !utf8.Valid(raw) {
		return domain.ErrRoutingInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	values := 0
	var visit func(int) error
	visit = func(depth int) error {
		values++
		if values > domain.MaxRoutingJSONValues {
			return domain.ErrRoutingBudget
		}
		token, err := decoder.Token()
		if err != nil {
			return domain.ErrRoutingInvalid
		}
		delimiter, container := token.(json.Delim)
		if !container {
			return nil
		}
		if delimiter != '{' && delimiter != '[' {
			return domain.ErrRoutingInvalid
		}
		depth++
		if depth > domain.MaxRoutingJSONDepth {
			return domain.ErrRoutingBudget
		}
		for decoder.More() {
			if delimiter == '{' {
				key, err := decoder.Token()
				if _, ok := key.(string); err != nil || !ok {
					return domain.ErrRoutingInvalid
				}
			}
			if err := visit(depth); err != nil {
				return err
			}
		}
		end, err := decoder.Token()
		if err != nil || (delimiter == '{' && end != json.Delim('}')) || (delimiter == '[' && end != json.Delim(']')) {
			return domain.ErrRoutingInvalid
		}
		return nil
	}
	if err := visit(0); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return domain.ErrRoutingInvalid
	}
	return nil
}

func routingVerifyEnvelope(raw []byte, kind string, limit int) error {
	// raw comes from the complete canonical validated request. This enforces
	// both the canonical body budget and the stricter whole stored envelope cap.
	if len(raw) > limit {
		return domain.ErrRoutingBudget
	}
	var envelope struct {
		Body        json.RawMessage `json:"body"`
		ContentHash string          `json:"contentHash"`
	}
	if json.Unmarshal(raw, &envelope) != nil || len(envelope.Body) == 0 {
		return domain.ErrRoutingInvalid
	}
	value, err := json.Marshal(struct {
		Kind string          `json:"kind"`
		Body json.RawMessage `json:"body"`
	}{kind, envelope.Body})
	if err != nil {
		return domain.ErrRoutingInvalid
	}
	actual, err := canonicalHash(value)
	if err != nil || actual != envelope.ContentHash {
		return domain.ErrRoutingInvalid
	}
	return nil
}
