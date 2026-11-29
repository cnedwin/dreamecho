package facade

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAuthoringUploadFingerprintPreservesTheOriginalTimestampString(t *testing.T) {
	raw := []byte(`{"schemaVersion":"2","commandId":"de_operation_00000000000000000000000000","assetId":"de_asset_00000000000000000000000000","expectedVersion":0,"contentType":"image/png","contentHash":"sha256:` + strings.Repeat("a", 64) + `","totalBytes":68,"metadata":{"title":"Original","tags":[],"rights":{"basis":"original_work","issuer":"Synthetic author","evidence":"Synthetic evidence","validUntil":"2030-01-01T00:00:00.000Z"}}}`)
	var original, respelled AuthoringUpload
	if e := json.Unmarshal(raw, &original); e != nil {
		t.Fatal(e)
	}
	original.OriginalJSON = raw
	if e := json.Unmarshal([]byte(strings.Replace(string(raw), ".000Z", "Z", 1)), &respelled); e != nil {
		t.Fatal(e)
	}
	respelled.OriginalJSON = []byte(strings.Replace(string(raw), ".000Z", "Z", 1))
	if !original.Metadata.Rights.ValidUntil.Equal(respelled.Metadata.Rights.ValidUntil) {
		t.Fatal("fixture must describe the same instant")
	}
	a, e := AuthoringUploadFingerprint(original)
	if e != nil {
		t.Fatal(e)
	}
	b, e := AuthoringUploadFingerprint(respelled)
	if e != nil || a == b {
		t.Fatal("typed date normalization changed the exact original request identity", e)
	}
	// Harmless JSON layout is canonicalized while string values remain exact.
	original.OriginalJSON = append([]byte(" \n"), append(raw, '\n')...)
	c, e := AuthoringUploadFingerprint(original)
	if e != nil || a != c {
		t.Fatal("JCS failed to preserve the original equivalent JSON", e)
	}
}

func TestAuthoringUseRejectsUnmatchedVoiceBeforeCreatingAnyMaterialSource(t *testing.T) {
	s := &Service{}
	b := CueBinding{BindingID: "de_assetbinding_" + strings.Repeat("0", 26), Kind: "voice", CharacterID: "de_character_" + strings.Repeat("0", 26), ApprovedTextHash: digest([]byte("actual committed line")), SegmentEndMs: 1000}
	items := []any{map[string]any{"type": "dialogue", "speakerCharacterId": b.CharacterID, "approvedText": "another line", "startOffsetMs": uint64(0)}}
	if s.authoringCueEligible(b, items, 1000, 2000) {
		t.Fatal("unmatched voice sample could create a material compilation node")
	}
	items[0].(map[string]any)["approvedText"] = "actual committed line"
	if !s.authoringCueEligible(b, items, 1000, 2000) {
		t.Fatal("exact committed subtitle was rejected")
	}
	b.Kind, b.AtOffsetMs = "background", 2000
	if s.authoringCueEligible(b, items, 3000, 2000) {
		t.Fatal("optional media crossed the actual interaction barrier")
	}
}
