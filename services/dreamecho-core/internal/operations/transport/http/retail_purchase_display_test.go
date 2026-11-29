package httptransport

import (
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
)

func TestRetailDisplayHeaderIsSeparateFromOriginalFinancialBytes(t *testing.T) {
	now := time.Now().UTC()
	lease := domain.RetailDisplayLease{SchemaVersion: "1", TenantID: "de_tenant_" + strings.Repeat("0", 26), OwnerPrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "owned-test", OwnerScopeHash: "sha256:" + strings.Repeat("a", 64), IssuedAt: now, ExpiresAt: now.Add(time.Second), MaxAgeMs: 1000, Checkouts: []domain.RetailCheckoutDeadline{}}
	w := httptest.NewRecorder()
	if e := retailDisplayHeader(w, lease); e != nil {
		t.Fatal(e)
	}
	raw, e := base64.RawURLEncoding.Strict().DecodeString(w.Header().Get(RetailDisplayLeaseHeader))
	if e != nil {
		t.Fatal(e)
	}
	var got domain.RetailDisplayLease
	if e = json.Unmarshal(raw, &got); e != nil || !reflect.DeepEqual(got, lease) {
		t.Fatal("display header changed its independent lease")
	}
	if w.Body.Len() != 0 {
		t.Fatal("lease rewrote original order bytes")
	}
	lease.ExpiresAt = now.Add(-time.Second)
	if e = retailDisplayHeader(httptest.NewRecorder(), lease); e == nil {
		t.Fatal("expired display header issued")
	}
}
func TestRetailOrderDisplayIdentityMatchesActualListOrder(t *testing.T) {
	orders := []domain.RetailOrder{{Binding: domain.RetailBinding{OrderID: "first-original"}}, {Binding: domain.RetailBinding{OrderID: "second-original"}}}
	ids := retailResponseOrderIDs(map[string]any{"orders": orders})
	if !reflect.DeepEqual(ids, []string{"first-original", "second-original"}) {
		t.Fatal("display changed original order identity/order")
	}
	if len(retailResponseOrderIDs(map[string]any{"products": []domain.RetailProduct{}})) != 0 {
		t.Fatal("catalog acquired a fictitious order")
	}
}
