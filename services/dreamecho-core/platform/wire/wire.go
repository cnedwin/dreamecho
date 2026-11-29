// Package wire validates the canonical machine contract at transport boundaries.
// It owns no business decisions and never loads schemas from the network.
package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/dlclark/regexp2"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const rootID = "urn:dreamecho:schema:root:v1"

// CanonicalHash binds business JSON across Go, Python and clients using RFC8785.
// Duplicate keys, trailing documents and nonfinite numbers are rejected first.
func CanonicalHash(raw []byte) (string, error) {
	// The reference implementation admits only object/array roots. A single
	// element wrapper extends it to every JSON value without changing an
	// object's canonical bytes. Validate the original first so comma injection
	// and multiple root documents cannot become a valid wrapped array.
	if !json.Valid(raw) {
		return "", errors.New("invalid canonical JSON document")
	}
	wrapped := make([]byte, 0, len(raw)+2)
	wrapped = append(wrapped, '[')
	wrapped = append(wrapped, raw...)
	wrapped = append(wrapped, ']')
	canonical, err := jsoncanonicalizer.Transform(wrapped)
	if err != nil {
		return "", fmt.Errorf("invalid canonical JSON: %w", err)
	}
	canonical = canonical[1 : len(canonical)-1]
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

type offlineLoader struct{}

func (offlineLoader) Load(_ string) (any, error) {
	return nil, errors.New("unregistered schema resource; external loading forbidden")
}

type boundedPattern struct{ pattern *regexp2.Regexp }

func (p boundedPattern) MatchString(s string) bool {
	matched, err := p.pattern.MatchString(s)
	return err == nil && matched
}
func (p boundedPattern) String() string { return p.pattern.String() }
func compilePattern(pattern string) (jsonschema.Regexp, error) {
	re, err := regexp2.Compile(pattern, regexp2.ECMAScript)
	if err != nil {
		return nil, err
	}
	re.MatchTimeout = 20 * time.Millisecond
	return boundedPattern{re}, nil
}

// Validator is immutable and safe for concurrent requests after construction.
type Validator struct{ definitions map[string]*jsonschema.Schema }

func NewValidator(raw []byte) (*Validator, error) {
	if _, err := CanonicalHash(raw); err != nil {
		return nil, err
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	object, ok := document.(map[string]any)
	if !ok || object["$id"] != rootID {
		return nil, errors.New("unexpected canonical schema identity")
	}
	defs, ok := object["$defs"].(map[string]any)
	if !ok || len(defs) == 0 {
		return nil, errors.New("empty canonical definition inventory")
	}
	c := jsonschema.NewCompiler()
	c.UseLoader(offlineLoader{})
	c.UseRegexpEngine(compilePattern)
	c.AssertFormat()
	c.DefaultDraft(jsonschema.Draft2020)
	if err = c.AddResource(rootID, document); err != nil {
		return nil, err
	}
	validator := &Validator{definitions: make(map[string]*jsonschema.Schema, len(defs))}
	for name := range defs {
		ref := "#/$defs/" + name
		compiled, err := c.Compile(rootID + ref)
		if err != nil {
			return nil, fmt.Errorf("compile %s: %w", name, err)
		}
		validator.definitions[ref] = compiled
	}
	return validator, nil
}

// Validate rejects ambiguous JSON before standard schema and format assertions.
// The returned error may contain user data; transports must return a stable
// redacted ProblemDetails and must not log this error verbatim.
func (v *Validator) Validate(ref string, raw []byte) error {
	if !strings.HasPrefix(ref, "#/$defs/") {
		return errors.New("unknown schema definition")
	}
	schema, ok := v.definitions[ref]
	if !ok {
		return errors.New("unknown schema definition")
	}
	if _, err := CanonicalHash(raw); err != nil {
		return err
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	return schema.Validate(value)
}
