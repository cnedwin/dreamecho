package httptransport

import (
	"strings"
	"testing"
)

func TestPerformanceAccountTransportRejectsMalformedClosedSchemaAndRawBudgets(t *testing.T) {
	for _, row := range []struct {
		path, body string
		want       int
	}{
		{"/api/dreamecho/v1/account-entitlement-grants", "{", 400},
		{"/api/dreamecho/v1/account-entitlement-grants", `{"origin":"operations_grant","origin":"development_fixture"}`, 400},
		{"/api/dreamecho/v1/account-entitlement-grants", `{"paid":true}`, 422},
		{"/api/dreamecho/v1/account-entitlement-grants", strings.Repeat(" ", 4097), 422},
		{"/api/dreamecho/v1/performance-preference-original-read-queries", strings.Repeat(" ", 4097), 422},
	} {
		app := &appFixture{}
		h := handlerFixture(t, &authFixture{}, app)
		w := request(h, "POST", row.path, row.body, map[string]string{"Idempotency-Key": "performance_account_transport_01", "If-Match": `"dreamecho-test"`})
		if w.Code != row.want || app.calls != 0 {
			t.Fatalf("%s status=%d want=%d calls=%d %s", row.path, w.Code, row.want, app.calls, w.Body.String())
		}
		if row.want == 422 && !strings.Contains(w.Body.String(), "DREAMECHO_PERFORMANCE_ACCOUNT_INVALID") {
			t.Fatal(w.Body.String())
		}
	}
}
