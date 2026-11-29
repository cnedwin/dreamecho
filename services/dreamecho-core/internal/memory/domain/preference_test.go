package domain

import (
	"strings"
	"testing"
)

func TestExplicitAddressPreservesValidScalarsAndRejectsControls(t *testing.T) {
	for _, value := range []string{"", "\x00A", "A\n", "A\x7f", " ", "\u0085\u00a0\u1680\u2000\u2028\u2029\u202f\u205f\u3000", strings.Repeat("A", 81), string([]byte{0xed, 0xa0, 0x80})} {
		if ValidAddress(value) {
			t.Errorf("invalid address accepted: %q", value)
		}
	}
	for _, value := range []string{"  莉莉  ", "e\u0301", strings.Repeat("😀", 80), "\ufeff", "A\u0085B"} {
		if !ValidAddress(value) {
			t.Errorf("valid unchanged scalar text refused: %q", value)
		}
	}
}
