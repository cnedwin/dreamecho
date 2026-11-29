package publicationhash_test

import (
	"dreamecho.local/core/internal/world/adapters/publicationhash"
	world "dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"testing"
)

// These functions retain the exact pre-port decoding/wrapper steps.
func priorWorldFingerprint(raw []byte) (string, error) {
	var q map[string]json.RawMessage
	if json.Unmarshal(raw, &q) != nil {
		return "", world.ErrInvalid
	}
	v, _ := json.Marshal(map[string]any{"kind": "dreamecho.approved_experiment.world.create.v1", "request": json.RawMessage(raw)})
	return wire.CanonicalHash(v)
}
func priorBindingHash(raw []byte) (string, error) {
	var b map[string]json.RawMessage
	if json.Unmarshal(raw, &b) != nil {
		return "", world.ErrInvalid
	}
	delete(b, "bindingHash")
	v, _ := json.Marshal(map[string]any{"kind": "dreamecho.approved_experiment.entry_binding.v1", "binding": b})
	return wire.CanonicalHash(v)
}

func TestWorldPublicationHashCompatibility(t *testing.T) {
	hasher := publicationhash.Hasher{}
	service := world.NewServiceWithPublicationHasher(nil, hasher)
	vectors := []struct{ raw, worldHash, bindingHash string }{
		{`{"b":2,"a":1}`, "sha256:4cc3be2cd1dbe570a31a81246940f17da15f8d65b629293d6f411689d3a4c7b5", "sha256:0725335926b7469d324dbd7a01bb8ea9764ed8be3ec4830d218911207de32b57"},
		{`{"number":1e0,"zero":-0,"text":"<&雪"}`, "sha256:c42cb952abea30dd34dca3a35c454bba80107ac2908ea6fbc84ef486f31b4e36", "sha256:e2ec92bad75cbb3e75fe8cb1bde46b70402af7d70e5dee1b2a43c73a9b42e3fc"},
		{`null`, "sha256:8ed9708f5cd19f2e7bd09a48eafacb83dbbc7e1c246ce563fe3174856f2cf9b1", "sha256:ec9a4142be1bac1eedf91edfbc2055961fd07d091af29bc9fc501eb2b21caf9a"},
	}
	for _, v := range vectors {
		got, e := world.ApprovedExperimentWorldFingerprint([]byte(v.raw), hasher)
		old, oe := priorWorldFingerprint([]byte(v.raw))
		viaService, se := service.ApprovedExperimentWorldFingerprint([]byte(v.raw))
		if e != nil || oe != nil || se != nil || got != old || got != v.worldHash || viaService != got {
			t.Fatalf("World compatibility lost: %s", v.raw)
		}
		b, e := world.ApprovedExperimentBindingHash([]byte(v.raw), hasher)
		prior, pe := priorBindingHash([]byte(v.raw))
		if e != nil || pe != nil || b != prior || b != v.bindingHash {
			t.Fatalf("binding compatibility lost: %s", v.raw)
		}
	}
	first, _ := world.ApprovedExperimentBindingHash([]byte(`{"a":1,"bindingHash":"old"}`), hasher)
	second, _ := world.ApprovedExperimentBindingHash([]byte(`{"bindingHash":"changed","a":1}`), hasher)
	if first != second {
		t.Fatal("bindingHash no longer omitted from hash input")
	}
	changed, _ := world.ApprovedExperimentBindingHash([]byte(`{"a":2}`), hasher)
	if first == changed {
		t.Fatal("binding input no longer bound")
	}
	// Top-level duplicates were collapsed by the original binding map decode.
	// Preserve this historical behavior; the request path still rejects duplicates.
	duplicated := []byte(`{"a":1,"a":2}`)
	got, e := world.ApprovedExperimentBindingHash(duplicated, hasher)
	old, oe := priorBindingHash(duplicated)
	if e != nil || oe != nil || got != old {
		t.Fatal("historical map-decoding semantics changed")
	}
}

func TestWorldPublicationHashRejectionsRemainStrict(t *testing.T) {
	hasher := publicationhash.Hasher{}
	for _, raw := range []string{`[]`, `1`, `true`, `"x"`, `{} {}`, `{"n":1e400}`, `{"a":`, `{"nested":{"a":1,"a":2}}`} {
		data := []byte(raw)
		if _, e := world.ApprovedExperimentWorldFingerprint(data, hasher); e == nil {
			t.Fatalf("request admitted invalid input: %s", raw)
		}
		if _, e := priorWorldFingerprint(data); e == nil {
			t.Fatalf("incorrect old request rejection fixture: %s", raw)
		}
		if _, e := world.ApprovedExperimentBindingHash(data, hasher); e == nil {
			t.Fatalf("binding admitted invalid input: %s", raw)
		}
		if _, e := priorBindingHash(data); e == nil {
			t.Fatalf("incorrect old binding rejection fixture: %s", raw)
		}
	}
	if _, e := world.ApprovedExperimentWorldFingerprint([]byte(`{"a":1,"a":2}`), hasher); e == nil {
		t.Fatal("request duplicate keys admitted")
	}
}

type failedHasher struct{ err error }

func (f failedHasher) CanonicalHash([]byte) (string, error) { return "", f.err }
func TestWorldPublicationHashDependenciesFailClosed(t *testing.T) {
	for _, service := range []*world.Service{nil, world.NewService(nil), world.NewServiceWithPublicationHasher(nil, nil)} {
		if _, e := service.ApprovedExperimentWorldFingerprint([]byte(`{}`)); !errors.Is(e, world.ErrUnavailable) {
			t.Fatal("unconfigured service fingerprinted request")
		}
	}
	if _, e := world.ApprovedExperimentWorldFingerprint([]byte(`{}`), nil); !errors.Is(e, world.ErrUnavailable) {
		t.Fatal("missing port accepted")
	}
	if _, e := world.ApprovedExperimentBindingHash([]byte(`{}`), nil); !errors.Is(e, world.ErrUnavailable) {
		t.Fatal("missing binding port accepted")
	}
	sentinel := errors.New("canonicalization failed")
	if _, e := world.ApprovedExperimentWorldFingerprint([]byte(`{}`), failedHasher{sentinel}); !errors.Is(e, sentinel) {
		t.Fatal("canonicalizer failure hidden")
	}
	if _, e := world.ApprovedExperimentBindingHash([]byte(`{}`), failedHasher{sentinel}); !errors.Is(e, sentinel) {
		t.Fatal("binding canonicalizer failure hidden")
	}
}
