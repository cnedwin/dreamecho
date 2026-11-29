package httptransport

import (
	operations "dreamecho.local/core/internal/operations/application/facade"
	"strings"
	"testing"
)

func TestPrivatePlaytestTransportBoundsRawRequestBeforeApplication(t *testing.T) {
	valid := `{"revision":1,"contentHash":"sha256:` + strings.Repeat("a", 64) + `","viewer":"paired_development_player","validForSeconds":600}`
	for _, size := range []int{16384, 16385, 1048576} {
		app := &appFixture{}
		h := handlerFixture(t, &authFixture{}, app)
		body := valid + strings.Repeat(" ", size-len(valid))
		w := request(h, "POST", "/api/dreamecho/v1/content-packages/de_package_"+strings.Repeat("0", 26)+"/private-playtest-grants", body, map[string]string{"Idempotency-Key": strings.Repeat("k", 20)})
		if size == 16384 {
			if app.calls != 1 {
				t.Fatalf("exact limit rejected before application: %d %s", w.Code, w.Body.String())
			}
		} else if w.Code != 400 || app.calls != 0 || !strings.Contains(w.Body.String(), "DREAMECHO_REQUEST_INVALID") {
			t.Fatalf("private request exceeded hard budget: size=%d status=%d calls=%d", size, w.Code, app.calls)
		}
	}
}

func TestPrivatePlaytestTransportBoundsResponseBeforeDisclosure(t *testing.T) {
	valid := `{"kind":"unavailable","grantId":"de_playtestgrant_` + strings.Repeat("0", 26) + `"}`
	for _, size := range []int{1048576, 1048577} {
		app := &appFixture{response: operations.PublicResponse{Status: 200, Body: []byte(valid + strings.Repeat(" ", size-len(valid)))}}
		h := handlerFixture(t, &authFixture{}, app)
		w := request(h, "GET", "/api/dreamecho/v1/private-playtests/de_playtestgrant_"+strings.Repeat("0", 26), "", nil)
		if size == 1048576 {
			if w.Code != 200 {
				t.Fatalf("exact response budget denied: %d %s", w.Code, w.Body.String())
			}
		} else if w.Code != 503 || strings.Contains(w.Body.String(), "de_playtestgrant_") {
			t.Fatalf("oversized body escaped: status=%d bytes=%d", w.Code, w.Body.Len())
		}
	}
}
