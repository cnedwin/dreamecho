package facade_test

import (
	"dreamecho.local/core/internal/commerce/application/facade"
	"strings"
	"testing"
)

func TestQuoteIdentitiesBindTheWholeOperationAndActionSeparately(t *testing.T) {
	branch := "de_branch_" + strings.Repeat("0", 26)
	first := []byte(`{"action":{"branchId":"` + branch + `","intent":{"kind":"say","text":"雪"},"expectedWorldRevision":0.0}}`)
	reordered := []byte(`{"action":{"expectedWorldRevision":0,"intent":{"text":"\u96ea","kind":"say"},"branchId":"` + branch + `"}}`)
	// Canonical JSON gives mathematically integral numeric spellings one identity.
	a, e := facade.QuoteRequestFingerprint(first)
	if e != nil {
		t.Fatal(e)
	}
	b, e := facade.QuoteRequestFingerprint(reordered)
	if e != nil {
		t.Fatal(e)
	}
	if a != b {
		t.Fatal("equivalentJSONoperationdisagrees")
	}
	action, e := facade.QuoteActionFingerprint(first)
	if e != nil {
		t.Fatal(e)
	}
	if a == action {
		t.Fatal("operationandactionidentitycollapsed")
	}
	changed := []byte(strings.Replace(string(first), "雪", "another", 1))
	c, e := facade.QuoteRequestFingerprint(changed)
	if e != nil {
		t.Fatal(e)
	}
	if c == a {
		t.Fatal("intentbodyunbound")
	}
	invalid := []string{`{"action":{"branchId":"` + branch + `","intent":{"kind":"say","text":"hello"}}}`, `{"action":{"branchId":"` + branch + `","intent":{"kind":"say","text":"hello"},"expectedWorldRevision":null}}`, `{"action":{"branchId":"` + branch + `","intent":{},"expectedWorldRevision":9007199254740992}}`, `{"action":{},"action":{}}`, `{} {}`, `{"action":{},"extra":true}`}
	for _, raw := range invalid {
		if _, e := facade.QuoteRequestFingerprint([]byte(raw)); e == nil {
			t.Fatalf("ambiguousquoterequestaccepted: %s", raw)
		}
	}
}
