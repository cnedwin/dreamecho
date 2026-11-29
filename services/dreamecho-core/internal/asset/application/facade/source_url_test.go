package facade

import (
	"strings"
	"testing"
)

func TestSourceDeclarationURLLegacyRules(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{"https://example.invalid/路径?q=雪", true}, {"http://example.invalid:80/", true}, {"https://example.invalid/%zz", false}, {"https://user@example.invalid/", false}, {"file:///private", false}, {"https:///missing", false}, {"https://example.invalid/" + strings.Repeat("a", 2048), false},
	} {
		if got := validSourceDeclarationURL(tc.raw); got != tc.valid {
			t.Errorf("%q got %v", tc.raw, got)
		}
	}
}
