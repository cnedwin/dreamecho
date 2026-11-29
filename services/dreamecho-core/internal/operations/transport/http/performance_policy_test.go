package httptransport

import (
	"strings"
	"testing"
)

func TestPerformancePolicyTransportSeparatesMalformedAndClosedSchema(t *testing.T) {
	for _, row := range []struct {
		body string
		want int
	}{
		{`{`, 400}, {`{"definition":{},"definition":{}}`, 400},
		{`{"definition":null}`, 422}, {`{"definition":{},"paid":true}`, 422},
	} {
		app := &appFixture{}
		h := handlerFixture(t, &authFixture{}, app)
		w := request(h, "POST", "/api/dreamecho/v1/performance-policies", row.body, map[string]string{"Idempotency-Key": "performance_transport_key_01"})
		if w.Code != row.want || app.calls != 0 {
			t.Fatalf("body=%s status=%d want=%d calls=%d response=%s", row.body, w.Code, row.want, app.calls, w.Body.String())
		}
		if row.want == 422 && !strings.Contains(w.Body.String(), "DREAMECHO_PERFORMANCE_POLICY_INVALID") {
			t.Fatal(w.Body.String())
		}
	}
}

func TestPerformancePolicyTransportRejectsRawRequestBudgetBeforeApplication(t *testing.T) {
	app := &appFixture{}
	h := handlerFixture(t, &authFixture{}, app)
	w := request(h, "POST", "/api/dreamecho/v1/performance-policies", strings.Repeat(" ", 270337), map[string]string{"Idempotency-Key": "performance_transport_budget_01"})
	if w.Code != 422 || app.calls != 0 || !strings.Contains(w.Body.String(), "DREAMECHO_PERFORMANCE_POLICY_INVALID") {
		t.Fatalf("status=%d calls=%d %s", w.Code, app.calls, w.Body.String())
	}
}
