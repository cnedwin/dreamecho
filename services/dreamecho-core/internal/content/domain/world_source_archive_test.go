package domain

import (
	"strings"
	"testing"
)

func TestOriginalWorldArchiveLexicalAndStructuralBudgets(t *testing.T) {
	valid := `{"decimal":900719925474099312345,"nested":{"x":1}}`
	if e := validateWorldArchiveJSON(valid); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{`{"a":1,"\u0061":2}`, `{"x":"\ud800"}`, `{"x":"\udc00"}`, `[]`, `{} {}`, `{"` + strings.Repeat("a", 1025) + `":1}`} {
		if validateWorldArchiveJSON(raw) == nil {
			t.Fatalf("invalid source accepted: %.100s", raw)
		}
	}
	if validateWorldArchiveJSON(`{"x":"\ud83d\ude00"}`) != nil {
		t.Fatal("valid surrogate pair rejected")
	}
}
