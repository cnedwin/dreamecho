package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

func TestCharacterAssetMetadataTagAndRevisionAreExact(t *testing.T) {
	m := CharacterMetadata{CharacterAssetID: "de_characterasset_0123456789abcdefghjkmnpqrs", Revision: 1, ContentHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Status: CharacterActive, CreatedAt: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)}
	// The immutable identity input deliberately excludes body availability/time.
	raw := `{"characterAssetId":"` + m.CharacterAssetID + `","contentHash":"` + m.ContentHash + `","kind":"dreamecho.content.character_asset_etag.v1","revision":1,"status":"active"}`
	hash := sha256.Sum256([]byte(raw))
	want := `"de-character-` + base64.RawURLEncoding.EncodeToString(hash[:]) + `"`
	if got := CharacterETag(m); got != want {
		t.Fatalf("immutable character tag: got %q want %q", got, want)
	}
	m.ETag = want
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	if n, err := NextCharacterRevision(1); err != nil || n != 2 {
		t.Fatal("revision must advance exactly once", n, err)
	}
	if _, err := NextCharacterRevision(MaxRevision); !errors.Is(err, ErrRevisionLimit) {
		t.Fatal("counter overflow accepted", err)
	}
	m.Status = CharacterArchived
	if CharacterETag(m) == want {
		t.Fatal("archive must have a distinct immutable identity")
	}
}
