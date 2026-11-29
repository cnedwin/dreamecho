package domain

import (
	"strings"
	"testing"
	"time"
)

func TestAuthoringV2OriginHasNoWorldAndRequiresExactUploadedHash(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	c := AuthoringUpload{SchemaVersion: "2", CommandID: "de_operation_" + strings.Repeat("0", 26), IdempotencyKey: "authoring_original_upload_001", AssetID: "de_asset_" + strings.Repeat("0", 26), ContentType: "image/png", ContentHash: "sha256:" + strings.Repeat("a", 64), TotalBytes: 32, Metadata: AuthoringMetadata{Title: "真实本地上传", Tags: []string{"portrait"}, Rights: AuthoringRights{Basis: "original_work", Issuer: "Synthetic author", Evidence: "Author explicitly owns this synthetic work", ValidUntil: now.Add(time.Hour)}}}
	if ValidateAuthoringUpload(c, now, nil) == nil {
		t.Fatal("missing URL validator accepted")
	}
	if ValidateAuthoringUpload(c, now, testURL) != nil {
		t.Fatal("valid account origin rejected")
	}
	c.Metadata.SourceDeclarationURL = "https://example.invalid/declaration-only.png"
	if ValidateAuthoringUpload(c, now, nil) == nil {
		t.Fatal("missing URL validator accepted")
	}
	if ValidateAuthoringUpload(c, now, testURL) != nil {
		t.Fatal("a declaration is metadata, never a fetch instruction")
	}
	for _, bad := range []func(*AuthoringUpload){func(v *AuthoringUpload) { v.ContentHash = "" }, func(v *AuthoringUpload) { v.TotalBytes = MaxAssetBytes + 1 }, func(v *AuthoringUpload) { v.Metadata.Rights.Evidence = "" }, func(v *AuthoringUpload) { v.Metadata.SourceDeclarationURL = "file:///private" }, func(v *AuthoringUpload) { v.ContentType = "image/svg+xml" }} {
		mutated := c
		mutated.Metadata = c.Metadata
		bad(&mutated)
		if ValidateAuthoringUpload(mutated, now, testURL) == nil {
			t.Fatal("invalid origin accepted")
		}
	}
}

func TestAuthoringV2BindingPinsRealContentRevisionAndDoesNotPretendPortraitIsBackground(t *testing.T) {
	target := AuthoringTarget{Kind: "character", ID: "de_characterasset_" + strings.Repeat("0", 26), Revision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64)}
	if ValidateAuthoringTarget(target) != nil {
		t.Fatal("valid immutable character target rejected")
	}
	target.SceneID = "de_scene_" + strings.Repeat("0", 26)
	if ValidateAuthoringTarget(target) == nil {
		t.Fatal("character target accepted invented scene")
	}
	target = AuthoringTarget{Kind: "world", ID: "de_package_" + strings.Repeat("0", 26), Revision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64), SceneID: "de_scene_" + strings.Repeat("0", 26)}
	if ValidateAuthoringTarget(target) != nil {
		t.Fatal("valid real saved world target rejected")
	}
	target.Revision = 0
	if ValidateAuthoringTarget(target) == nil {
		t.Fatal("unsaved world accepted")
	}
}

func testURL(raw string) bool { return raw == "https://example.invalid/declaration-only.png" }
