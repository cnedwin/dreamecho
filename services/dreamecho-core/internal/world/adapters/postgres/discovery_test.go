package postgres_test

import (
	"strings"
	"testing"

	worldadapter "dreamecho.local/core/internal/world/adapters/postgres"
)

func TestCreationFingerprintBindsCanonicalWholeRequestAndOperation(t *testing.T) {
	a := []byte(`{"publishedContentVersion":"sha256:` + strings.Repeat("a", 64) + `","locale":"en-US","clientCapabilities":{"n":1.0,"text":"雪"}}`)
	b := []byte(`{"clientCapabilities":{"text":"\u96ea","n":1},"locale":"en-US","publishedContentVersion":"sha256:` + strings.Repeat("a", 64) + `"}`)
	left, err := worldadapter.CreationFingerprint(a)
	if err != nil {
		t.Fatal(err)
	}
	right, err := worldadapter.CreationFingerprint(b)
	if err != nil {
		t.Fatal(err)
	}
	if left != right {
		t.Fatal("equivalent RFC8785 JSON disagrees")
	}
	changed := []byte(strings.Replace(string(a), "en-US", "ja-JP", 1))
	different, err := worldadapter.CreationFingerprint(changed)
	if err != nil {
		t.Fatal(err)
	}
	if left == different {
		t.Fatal("request field not bound")
	}
	for _, invalid := range []string{`{"locale":"en-US","locale":"ja-JP"}`, `{} {}`, `{"n":NaN}`, `{"text":"\ud800"}`} {
		if _, e := worldadapter.CreationFingerprint([]byte(invalid)); e == nil {
			t.Fatalf("ambiguous identity accepted: %s", invalid)
		}
	}
}
