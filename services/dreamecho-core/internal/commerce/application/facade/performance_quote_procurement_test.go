package facade

import "testing"

func TestProcurementBridgeRejectsLossyOrDuplicateInput(t *testing.T) {
	for _, raw := range []string{
		`{"kind":"world_actor_cast"}`,
		`{"Kind":"world_actor_cast"}`,
		`{"kind":"world_actor_cast","kind":"world_actor_cast"}`,
		`{"kind":"world_actor_cast","unreviewed":true}`,
		`{"kind":"capability_execution","actors":[]}`,
	} {
		if _, err := DecodePerformanceQuoteProcurement([]byte(raw)); err == nil {
			t.Fatalf("accepted repaired or incomplete input: %s", raw)
		}
	}
}
