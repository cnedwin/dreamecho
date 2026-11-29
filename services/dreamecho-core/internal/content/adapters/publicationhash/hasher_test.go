package publicationhash_test

import (
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"testing"
)

func TestPublicationHashCompatibilityAndStrictRejection(t *testing.T) {
	hasher := publicationhash.Hasher{}
	vectors := []struct{ raw, want string }{
		{`{"b":2,"a":1}`, "sha256:43258cff783fe7036d8a43033f830adfc60ec037382473548ac742b888292777"},
		{`[1e0,-0,0.000001]`, "sha256:112d1d3d022b4b42236dd28011c5d39fc544e4a15e3a8228307e3b82bcf5a39d"},
		{`"<>&"`, "sha256:de0b609d2f9f5af97658414422d275ed44984bc2eaa807e7ba5f308b4e436365"},
		{`true`, "sha256:b5bea41b6c623f7c09f1bf24dcae58ebab3c0cdd90ad966bc43a45b44867e12b"},
		{`null`, "sha256:74234e98afe7498fb5daf1f36ac2d78acc339464f950703b8c019892f982b90b"},
	}
	for _, v := range vectors {
		got, e := hasher.CanonicalHash([]byte(v.raw))
		prior, pe := wire.CanonicalHash([]byte(v.raw))
		if e != nil || pe != nil || got != v.want || got != prior {
			t.Fatalf("hash compatibility failed for %s: %s %v", v.raw, got, e)
		}
	}
	for _, raw := range []string{`{"a":1,"a":2}`, `{"a":{"x":1,"x":2}}`, `1e400`, `{} {}`, `true,false`, `NaN`, `{"a":`} {
		if _, e := hasher.CanonicalHash([]byte(raw)); e == nil {
			t.Fatalf("invalid JSON accepted: %s", raw)
		}
		if _, e := domain.PublicationUGCFingerprint("publication_ugc.submit", "character:v1", []byte(raw), hasher); e == nil {
			t.Fatalf("invalid fingerprint accepted: %s", raw)
		}
	}
	if domain.PublicationUGCInstalledReaderHash(hasher) != "sha256:d02cad3360f6096c7645d602c9f10948d4f8d4835b510f962b3a7c96cec4618b" || domain.PublicationUGCInstalledRouteHash(hasher) != "sha256:9de720dc7d5c34146bbb9f6e7f8cbc316471ae5d19d79db5fb389648797b4fea" {
		t.Fatal("installed protocol hash changed")
	}
	raw := []byte(`{"target":{"revision":1},"message":"<&雪","number":1e0}`)
	got, e := domain.PublicationUGCFingerprint("publication_ugc.submit", "character:v1", raw, hasher)
	// The exact pre-port domain wrapper, independently pinned to its original hash domain.
	old, e2 := wire.CanonicalHash([]byte(`{"kind":"publication_ugc.submit.v1","targetId":"character:v1","request":{"target":{"revision":1},"message":"<&雪","number":1e0}}`))
	if e != nil || e2 != nil || got != old {
		t.Fatal("request fingerprint domain changed")
	}
	changed, _ := domain.PublicationUGCFingerprint("publication_ugc.submit", "character:v2", raw, hasher)
	if got == changed {
		t.Fatal("target binding lost")
	}
}

func TestPublicationBindingHashRetainsOriginalWrapper(t *testing.T) {
	hasher := publicationhash.Hasher{}
	h := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	b := domain.PublicationUGCBinding{Target: domain.PublicationUGCTarget{Kind: "character", TargetID: "de_characterasset_00000000000000000000000001", Revision: 1, ContentHash: h, ETag: `"de-character-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`}, Locale: "und", SourceManifestHash: h, AssetManifestHash: h, DependencyHash: h, ProjectionHash: h, ReaderVersion: domain.PublicationUGCReaderVersion, ReaderHash: domain.PublicationUGCInstalledReaderHash(hasher), RouteHash: domain.PublicationUGCInstalledRouteHash(hasher), PolicyHash: h}
	got, e := b.Hash(hasher)
	raw, _ := json.Marshal(b)
	var fields map[string]any
	json.Unmarshal(raw, &fields)
	delete(fields, "bindingHash")
	raw, _ = json.Marshal(fields)
	old, e2 := wire.CanonicalHash(raw)
	if e != nil || e2 != nil || got != old {
		t.Fatal("binding hash wrapper changed")
	}
	b.BindingHash = got
	if b.Validate(hasher) != nil {
		t.Fatal("sealed binding rejected")
	}
	b.Target.Revision++
	if b.Validate(hasher) == nil {
		t.Fatal("old hash licensed changed revision")
	}
}

func TestPublicationHashDependencyFailsClosed(t *testing.T) {
	b := domain.PublicationUGCBinding{}
	if _, e := b.Hash(nil); !errors.Is(e, domain.ErrInvalid) {
		t.Fatal("missing hasher sealed binding")
	}
	if b.Validate(nil) == nil {
		t.Fatal("missing hasher validated binding")
	}
	if _, e := domain.PublicationUGCFingerprint("publication_ugc.submit", "x", []byte(`{}`), nil); e == nil {
		t.Fatal("missing hasher fingerprinted request")
	}
	s := content.NewPublicationUGCService(nil, nil, nil, nil, nil)
	if _, e := s.Fingerprint("publication_ugc.submit", "x", []byte(`{}`)); !errors.Is(e, content.ErrPublicationUGCUnavailable) {
		t.Fatal("unconfigured service did not fail closed")
	}
}
