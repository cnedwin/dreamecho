package codec

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"dreamecho.local/core/internal/asset/domain"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

func legacyHash(v any) (string, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(h[:]), nil
}
func TestFingerprintLegacyCanonicalIdentity(t *testing.T) {
	for _, v := range []any{map[string]any{"z": "雪😀", "a": 1.0, "n": 1e-7}, map[string]any{"escape": "\u2028\n\"", "number": 9007199254740991.0}, map[string]any{"bad": math.NaN()}} {
		got, err := BuiltinVoiceFingerprint("dreamecho.provider_builtin_voice.submit.v1", v)
		want, oldErr := legacyHash(map[string]any{"kind": "dreamecho.provider_builtin_voice.submit.v1", "request": v})
		if (err != nil) != (oldErr != nil) || got != want {
			t.Fatalf("legacy mismatch %q %q %v %v", got, want, err, oldErr)
		}
	}
}
func TestImageVideoIdentityLegacyAndInvalid(t *testing.T) {
	h := "sha256:" + strings.Repeat("a", 64)
	id := domain.ImageVideoStageIdentity{SchemaVersion: "2", OperationID: "de_perfop_" + strings.Repeat("0", 26), ProviderCallID: "de_providercall_" + strings.Repeat("0", 26), OwnerScopeHash: h, RequestHash: h, ConfigurationHash: h, InputHash: h, SourceHash: h, OutputRightsHash: h}
	got, err := ImageVideoIdentityHash(id)
	want, oldErr := legacyHash(id)
	if err != nil || oldErr != nil || got != want {
		t.Fatalf("legacy mismatch %q %q %v %v", got, want, err, oldErr)
	}
	id.InputHash = "invalid"
	if _, err = ImageVideoIdentityHash(id); err == nil {
		t.Fatal("invalid identity accepted")
	}
}
