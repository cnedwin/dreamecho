package facade

import (
	"bytes"
	"encoding/json"
	"testing"
)

type routingSnapshotMutationValidator struct {
	inner  CanonicalValidator
	mutate func()
}

func (v routingSnapshotMutationValidator) Validate(definition string, raw []byte) error {
	if err := v.inner.Validate(definition, raw); err != nil {
		return err
	}
	v.mutate()
	return nil
}

func TestRoutingCodecSnapshotsCallerInputBeforeValidation(t *testing.T) {
	for _, entry := range []struct {
		name    string
		fixture string
		field   string
		decode  func(*RoutingCodec, []byte) ([]byte, error)
	}{
		{"admission", "RoutingAdmissionRequestV1", "commandIdempotencyKey", func(c *RoutingCodec, raw []byte) ([]byte, error) {
			v, err := c.DecodeAdmission(raw)
			return v.CanonicalRequestJSON, err
		}},
		{"evidence", "RoutingExecutionEvidenceReceiptV1", "contentHash", func(c *RoutingCodec, raw []byte) ([]byte, error) {
			v, err := c.DecodeEvidence(raw)
			return v.CanonicalReceiptJSON, err
		}},
		{"original", "RoutingAttemptOriginalResultV1", "contentHash", func(c *RoutingCodec, raw []byte) ([]byte, error) {
			v, err := c.DecodeOriginal(raw)
			return v.CanonicalResultJSON, err
		}},
	} {
		t.Run(entry.name, func(t *testing.T) {
			caller := routingCodecJSON(t, routingCodecObject(t, routingCodecFixture(t, entry.fixture)))
			before := bytes.Clone(caller)
			expected, err := entry.decode(NewRoutingCodec(routingCodecValidator(t)), before)
			if err != nil {
				t.Fatal("actual canonical fixture rejected:", err)
			}
			field, _ := json.Marshal(entry.field)
			needle := append(field, ':', '"')
			start := bytes.LastIndex(caller, needle) + len(needle)
			if start < len(needle) {
				t.Fatal("fixture field missing")
			}
			end := bytes.IndexByte(caller[start:], '"') + start
			if end <= start {
				t.Fatal("fixture string missing")
			}
			mutated := false
			validator := routingSnapshotMutationValidator{inner: routingCodecValidator(t), mutate: func() {
				if caller[end-1] == '0' {
					caller[end-1] = '1'
				} else {
					caller[end-1] = '0'
				}
				mutated = true
			}}
			actual, err := entry.decode(NewRoutingCodec(validator), caller)
			if !mutated || bytes.Equal(caller, before) {
				t.Fatal("test did not mutate the separate caller buffer")
			}
			if err != nil || !bytes.Equal(actual, expected) {
				t.Fatalf("caller mutation during validation changed captured input: %v", err)
			}
		})
	}
}
