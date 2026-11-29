package httptransport

import (
	"encoding/json"
	"errors"

	"dreamecho.local/core/platform/wire"
)

type bodyRepresentation struct {
	Schema bodySchema `json:"schema"`
}

type bodyContent map[string]bodyRepresentation

func (c *bodyContent) UnmarshalJSON(raw []byte) error {
	if _, err := wire.CanonicalHash(raw); err != nil {
		return err
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return err
	}
	parsed := make(bodyContent, len(entries))
	for media, declaration := range entries {
		// Binary, multipart and event streams have dedicated handlers. Their
		// schemas must never be interpreted as this generic JSON boundary.
		if media != "application/json" && media != "application/problem+json" {
			var metadata struct {
				Schema map[string]json.RawMessage `json:"schema"`
			}
			if err := json.Unmarshal(declaration, &metadata); err != nil {
				return err
			}
			representation := bodyRepresentation{}
			if _, referenced := metadata.Schema["$ref"]; referenced {
				// Streaming uses its declared reference for typed control frames.
				if err := json.Unmarshal(declaration, &representation); err != nil {
					return err
				}
			}
			parsed[media] = representation
			continue
		}
		var representation bodyRepresentation
		if err := json.Unmarshal(declaration, &representation); err != nil {
			return err
		}
		parsed[media] = representation
	}
	*c = parsed
	return nil
}

// OpenAPI bodies use a canonical reference or a bounded union of references.
// Keep oneOf exclusivity distinct from anyOf's inclusive matching semantics.
type bodySchema struct {
	Ref   string       `json:"$ref"`
	OneOf []bodySchema `json:"oneOf"`
	AnyOf []bodySchema `json:"anyOf"`
}

func (s *bodySchema) UnmarshalJSON(raw []byte) error {
	if _, err := wire.CanonicalHash(raw); err != nil {
		return err
	}
	var members map[string]json.RawMessage
	if json.Unmarshal(raw, &members) != nil || len(members) != 1 {
		return errors.New("DreamEcho body schema requires exactly one supported declaration")
	}
	var parsed bodySchema
	for key, value := range members {
		var err error
		switch key {
		case "$ref":
			err = json.Unmarshal(value, &parsed.Ref)
		case "oneOf":
			err = json.Unmarshal(value, &parsed.OneOf)
		case "anyOf":
			err = json.Unmarshal(value, &parsed.AnyOf)
		default:
			return errors.New("DreamEcho body schema declaration is unsupported")
		}
		if err != nil {
			return err
		}
	}
	if !parsed.wellFormed(0) {
		return errors.New("DreamEcho body schema declaration is malformed")
	}
	*s = parsed
	return nil
}

func (s bodySchema) wellFormed(depth int) bool {
	if depth > 4 {
		return false
	}
	families := 0
	if s.Ref != "" {
		families++
	}
	if s.OneOf != nil {
		families++
	}
	if s.AnyOf != nil {
		families++
	}
	if families != 1 {
		return false
	}
	if s.Ref != "" {
		return true
	}
	variants := s.OneOf
	if s.AnyOf != nil {
		variants = s.AnyOf
	}
	if len(variants) == 0 || len(variants) > 32 {
		return false
	}
	for _, variant := range variants {
		if !variant.wellFormed(depth + 1) {
			return false
		}
	}
	return true
}

func (h *Handler) bodyMatches(s bodySchema, raw []byte) bool {
	if s.Ref != "" {
		return h.validator.Validate(schemaRef(s.Ref), raw) == nil
	}
	variants := s.OneOf
	if s.AnyOf != nil {
		variants = s.AnyOf
	}
	matches := 0
	for _, variant := range variants {
		if h.bodyMatches(variant, raw) {
			matches++
		}
	}
	if s.AnyOf != nil {
		return matches > 0
	}
	return matches == 1
}

func (h *Handler) validateBodySchema(s bodySchema, raw []byte) error {
	if !s.wellFormed(0) || !h.bodyMatches(s, raw) {
		return errors.New("DreamEcho contract body schema mismatch")
	}
	return nil
}
