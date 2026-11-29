package facade

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestCommunityCanonicalPreservesHistoricalJCSBytes(t *testing.T) {
	raw := json.RawMessage(`{"z":-0,"text":"中文","a":1e+2}`)
	got, err := Canonical(raw)
	want := []byte(`{"a":100,"text":"中文","z":0}`)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("canonical identity changed: %s %v", got, err)
	}
	if _, err := Canonical(make(chan int)); err == nil {
		t.Fatal("marshal failure ignored")
	}
}

func TestCommunityClosedJSONRejectsUnknownAndMalformedInput(t *testing.T) {
	for _, raw := range []string{
		`{"schemaVersion":"1","unexpected":true}`,
		`{"schemaVersion":"1","schemaVersion":"2"}`,
		`{"schemaVersion":"1"} {}`,
		`{`,
	} {
		var command Command
		if ClosedJSON([]byte(raw), &command) != ErrInvalid {
			t.Fatalf("unclosed input accepted: %s", raw)
		}
	}
	var command Command
	if err := ClosedJSON([]byte(`{"schemaVersion":"1"}`), &command); err != nil || command.SchemaVersion != "1" {
		t.Fatalf("valid input: %v", err)
	}
}
