package facade

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// ApplyGenerationAdoptionField replaces one explicit field and preserves every
// other value. This is no permission or whole-definition validation: the caller
// must first read an authorized RESULT and run the normal target decoder after
// this operation, inside the same owner/governance/CAS transaction.
func ApplyGenerationAdoptionField(field string, definition, payload []byte) ([]byte, error) {
	if field != "publicDescription" && field != "tags" && field != "synopsis" {
		return nil, ErrInvalid
	}
	canonical, e := generationCanonical(definition)
	if e != nil {
		return nil, ErrInvalid
	}
	result, e := generationCanonical(payload)
	if e != nil {
		return nil, ErrInvalid
	}
	var body, source map[string]json.RawMessage
	if json.Unmarshal(canonical, &body) != nil || body == nil || body[field] == nil || json.Unmarshal(result, &source) != nil || len(source) != 2 {
		return nil, ErrInvalid
	}
	var kind string
	if json.Unmarshal(source["kind"], &kind) != nil {
		return nil, ErrInvalid
	}
	key := "text"
	if field == "tags" {
		key = "tags"
		var tags []string
		if kind != "tags" || json.Unmarshal(source[key], &tags) != nil || tags == nil || len(tags) > 16 {
			return nil, ErrInvalid
		}
		seen := map[string]bool{}
		for _, tag := range tags {
			if !utf8.ValidString(tag) || utf8.RuneCountInString(tag) < 1 || utf8.RuneCountInString(tag) > 40 || strings.TrimSpace(tag) == "" || seen[tag] {
				return nil, ErrInvalid
			}
			seen[tag] = true
		}
	} else {
		var text string
		if kind != "text" || json.Unmarshal(source[key], &text) != nil || !utf8.ValidString(text) || utf8.RuneCountInString(text) < 1 || utf8.RuneCountInString(text) > 65536 {
			return nil, ErrInvalid
		}
	}
	if source[key] == nil {
		return nil, ErrInvalid
	}
	body[field] = append([]byte{}, source[key]...)
	return generationCanonicalValue(body)
}
