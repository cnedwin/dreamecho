package cursor_test

import (
	adapter "dreamecho.local/core/internal/operations/adapters/cursor"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func validator(t *testing.T) *wire.Validator {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestCursorIsOpaqueAuthenticatedAndDetachedFromCallerKey(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	v := validator(t)
	codec, e := adapter.NewCodec(key, v)
	if e != nil {
		t.Fatal(e)
	}
	key[0] = 'x'
	binding := core.StreamCursorBinding{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("1", 26), SessionEpoch: 3, RunID: "de_run_" + strings.Repeat("2", 26), LastSequence: 0, AudienceRevision: 1, DeletionEpoch: 2, PermissionRevision: 4, ExpiresAt: time.Now().UTC().Add(time.Minute).Truncate(time.Microsecond)}
	token, e := codec.Seal(binding)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(token, binding.PrincipalID) || strings.Contains(token, binding.RunID) {
		t.Fatal("cursor exposed plaintext identities")
	}
	got, e := codec.Open(token)
	if e != nil || got != binding {
		t.Fatal("cursor roundtrip", e)
	}
	next, e := codec.Seal(binding)
	if e != nil || next == token {
		t.Fatal("cursor nonces were reused", e)
	}
	other, _ := adapter.NewCodec([]byte(strings.Repeat("z", 32)), v)
	if _, e = other.Open(token); e == nil {
		t.Fatal("another service key opened cursor")
	}
	for _, bad := range []string{"0", token + "=", token[:len(token)-3] + "AAA", strings.Replace(token, "de_cursor_v1_", "de_cursor_v2_", 1)} {
		if _, e = codec.Open(bad); e == nil {
			t.Fatal("tampered cursor accepted")
		}
	}
}
func TestCursorRejectsUnconfiguredAndInvalidBindings(t *testing.T) {
	v := validator(t)
	if _, e := adapter.NewCodec([]byte("short"), v); e == nil {
		t.Fatal("short key accepted")
	}
	if _, e := adapter.NewCodec([]byte(strings.Repeat("k", 32)), nil); e == nil {
		t.Fatal("missing schema accepted")
	}
	codec, _ := adapter.NewCodec([]byte(strings.Repeat("k", 32)), v)
	if _, e := codec.Seal(core.StreamCursorBinding{}); e == nil {
		t.Fatal("invalid binding sealed")
	}
}
