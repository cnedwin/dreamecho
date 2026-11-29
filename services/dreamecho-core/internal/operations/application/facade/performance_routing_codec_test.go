package facade

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
)

var routingCodecValidatorOnce sync.Once
var routingCodecActualValidator *wire.Validator
var routingCodecValidatorError error

func routingCodecFixture(t *testing.T, name string) []byte {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "contracts", "examples", "accepted", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func routingCodecValidator(t *testing.T) *wire.Validator {
	t.Helper()
	routingCodecValidatorOnce.Do(func() {
		root := filepath.Join("..", "..", "..", "..", "..", "..")
		var raw []byte
		raw, routingCodecValidatorError = os.ReadFile(filepath.Join(root, "contracts", "json-schema", "dreamecho.schema.json"))
		if routingCodecValidatorError == nil {
			routingCodecActualValidator, routingCodecValidatorError = wire.NewValidator(raw)
		}
	})
	if routingCodecValidatorError != nil {
		t.Fatal(routingCodecValidatorError)
	}
	return routingCodecActualValidator
}

func routingCodecObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var value map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func routingCodecJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRoutingCodecAdmissionValidatesActualRawClosedContract(t *testing.T) {
	codec := NewRoutingCodec(routingCodecValidator(t))
	valid := routingCodecFixture(t, "RoutingAdmissionRequestV1")
	if _, err := codec.DecodeAdmission(valid); err != nil {
		t.Fatalf("canonical admission fixture rejected: %v", err)
	}
	for _, change := range []struct {
		name string
		edit func(map[string]any)
	}{
		{"unknown", func(v map[string]any) { v["runtimeBody"] = "must never be adopted" }},
		{"missing-required-null", func(v map[string]any) { delete(v, "priorAttempt") }},
		{"null-authority", func(v map[string]any) { v["expectedAuthority"] = nil }},
		{"unsafe-counter", func(v map[string]any) {
			v["expectedAuthority"].(map[string]any)["operationFence"] = json.Number("9007199254740992")
		}},
		{"fractional-counter", func(v map[string]any) { v["expectedAuthority"].(map[string]any)["operationFence"] = json.Number("1.5") }},
		{"rounded-fractional-counter", func(v map[string]any) {
			v["expectedAuthority"].(map[string]any)["operationFence"] = json.Number("9007199254740991.1")
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			value := routingCodecObject(t, valid)
			change.edit(value)
			if _, err := codec.DecodeAdmission(routingCodecJSON(t, value)); err == nil {
				t.Fatal("malformed complete request was adopted")
			}
		})
	}
	compact := string(routingCodecJSON(t, routingCodecObject(t, valid)))
	for name, raw := range map[string][]byte{
		"duplicate":         []byte(strings.Replace(compact, `"schemaVersion":"1"`, `"schemaVersion":"1","schemaVersion":"1"`, 1)),
		"escaped-duplicate": []byte(strings.Replace(compact, `"schemaVersion":"1"`, `"schemaVersion":"1","schema\u0056ersion":"1"`, 1)),
		"trailing-document": append(append([]byte{}, valid...), []byte(` {}`)...),
		"invalid-utf8":      []byte(strings.Replace(compact, "routing-foundation-test", string([]byte{0xff}), 1)),
		"lone-surrogate":    []byte(strings.Replace(compact, `"routing-foundation-test"`, `"\ud800"`, 1)),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := codec.DecodeAdmission(raw); err == nil {
				t.Fatal("ambiguous raw request was normalized into acceptance")
			}
		})
	}
}

func TestRoutingCodecWithoutActualValidatorFailsClosed(t *testing.T) {
	valid := routingCodecFixture(t, "RoutingAdmissionRequestV1")
	for _, codec := range []*RoutingCodec{nil, {}, NewRoutingCodec(nil)} {
		if _, err := codec.DecodeAdmission(valid); err == nil {
			t.Fatal("uninitialized codec accepted an admission")
		}
		if _, err := codec.DecodeEvidence(routingCodecFixture(t, "RoutingExecutionEvidenceReceiptV1")); err == nil {
			t.Fatal("uninitialized codec accepted evidence")
		}
		if _, err := codec.DecodeOriginal(routingCodecFixture(t, "RoutingAttemptOriginalResultV1")); err == nil {
			t.Fatal("uninitialized codec accepted an original")
		}
	}
}

func TestRoutingCodecTypedNilActualValidatorFailsClosedWithoutPanic(t *testing.T) {
	var validator *wire.Validator
	codec := NewRoutingCodec(validator)
	for _, row := range []struct {
		name    string
		fixture string
		decode  func([]byte) error
	}{
		{"admission", "RoutingAdmissionRequestV1", func(raw []byte) error { _, e := codec.DecodeAdmission(raw); return e }},
		{"evidence", "RoutingExecutionEvidenceReceiptV1", func(raw []byte) error { _, e := codec.DecodeEvidence(raw); return e }},
		{"original", "RoutingAttemptOriginalResultV1", func(raw []byte) error { _, e := codec.DecodeOriginal(raw); return e }},
	} {
		t.Run(row.name, func(t *testing.T) {
			defer func() {
				if failure := recover(); failure != nil {
					t.Errorf("typed nil validator panicked instead of returning a finite unavailable error: %v", failure)
				}
			}()
			if err := row.decode(routingCodecFixture(t, row.fixture)); !errors.Is(err, domain.ErrRoutingNotConfigured) {
				t.Fatalf("typed nil validator did not fail unavailable: %v", err)
			}
		})
	}
}

func TestRoutingCodecAdmissionFingerprintExcludesOnlyTheCommandKey(t *testing.T) {
	codec := NewRoutingCodec(routingCodecValidator(t))
	raw := routingCodecFixture(t, "RoutingAdmissionRequestV1")
	decoded, err := codec.DecodeAdmission(raw)
	if err != nil {
		t.Fatal(err)
	}
	const golden = "sha256:1199611041d55fe167b2470bcf98ee37f4bc5d08903c09a722120cedbc45448d"
	if decoded.RequestFingerprint != golden {
		t.Fatalf("full-request canonical fingerprint differs from the published original: %s", decoded.RequestFingerprint)
	}
	for _, row := range []struct {
		name string
		edit func(map[string]any)
		same bool
	}{
		{"command-key", func(v map[string]any) { v["commandIdempotencyKey"] = "routing_command_fixture_0002" }, true},
		{"provider-key", func(v map[string]any) { v["providerIdempotencyKey"] = "routing_provider_fixture_0002" }, false},
		{"claimed-configuration", func(v map[string]any) {
			v["frozenSelection"].(map[string]any)["configurationHash"] = "sha256:" + strings.Repeat("0", 64)
		}, false},
		{"maximum-safe-fence", func(v map[string]any) {
			v["expectedAuthority"].(map[string]any)["operationFence"] = json.Number("9007199254740991")
		}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			value := routingCodecObject(t, raw)
			row.edit(value)
			changed, err := codec.DecodeAdmission(routingCodecJSON(t, value))
			if err != nil {
				t.Fatal(err)
			}
			if (changed.RequestFingerprint == golden) != row.same {
				t.Fatal("the fingerprint omitted a business field or included the command key")
			}
		})
	}
}

func TestRoutingCodecAdmissionKeepsDetachedCanonicalBytesAndExactUnicodeTimes(t *testing.T) {
	codec := NewRoutingCodec(routingCodecValidator(t))
	raw := routingCodecFixture(t, "RoutingAdmissionRequestV1")
	decoded, err := codec.DecodeAdmission(raw)
	if err != nil {
		t.Fatal(err)
	}
	canonicalBefore := append([]byte{}, decoded.CanonicalRequestJSON...)
	typedBefore := routingCodecJSON(t, decoded.Request)
	value := routingCodecObject(t, typedBefore)
	selection := value["frozenSelection"].(map[string]any)
	if selection["originalStartedAt"] != "2026-11-01T00:00:00.123456789Z" ||
		selection["originalDeadlineAt"] != "2026-11-01T00:02:00.123456789Z" {
		t.Fatal("nanosecond UTC lexemes were normalized or truncated")
	}
	label := selection["orderedModels"].([]any)[0].(map[string]any)["model"].(map[string]any)["label"].(map[string]any)
	if label["en"] != "Independent model é / é / 🌌" || selection["modeKey"] != nil || selection["governedExtraGrantHash"] != nil {
		t.Fatal("Unicode or required null values were defaulted")
	}
	for n := range raw {
		raw[n] = 'x'
	}
	if !bytes.Equal(decoded.CanonicalRequestJSON, canonicalBefore) || !bytes.Equal(routingCodecJSON(t, decoded.Request), typedBefore) {
		t.Fatal("source mutation changed the accepted metadata")
	}
	for n := range decoded.CanonicalRequestJSON {
		decoded.CanonicalRequestJSON[n] = 'y'
	}
	if !bytes.Equal(routingCodecJSON(t, decoded.Request), typedBefore) {
		t.Fatal("the returned typed request aliases the canonical byte slice")
	}
}

func TestRoutingCodecDeclaredReceiptAndOriginalHashesBindTheCompleteBody(t *testing.T) {
	codec := NewRoutingCodec(routingCodecValidator(t))
	evidence := routingCodecFixture(t, "RoutingExecutionEvidenceReceiptV1")
	original := routingCodecFixture(t, "RoutingAttemptOriginalResultV1")
	if _, err := codec.DecodeEvidence(evidence); err != nil {
		t.Fatalf("published receipt rejected: %v", err)
	}
	if _, err := codec.DecodeOriginal(original); err != nil {
		t.Fatalf("published original rejected: %v", err)
	}
	for _, row := range []struct {
		name string
		raw  []byte
		edit func(map[string]any)
		run  func([]byte) error
	}{
		{"receipt-hash", evidence, func(v map[string]any) { v["contentHash"] = "sha256:" + strings.Repeat("0", 64) }, func(raw []byte) error { _, e := codec.DecodeEvidence(raw); return e }},
		{"receipt-body", evidence, func(v map[string]any) { v["body"].(map[string]any)["recordedAt"] = "2026-11-01T00:00:02.123456789Z" }, func(raw []byte) error { _, e := codec.DecodeEvidence(raw); return e }},
		{"original-hash", original, func(v map[string]any) {
			v["original"].(map[string]any)["contentHash"] = "sha256:" + strings.Repeat("0", 64)
		}, func(raw []byte) error { _, e := codec.DecodeOriginal(raw); return e }},
		{"original-body", original, func(v map[string]any) {
			v["original"].(map[string]any)["body"].(map[string]any)["consumedAt"] = "2026-11-01T00:00:02.123456789Z"
		}, func(raw []byte) error { _, e := codec.DecodeOriginal(raw); return e }},
	} {
		t.Run(row.name, func(t *testing.T) {
			value := routingCodecObject(t, row.raw)
			row.edit(value)
			if err := row.run(routingCodecJSON(t, value)); err == nil {
				t.Fatal("a declared hash admitted an altered complete body")
			}
		})
	}
}

func routingCodecEvidenceReceipt(t *testing.T, evidence any) []byte {
	t.Helper()
	value := routingCodecObject(t, routingCodecFixture(t, "RoutingExecutionEvidenceReceiptV1"))
	body := value["body"].(map[string]any)
	body["evidence"] = evidence
	digest, err := wire.CanonicalHash(routingCodecJSON(t, map[string]any{"kind": "dreamecho.operations.routing_execution_evidence.v1", "body": body}))
	if err != nil {
		t.Fatal(err)
	}
	value["contentHash"] = digest
	return routingCodecJSON(t, value)
}

func TestRoutingCodecUnknownEvidenceAndOriginalAbsenceStayClosedMetadata(t *testing.T) {
	codec := NewRoutingCodec(routingCodecValidator(t))
	for _, output := range []string{"none", "partial", "unknown"} {
		raw := routingCodecEvidenceReceipt(t, map[string]any{"kind": "unknown", "outputState": output, "proof": nil})
		decoded, err := codec.DecodeEvidence(raw)
		if err != nil {
			t.Fatal(err)
		}
		value := routingCodecObject(t, routingCodecJSON(t, decoded.Receipt))
		evidence := value["body"].(map[string]any)["evidence"].(map[string]any)
		proof, present := evidence["proof"]
		if evidence["kind"] != "unknown" || evidence["outputState"] != output || !present || proof != nil {
			t.Fatal("UNKNOWN was defaulted, upgraded, or lost its required null")
		}
	}
	absent, err := codec.DecodeOriginal([]byte(`{"kind":"not_located"}`))
	if err != nil || string(routingCodecJSON(t, absent.Result)) != `{"kind":"not_located"}` {
		t.Fatalf("absence must stay an exact closed informational result: %v", err)
	}
	for _, raw := range []string{`{"kind":"not_located","original":null}`, `{"kind":"located","original":null}`, `{"kind":"unknown"}`} {
		if _, err := codec.DecodeOriginal([]byte(raw)); err == nil {
			t.Fatal("an uninitialized or mixed original branch was adopted")
		}
	}
	for _, proof := range []any{routingCodecObject(t, routingCodecFixture(t, "RoutingCoreZeroSendProofV1")), false, map[string]any{"trusted": true}} {
		if _, err := codec.DecodeEvidence(routingCodecEvidenceReceipt(t, map[string]any{"kind": "unknown", "outputState": "none", "proof": proof})); err == nil {
			t.Fatal("UNKNOWN accepted an incompatible or invented proof branch")
		}
	}
	if _, err := codec.DecodeEvidence(routingCodecEvidenceReceipt(t, map[string]any{"kind": "unknown", "outputState": "none"})); err == nil {
		t.Fatal("missing UNKNOWN proof was defaulted to required null")
	}
}

func TestRoutingCodecIngressRawLimitsRejectWholeInputBeforeNormalization(t *testing.T) {
	codec := NewRoutingCodec(routingCodecValidator(t))
	for _, row := range []struct {
		name    string
		fixture string
		limit   int
		decode  func([]byte) error
	}{
		{"admission", "RoutingAdmissionRequestV1", 294912, func(raw []byte) error { _, e := codec.DecodeAdmission(raw); return e }},
		{"evidence", "RoutingExecutionEvidenceReceiptV1", 16384, func(raw []byte) error { _, e := codec.DecodeEvidence(raw); return e }},
		{"original-result", "RoutingAttemptOriginalResultV1", 65536, func(raw []byte) error { _, e := codec.DecodeOriginal(raw); return e }},
	} {
		t.Run(row.name, func(t *testing.T) {
			raw := routingCodecFixture(t, row.fixture)
			atLimit := append(append([]byte{}, raw...), bytes.Repeat([]byte{' '}, row.limit-len(raw))...)
			if err := row.decode(atLimit); err != nil {
				t.Fatalf("exact raw ingress limit rejected: %v", err)
			}
			if err := row.decode(append(atLimit, ' ')); !errors.Is(err, domain.ErrRoutingBudget) {
				t.Fatalf("oversized raw input normalized into the budget: %v", err)
			}
		})
	}
}

func TestRoutingCodecScannerDepthAndValueLimitsPrecedeActualShapeValidation(t *testing.T) {
	codec := NewRoutingCodec(routingCodecValidator(t))
	for _, row := range []struct {
		name string
		raw  string
		want error
	}{
		{"64-container-layers", strings.Repeat("[", 64) + "0" + strings.Repeat("]", 64), domain.ErrRoutingInvalid},
		{"65-container-layers", strings.Repeat("[", 65) + "0" + strings.Repeat("]", 65), domain.ErrRoutingBudget},
		{"20000-values", "[" + strings.Repeat("0,", 19998) + "0]", domain.ErrRoutingInvalid},
		{"20001-values", "[" + strings.Repeat("0,", 19999) + "0]", domain.ErrRoutingBudget},
	} {
		t.Run(row.name, func(t *testing.T) {
			if _, err := codec.DecodeAdmission([]byte(row.raw)); !errors.Is(err, row.want) {
				t.Fatalf("wrong boundary or scanner/schema order: got %v want %v", err, row.want)
			}
		})
	}
	var object bytes.Buffer
	object.WriteByte('{')
	for n := 0; n < 10000; n++ {
		if n > 0 {
			object.WriteByte(',')
		}
		fmt.Fprintf(&object, `"k%d":0`, n)
	}
	object.WriteByte('}')
	if _, err := codec.DecodeAdmission(object.Bytes()); !errors.Is(err, domain.ErrRoutingInvalid) {
		t.Fatalf("object keys were incorrectly counted as JSON values: %v", err)
	}
}

func TestRoutingCodecAdmissionVerifiesDeclaredPriorEnvelopesWithoutGrantingTrust(t *testing.T) {
	codec := NewRoutingCodec(routingCodecValidator(t))
	request := routingCodecObject(t, routingCodecFixture(t, "RoutingAdmissionRequestV1"))
	request["priorAttempt"] = routingCodecObject(t, routingCodecFixture(t, "RoutingAttemptV1"))
	request["priorExecutionEvidence"] = routingCodecObject(t, routingCodecFixture(t, "RoutingExecutionEvidenceReceiptV1"))
	if _, err := codec.DecodeAdmission(routingCodecJSON(t, request)); err != nil {
		t.Fatalf("valid prior metadata rejected: %v", err)
	}
	for _, key := range []string{"priorAttempt", "priorExecutionEvidence"} {
		value := routingCodecObject(t, routingCodecJSON(t, request))
		value[key].(map[string]any)["contentHash"] = "sha256:" + strings.Repeat("0", 64)
		if _, err := codec.DecodeAdmission(routingCodecJSON(t, value)); !errors.Is(err, domain.ErrRoutingInvalid) {
			t.Fatalf("a prior envelope's declared content hash was treated as proof: %v", err)
		}
	}
}
