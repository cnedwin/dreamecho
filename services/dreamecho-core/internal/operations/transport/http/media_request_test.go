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

func TestMediaOriginalJSONIsValidatedBeforeTypedDefaults(t *testing.T) {
	schema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	valid := `{"licenseId":"de_license_00000000000000000000000000","licenseVersion":"sha256:` + strings.Repeat("0", 64) + `","evidenceHash":"sha256:` + strings.Repeat("1", 64) + `","evidence":"Synthetic declaration","issuer":"Synthetic issuer","purposes":["playback"],"validUntil":"2030-01-01T00:00:00.000Z","revoked":false}`
	for index, body := range []string{valid, strings.Replace(valid, `,"revoked":false`, "", 1), strings.Replace(valid, `"revoked":false`, `"revoked":null`, 1), strings.Replace(valid, `"revoked":false`, `"revoked":false,"revoked":false`, 1), strings.Replace(valid, ".000Z", ".1234567Z", 1)} {
		r := httptest.NewRequest("POST", "/api/dreamecho/v1/media/licenses", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		var license asset.License
		raw, err := mediaDecodeRaw(r, 40000, &license, validator, "MediaLicenseApprovalV1")
		if index == 0 {
			if err != nil || !bytes.Equal(raw, []byte(body)) {
				t.Fatal("valid original JSON was rejected or normalized before hashing", err)
			}
		} else if err == nil {
			t.Fatal("typed false/default, duplicate key or finer storage precision bypassed raw validation", index)
		}
	}
}
