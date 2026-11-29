package facade

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAuthorGenerationExecutionBudgetPreservesDefaultAndBounds(t *testing.T) {
	for _, v := range []time.Duration{0, time.Second, 3 * time.Second, 5 * time.Minute} {
		got, e := authorGenerationExecutionBudget(v)
		want := v
		if want == 0 {
			want = 5 * time.Minute
		}
		if e != nil || got != want {
			t.Fatal("server execution budget", v, got, e)
		}
	}
	for _, v := range []time.Duration{-time.Second, time.Nanosecond, 999 * time.Millisecond, 5*time.Minute + time.Nanosecond} {
		if _, e := authorGenerationExecutionBudget(v); e == nil {
			t.Fatal("unbounded server execution budget", v)
		}
	}
}
func TestAuthorGenerationExecutionBudgetCannotBeSuppliedByClient(t *testing.T) {
	v := routingCodecValidator(t)
	raw := routingCodecFixture(t, "CreateAuthoringPerformanceOperationRequestV1")
	if e := v.Validate("#/$defs/CreateAuthoringPerformanceOperationRequestV1", raw); e != nil {
		t.Fatal("original request", e)
	}
	for _, key := range []string{"executionBudget", "ExecutionBudget", "executionDeadlineAt"} {
		var request map[string]any
		if json.Unmarshal(raw, &request) != nil {
			t.Fatal("fixture")
		}
		request[key] = 1
		bad, _ := json.Marshal(request)
		if e := v.Validate("#/$defs/CreateAuthoringPerformanceOperationRequestV1", bad); e == nil {
			t.Fatal("client supplied server authority", key)
		}
	}
}
