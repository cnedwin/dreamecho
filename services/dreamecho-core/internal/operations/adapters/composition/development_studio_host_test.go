package composition

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevelopmentStudioHostIsSeparateAndOriginBound(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<html><head></head><body>DreamEcho Studio</body></html>`), 0600); e != nil {
		t.Fatal(e)
	}
	bootstrap, _ := json.Marshal(map[string]any{"kind": "authoring", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("a", 40)})
	h, e := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8081", PlayerHost: "127.0.0.1:8080", StudioDirectory: dir, BootstrapJSON: bootstrap, API: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = h.(io.Closer).Close() })
	for _, c := range []struct {
		host, origin, site string
		want               int
	}{
		{"127.0.0.1:8081", "", "none", 200},
		{"127.0.0.1:8080", "", "none", 403},
		{"127.0.0.1:8081", "http://127.0.0.1:8080", "same-site", 403},
		{"127.0.0.1:8081", "https://attacker.example", "cross-site", 403},
	} {
		r := httptest.NewRequest("GET", "http://"+c.host+"/", nil)
		r.Host = c.host
		r.RemoteAddr = "127.0.0.1:40000"
		r.Header.Set("Origin", c.origin)
		r.Header.Set("Sec-Fetch-Site", c.site)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Fatalf("status %d want %d", w.Code, c.want)
		}
		if c.want == 200 {
			if !strings.Contains(w.Body.String(), "window.__DREAMECHO_STUDIO_DEVELOPMENT__=") || strings.Contains(w.Body.String(), "window.__DREAMECHO_DEVELOPMENT__=") || strings.Contains(w.Body.String(), "contentHash") || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "nonce-") {
				t.Fatal("Studio bootstrap isolation/protection missing")
			}
		} else if strings.Contains(w.Body.String(), "de_local_") {
			t.Fatal("bootstrap leaked")
		}
	}
	r := httptest.NewRequest("POST", "http://127.0.0.1:8081/api/dreamecho/v1/content-packages", nil)
	r.RemoteAddr = "127.0.0.1:40000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 204 {
		t.Fatal("same-origin API unavailable")
	}
}

func TestDevelopmentStudioHostRejectsPlayerOrAmbiguousBootstrap(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("<head></head>"), 0600)
	base := map[string]any{"kind": "authoring", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("a", 40)}
	for _, change := range []func(map[string]any){func(v map[string]any) { delete(v, "kind") }, func(v map[string]any) { v["kind"] = "player" }, func(v map[string]any) { v["contentHash"] = "sha256:" + strings.Repeat("a", 64) }, func(v map[string]any) { v["sessionEpoch"] = nil }} {
		v := map[string]any{}
		for k, x := range base {
			v[k] = x
		}
		change(v)
		raw, _ := json.Marshal(v)
		if h, e := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8081", PlayerHost: "127.0.0.1:8080", StudioDirectory: dir, BootstrapJSON: raw, API: http.NotFoundHandler()}); e == nil {
			_ = h.(io.Closer).Close()
			t.Fatal("ambiguous bootstrap accepted")
		}
	}
	raw, _ := json.Marshal(base)
	for _, host := range []string{"0.0.0.0:8081", "localhost:8081"} {
		if _, e := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: host, PlayerHost: "127.0.0.1:8080", StudioDirectory: dir, BootstrapJSON: raw, API: http.NotFoundHandler()}); e == nil {
			t.Fatal("nonliteral loopback accepted")
		}
	}
	if _, e := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{Host: "127.0.0.1:8081", PlayerHost: "127.0.0.1:8080", StudioDirectory: dir, BootstrapJSON: raw, API: http.NotFoundHandler()}); e == nil {
		t.Fatal("implicit studio")
	}
}

func TestDevelopmentStudioSyntheticMarkerIsExplicitAndPresentationOnly(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html><head></head><body>Studio</body></html>"), 0600); e != nil {
		t.Fatal(e)
	}
	bootstrap, _ := json.Marshal(map[string]any{"kind": "authoring", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("a", 40)})
	for _, enabled := range []bool{false, true} {
		h, e := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8081", PlayerHost: "127.0.0.1:8080", StudioDirectory: dir, BootstrapJSON: bootstrap, API: http.NotFoundHandler(), AuthorSyntheticEnabled: enabled})
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("GET", "http://127.0.0.1:8081/", nil)
		r.RemoteAddr = "127.0.0.1:40000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		_ = h.(io.Closer).Close()
		want := 0
		if enabled {
			want = 1
		}
		if w.Code != 200 || strings.Count(w.Body.String(), `name="dreamecho-author-synthetic" content="synthetic_fixture"`) != want {
			t.Fatal("synthetic display marker absent or implicit", enabled, w.Code)
		}
	}
}
