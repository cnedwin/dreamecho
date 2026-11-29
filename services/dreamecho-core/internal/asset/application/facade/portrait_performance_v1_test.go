package facade

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/asset/domain"
)

func TestPortraitPurposeCannotReuseAnAuthorPreviewOrLegacyMediaLease(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	s := &Service{config: Config{Now: func() time.Time { return now }, LeaseKey: []byte(strings.Repeat("synthetic-key-material", 2))}}
	for _, body := range []any{map[string]any{"version": 1, "issuedAt": now, "expiresAt": now.Add(time.Second)}, map[string]any{"version": 2, "kind": "authoring_preview", "issuedAt": now, "expiresAt": now.Add(time.Second)}, map[string]any{"version": 3, "kind": "portrait_performance_v1", "issuedAt": now, "expiresAt": now.Add(16 * time.Second)}} {
		raw, _ := json.Marshal(body)
		mac := hmac.New(sha256.New, s.config.LeaseKey)
		_, _ = mac.Write(raw)
		token := base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
		if _, e := s.unsealPortrait(token); e == nil {
			t.Fatal("another purpose or oversized display window became portrait authority")
		}
	}
}
func TestPortraitRosterIsTheOriginalPublicAudienceWithoutDuplicateOrLaterActors(t *testing.T) {
	valid := `{"kind":"public_scene","scope":{"tenantId":"de_tenant_00000000000000000000000000","instanceId":"de_instance_00000000000000000000000000","branchId":"de_branch_00000000000000000000000000"},"sceneId":"de_scene_00000000000000000000000000","participantCharacterIds":["de_character_00000000000000000000000000"]}`
	a, e := portraitRoster(json.RawMessage(valid))
	if e != nil || len(a.Actors) != 1 {
		t.Fatal("original public audience rejected", e)
	}
	if _, e = portraitRoster(json.RawMessage(strings.Replace(valid, `"participantCharacterIds":["de_character_00000000000000000000000000"]`, `"participantCharacterIds":["de_character_00000000000000000000000000","de_character_00000000000000000000000000"]`, 1))); e == nil {
		t.Fatal("duplicate actor became another resource group")
	}
	if _, e = portraitRoster(json.RawMessage(strings.Replace(valid, "public_scene", "character_private", 1))); e == nil {
		t.Fatal("private audience became a public portrait stage")
	}
}
func TestPortraitIdentityBindsWholeOutfitResources(t *testing.T) {
	p := domain.PortraitPresentation{SchemaVersion: "1", Kind: "portrait_performance", RunID: "original-run", PlanID: "original-plan", Actors: []domain.PortraitActor{{CharacterID: "original-character", Outfits: []domain.PortraitOutfit{{OutfitID: "original-outfit", Resources: []Reference{{AssetID: "asset", AssetVersion: 1, ContentHash: "original-file"}}}}}}}
	a, e := portraitVersion(p)
	if e != nil {
		t.Fatal(e)
	}
	p.Actors[0].Outfits[0].Resources[0].AssetVersion = 2
	b, e := portraitVersion(p)
	if e != nil || a == b {
		t.Fatal("a replacement file version retained the original sidecar identity")
	}
	p.PresentationVersion = "not-part-of-self-hash"
	c, e := portraitVersion(p)
	if e != nil || b != c {
		t.Fatal("stored version field recursively changed its own original fingerprint")
	}
}
