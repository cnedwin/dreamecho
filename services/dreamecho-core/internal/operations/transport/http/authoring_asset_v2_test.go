package httptransport

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	asset "dreamecho.local/core/internal/asset/application/facade"
	"dreamecho.local/core/platform/wire"
)

func TestAuthoringV2RawConsentCannotBeDefaulted(t *testing.T) {
	schema, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(schema)
	if e != nil {
		t.Fatal(e)
	}
	h := &AuthoringAssetV2Handler{validator: v}
	valid := `{"schemaVersion":"2","ticketId":"de_reviewticket_00000000000000000000000000","assetId":"de_asset_00000000000000000000000000","assetVersion":1,"originHash":"sha256:` + strings.Repeat("a", 64) + `","licenseVersion":"sha256:` + strings.Repeat("b", 64) + `","reviewerPrincipalId":"de_principal_11111111111111111111111111","consent":true}`
	for index, body := range []string{valid, strings.Replace(valid, `,"consent":true`, "", 1), strings.Replace(valid, `"consent":true`, `"consent":null`, 1), strings.Replace(valid, `"consent":true`, `"consent":false`, 1), strings.Replace(valid, `"consent":true`, `"consent":true,"consent":true`, 1)} {
		r := httptest.NewRequest("POST", authoringAssetV2Prefix+"review-tickets", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		var q asset.AuthoringReviewTicket
		raw, e := h.decodeOriginal(r, "AuthoringAssetReviewTicketV2", 4096, &q)
		if index == 0 {
			if e != nil || !bytes.Equal(raw, []byte(body)) {
				t.Fatal("the original explicit consent was changed or rejected", e)
			}
		} else if e == nil {
			t.Fatal("missing/null/false/duplicate consent bypassed the original-JSON boundary", index)
		}
	}
}

func TestAuthoringV2DisabledStillReturnsActualRequestIdentityWithoutPrivateBody(t *testing.T) {
	h := &AuthoringAssetV2Handler{}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", authoringAssetV2Prefix+"catalog", strings.NewReader(`{"limit":1,"search":""}`)))
	if w.Code != 503 || !strings.HasPrefix(w.Header().Get("X-DreamEcho-Request-Id"), "de_request_") || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("disabled private capability lost its finite request and cache boundary")
	}
}
