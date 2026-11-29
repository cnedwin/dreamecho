package definition_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
)

func casExample(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func casInputs(t *testing.T) ([]byte, string, string) {
	t.Helper()
	var fp struct {
		PackageID string `json:"packageId"`
		IfMatch   string `json:"ifMatch"`
	}
	if err := json.Unmarshal(casExample(t, "ContentDraftUpdateFingerprintInput"), &fp); err != nil {
		t.Fatal(err)
	}
	return casExample(t, "UpdateContentDraftRequest"), fp.PackageID, fp.IfMatch
}

func TestDecodeUpdateMatchesIndependentRFC8785GoldenOriginalFingerprint(t *testing.T) {
	raw, packageID, tag := casInputs(t)
	decoder := definition.NewDecoder(contractValidator(t))
	got, err := decoder.DecodeUpdate(packageID, tag, raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.RequestFingerprint != "sha256:fcf96190d489e3842ff9677e39e273331b5fe33cb7a0a977bfb6aea65fb7455b" || got.ContentHash != "sha256:156584b47178f07ea3dfad00e6f0b530a46cc7c04ee86a0a056f9ab8bf0a984b" || got.Locale != "en-US" {
		t.Fatalf("independent update vector mismatch: %s %s %s", got.RequestFingerprint, got.ContentHash, got.Locale)
	}
	create, err := decoder.DecodeCreate(raw)
	if err != nil || create.RequestFingerprint == got.RequestFingerprint || !bytes.Equal(create.DefinitionJSON, got.DefinitionJSON) {
		t.Fatal("update was confused with creation or changed admitted definition", err)
	}
	want := bytes.Clone(got.DefinitionJSON)
	for n := range raw {
		raw[n] = 'x'
	}
	if !bytes.Equal(want, got.DefinitionJSON) {
		t.Fatal("caller mutation changed admitted update")
	}
}

func TestDecodeUpdateBindsTargetOriginalStrongTagAndLocale(t *testing.T) {
	raw, packageID, tag := casInputs(t)
	d := definition.NewDecoder(contractValidator(t))
	first, err := d.DecodeUpdate(packageID, tag, raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct{ target, tag string }{{"de_package_" + strings.Repeat("2", 26), tag}, {packageID, `"de-draft-` + strings.Repeat("a", 43) + `"`}} {
		got, err := d.DecodeUpdate(change.target, change.tag, raw)
		if err != nil || got.RequestFingerprint == first.RequestFingerprint || got.ContentHash != first.ContentHash {
			t.Fatal("target/tag missing from update identity", err)
		}
	}
	changed := bytes.ReplaceAll(raw, []byte("en-US"), []byte("ja-JP"))
	got, err := d.DecodeUpdate(packageID, tag, changed)
	if err != nil || got.RequestFingerprint == first.RequestFingerprint || got.ContentHash != first.ContentHash {
		t.Fatal("locale missing from update identity", err)
	}
	var compact bytes.Buffer
	if err = json.Compact(&compact, raw); err != nil {
		t.Fatal(err)
	}
	same, err := d.DecodeUpdate(packageID, tag, compact.Bytes())
	if err != nil || same.RequestFingerprint != first.RequestFingerprint {
		t.Fatal("equivalent original wire split identity", err)
	}
}

func TestDecodeUpdateRejectsMissingOrAmbiguousPreconditionsAndInvalidBodies(t *testing.T) {
	raw, packageID, tag := casInputs(t)
	d := definition.NewDecoder(contractValidator(t))
	if _, err := d.DecodeUpdate(packageID, "", raw); !errors.Is(err, domain.ErrPreconditionRequired) {
		t.Fatal("missing tag did not require precondition", err)
	}
	for _, bad := range []string{"*", "W/" + tag, tag + "," + tag, `"weak"`, " " + tag, tag + " "} {
		got, err := d.DecodeUpdate(packageID, bad, raw)
		if !errors.Is(err, domain.ErrInvalid) || len(got.DefinitionJSON) != 0 {
			t.Fatal("bad tag returned usable update", err)
		}
	}
	if _, err := d.DecodeUpdate("de_draft_"+strings.Repeat("0", 26), tag, raw); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("wrong target kind admitted", err)
	}
	for _, bad := range [][]byte{nil, append(bytes.Clone(raw), raw...), bytes.Replace(raw, []byte(`"locale": "en-US"`), []byte(`"locale":"en-US","locale":"ja-JP"`), 1), append(bytes.Clone(raw), bytes.Repeat([]byte(" "), domain.MaxRequestBytes)...)} {
		got, err := d.DecodeUpdate(packageID, tag, bad)
		if !errors.Is(err, domain.ErrInvalid) || got.RequestFingerprint != "" || len(got.DefinitionJSON) != 0 {
			t.Fatal("invalid body returned usable original proof", err)
		}
	}
	var request map[string]any
	_ = json.Unmarshal(raw, &request)
	request["principalId"] = "caller-authority"
	if _, err := d.DecodeUpdate(packageID, tag, marshal(t, request)); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("caller authority admitted", err)
	}
}

func TestDecodeUpdateKeepsCreationReferenceGovernanceRestrictions(t *testing.T) {
	_, packageID, tag := casInputs(t)
	request := draftRequest()
	content(request)["sourceManifest"].(map[string]any)["manifestHash"] = "sha256:" + strings.Repeat("b", 64)
	got, err := definition.NewDecoder(contractValidator(t)).DecodeUpdate(packageID, tag, marshal(t, request))
	if !errors.Is(err, domain.ErrUnsupportedDraft) || got.RequestFingerprint != "" {
		t.Fatal("update bypassed empty-source admission", err)
	}
}
