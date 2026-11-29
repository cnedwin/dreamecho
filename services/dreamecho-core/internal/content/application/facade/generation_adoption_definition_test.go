package facade

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestGenerationAdoptionDefinitionPreservesEveryOtherField(t *testing.T) {
	for _, field := range []string{"publicDescription", "tags", "synopsis"} {
		t.Run(field, func(t *testing.T) {
			before := []byte(`{"schemaVersion":"3","publicDescription":"old","tags":["old"],"synopsis":"old world","extensions":{"zero":0,"no":false,"none":null,"nfd":"é","number":9007199254740991},"other":{"nested":[1,2,3]}}`)
			original := bytes.Clone(before)
			payload := []byte(`{"kind":"text","text":"Generated é 🌌"}`)
			if field == "tags" {
				payload = []byte(`{"kind":"tags","tags":["quiet","bookshop"]}`)
			}
			next, err := ApplyGenerationAdoptionField(field, before, payload)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, original) {
				t.Fatal("caller definition mutated")
			}
			var a, b map[string]json.RawMessage
			if json.Unmarshal(before, &a) != nil || json.Unmarshal(next, &b) != nil {
				t.Fatal("invalid definition")
			}
			delete(a, field)
			delete(b, field)
			ra, _ := generationCanonicalValue(a)
			rb, _ := generationCanonicalValue(b)
			if !bytes.Equal(ra, rb) {
				t.Fatal("unrelated fields or extensions were lost")
			}
		})
	}
}

func TestGenerationAdoptionDefinitionRejectsWrongOrUnclosedCandidate(t *testing.T) {
	definition := []byte(`{"publicDescription":"old","tags":[],"synopsis":"old"}`)
	cases := []struct{ field, payload string }{
		{"displayName", `{"kind":"text","text":"no"}`},
		{"tags", `{"kind":"text","text":"no"}`},
		{"synopsis", `{"kind":"tags","tags":[]}`},
		{"publicDescription", `{"kind":"text","text":"no","grant":true}`},
		{"tags", `{"kind":"tags","tags":["duplicate","duplicate"]}`},
		{"publicDescription", `{"kind":"text","text":"a","text":"b"}`},
	}
	for _, c := range cases {
		if _, err := ApplyGenerationAdoptionField(c.field, definition, []byte(c.payload)); err == nil {
			t.Fatalf("invalid candidate adopted for %s", c.field)
		}
	}
}
