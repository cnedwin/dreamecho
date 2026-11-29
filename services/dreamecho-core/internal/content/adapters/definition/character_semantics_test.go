package definition

import "testing"

func TestCharacterMaterialURLDoesNotDependOnSchemaForBackslashOrPort(t *testing.T) {
	for _, raw := range []string{`https://example.com/foo\bar`, `https://example.com:65536/image`, `https://example.com:99999/image`, `https://[127.0.0.1]/image`} {
		if validCharacterMaterialURL(raw) {
			t.Errorf("semantic URI admission accepted cross-platform-invalid declaration %q", raw)
		}
	}
}
