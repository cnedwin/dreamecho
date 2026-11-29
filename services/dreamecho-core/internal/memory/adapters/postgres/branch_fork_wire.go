package postgres

import (
	"dreamecho.local/core/internal/memory/domain"
	"regexp"
	"time"
)

var forkWireTimestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

// forkLineageWire returns a copied path with equivalent UTC instants for the
// strict wire contract; stored lineage and its attestation are untouched.
func forkLineageWire(path []any) ([]any, error) {
	if len(path) < 1 || len(path) > 16 {
		return nil, domain.ErrInvalid
	}
	out := make([]any, len(path))
	for i, value := range path {
		edge, ok := value.(map[string]any)
		if !ok {
			return nil, domain.ErrInvalid
		}
		raw, ok := edge["snapshotCapturedAt"].(string)
		if !ok || !forkWireTimestamp.MatchString(raw) {
			return nil, domain.ErrInvalid
		}
		instant, e := time.Parse(time.RFC3339Nano, raw)
		if e != nil {
			return nil, domain.ErrInvalid
		}
		copyEdge := make(map[string]any, len(edge))
		for k, v := range edge {
			copyEdge[k] = v
		}
		copyEdge["snapshotCapturedAt"] = instant.UTC().Format(time.RFC3339Nano)
		out[i] = copyEdge
	}
	return out, nil
}
