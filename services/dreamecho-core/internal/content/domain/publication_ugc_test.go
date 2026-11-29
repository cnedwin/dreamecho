package domain

import (
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func publicationUGCTestBinding(t *testing.T) PublicationUGCBinding {
	t.Helper()
	h := "sha256:" + strings.Repeat("a", 64)
	b := PublicationUGCBinding{Target: PublicationUGCTarget{Kind: "character", TargetID: "de_characterasset_00000000000000000000000001", Revision: 1, ContentHash: h, ETag: `"de-character-` + strings.Repeat("a", 43) + `"`}, Locale: "und", SourceManifestHash: h, AssetManifestHash: h, DependencyHash: h, ProjectionHash: h, ReaderVersion: PublicationUGCReaderVersion, ReaderHash: PublicationUGCInstalledReaderHash(publicationhash.Hasher{}), RouteHash: PublicationUGCInstalledRouteHash(publicationhash.Hasher{}), PolicyHash: h}
	b.BindingHash, _ = b.Hash(publicationhash.Hasher{})
	if b.Validate(publicationhash.Hasher{}) != nil {
		t.Fatal("binding fixture invalid")
	}
	return b
}
func TestPublicationUGCBindingRejectsOldRevisionAndChangedSourceReaderRoute(t *testing.T) {
	b := publicationUGCTestBinding(t)
	for _, mutate := range []func(*PublicationUGCBinding){func(v *PublicationUGCBinding) { v.Target.Revision++ }, func(v *PublicationUGCBinding) { v.DependencyHash = "sha256:" + strings.Repeat("b", 64) }, func(v *PublicationUGCBinding) { v.ReaderHash = "sha256:" + strings.Repeat("b", 64) }, func(v *PublicationUGCBinding) { v.RouteHash = "sha256:" + strings.Repeat("b", 64) }, func(v *PublicationUGCBinding) { v.ProjectionHash = "sha256:" + strings.Repeat("b", 64) }} {
		changed := b
		mutate(&changed)
		if changed.Validate(publicationhash.Hasher{}) == nil {
			t.Fatal("old evidence licensed changed input", changed)
		}
	}
}
func TestPublicationUGCRequiresEveryActuallyExecutedCurrentCheck(t *testing.T) {
	now := time.Now().UTC()
	executed := now.Add(-time.Minute)
	until := now.Add(time.Minute)
	id := "de_playtest_00000000000000000000000001"
	h := "sha256:" + strings.Repeat("a", 64)
	v := PublicationUGCValidation{Status: "PASS", ReportID: &id, ReportHash: &h, BindingHash: h, ExecutedAt: &executed, ValidUntil: &until}
	for _, name := range PublicationUGCRequiredChecks {
		evidence := h
		v.Checks = append(v.Checks, PublicationUGCCheck{CheckID: name, Result: "PASS", EvidenceHash: &evidence})
	}
	if !v.Passed(h, now) {
		t.Fatal("complete current executed report rejected")
	}
	for _, result := range []string{"NOT_RUN", "FAIL"} {
		bad := v
		bad.Checks = append([]PublicationUGCCheck(nil), v.Checks...)
		bad.Checks[7].Result = result
		if bad.Passed(h, now) {
			t.Fatal("unexecuted/failed behavior check approved", result)
		}
	}
	bad := v
	bad.Checks = append([]PublicationUGCCheck(nil), v.Checks...)
	bad.Checks[7] = bad.Checks[0]
	if bad.Passed(h, now) {
		t.Fatal("duplicate check hid missing rehearsal")
	}
	if v.Passed("sha256:"+strings.Repeat("b", 64), now) || v.Passed(h, until) {
		t.Fatal("foreign binding or expired report approved")
	}
}
func TestPublicationUGCCommandsAreClosedAndRecoveryFingerprintBindsExactInput(t *testing.T) {
	b := publicationUGCTestBinding(t)
	request := SubmitPublicationUGCReviewRequest{SchemaVersion: "1", Target: b.Target, ExpectedBindingHash: b.BindingHash, Visibility: "unlisted", RightsDeclaration: "i_have_reviewed_and_hold_publication_rights"}
	raw, _ := json.Marshal(request)
	var decoded SubmitPublicationUGCReviewRequest
	if DecodePublicationUGC(raw, &decoded) != nil {
		t.Fatal("closed request rejected")
	}
	var fields map[string]any
	json.Unmarshal(raw, &fields)
	fields["authorPrincipalId"] = "de_principal_00000000000000000000000002"
	bad, _ := json.Marshal(fields)
	if DecodePublicationUGC(bad, &decoded) == nil {
		t.Fatal("browser selected a different author")
	}
	fp, _ := PublicationUGCFingerprint("publication_ugc.submit", "character:version1", raw, publicationhash.Hasher{})
	request.Target.Revision++
	changed, _ := json.Marshal(request)
	other, _ := PublicationUGCFingerprint("publication_ugc.submit", "character:version1", changed, publicationhash.Hasher{})
	if fp == other {
		t.Fatal("changed revision recovered under old fingerprint")
	}
}
