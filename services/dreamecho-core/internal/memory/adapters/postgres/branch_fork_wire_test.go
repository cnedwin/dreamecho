package postgres

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"dreamecho.local/core/platform/wire"
)

func TestForkLineageWireNormalizesOnlyTimestamps(t *testing.T) {
	schema, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(schema)
	if e != nil {
		t.Fatal(e)
	}
	edge := map[string]any{"fromBranchId": "de_branch_00000000000000000000000000", "toBranchId": "de_branch_00000000000000000000000001", "forkAtEventSequence": float64(0), "snapshotHash": "sha256:0000000000000000000000000000000000000000000000000000000000000000", "snapshotCapturedAt": "2026-11-06T12:34:56.123456789+00:00"}
	original, _ := json.Marshal(edge)
	if v.Validate("#/$defs/BranchForkEdgeV1", original) == nil {
		t.Fatal("offset unexpectedly valid")
	}
	result, e := forkLineageWire([]any{edge})
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(result[0])
	if e = v.Validate("#/$defs/BranchForkEdgeV1", raw); e != nil {
		t.Fatal(e)
	}
	if result[0].(map[string]any)["snapshotCapturedAt"] != "2026-11-06T12:34:56.123456789Z" {
		t.Fatal("instant changed", result)
	}
	after, _ := json.Marshal(edge)
	if !reflect.DeepEqual(original, after) {
		t.Fatal("input changed")
	}
}
func TestForkLineageWireRejectsInvalid(t *testing.T) {
	for _, p := range [][]any{nil, {}, {map[string]any{}}, {map[string]any{"snapshotCapturedAt": "2026-01-01"}}, {map[string]any{"snapshotCapturedAt": "2026-01-01T00:00:00.1234567891Z"}}, {map[string]any{"snapshotCapturedAt": "2026-01-01T00:00:00+24:00"}}, make([]any, 17)} {
		if _, e := forkLineageWire(p); e == nil {
			t.Fatal("invalid path accepted", p)
		}
	}
}
