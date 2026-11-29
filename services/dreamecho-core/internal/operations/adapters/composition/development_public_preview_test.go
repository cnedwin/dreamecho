package composition

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const publicPreviewPath = "/_dreamecho/development/player-preview"
const openPlayerPreviewPath = "/_dreamecho/development/open-player-preview"

func TestDevelopmentPublicPreviewNeverBootstrapsPlayer(t *testing.T) {
	dir := t.TempDir()
	index := []byte(`<html><head></head><body>Public DreamEcho rehearsal</body></html>`)
	if err := os.WriteFile(filepath.Join(dir, "index.html"), index, 0600); err != nil {
		t.Fatal(err)
	}
	bootstrap, _ := json.Marshal(map[string]any{"principalId": "de_principal_" + strings.Repeat("0", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("x", 40), "contentHash": "sha256:" + strings.Repeat("a", 64)})
	apiCalls := 0
	h, err := NewDevelopmentHostHandler(DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8459", PlayerDirectory: dir, BootstrapJSON: bootstrap, API: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { apiCalls++; w.WriteHeader(204) })})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.(io.Closer).Close() })
	for _, c := range []struct {
		site, mode, dest, user, method, path, host, remote string
		want                                               int
	}{
		{"same-site", "navigate", "document", "?1", "GET", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 200},
		{"cross-site", "navigate", "document", "?1", "GET", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 200},
		{"same-origin", "navigate", "document", "", "HEAD", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 200},
		{"none", "navigate", "document", "", "GET", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 200},
		{"", "", "", "", "GET", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 200},
		{"same-site", "navigate", "document", "", "GET", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 403},
		{"same-site", "cors", "empty", "?1", "GET", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 403},
		{"same-site", "navigate", "iframe", "?1", "GET", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 403},
		{"same-origin", "no-cors", "script", "", "GET", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 403},
		{"same-origin", "navigate", "document", "?1", "POST", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", 405},
		{"none", "navigate", "document", "", "GET", publicPreviewPath + "?next=/", "127.0.0.1:8459", "127.0.0.1:40000", 400},
		{"same-site", "navigate", "document", "?1", "GET", "/", "127.0.0.1:8459", "127.0.0.1:40000", 403},
		{"same-site", "navigate", "document", "?1", "GET", "/index.html", "127.0.0.1:8459", "127.0.0.1:40000", 403},
		{"same-site", "navigate", "document", "?1", "GET", "/api/dreamecho/v1/wallets/current", "127.0.0.1:8459", "127.0.0.1:40000", 403},
		{"none", "navigate", "document", "", "GET", publicPreviewPath, "attacker.example", "127.0.0.1:40000", 403},
		{"none", "navigate", "document", "", "GET", publicPreviewPath, "127.0.0.1:8459", "10.0.0.1:40000", 403},
	} {
		t.Run(c.site+"/"+c.mode+"/"+c.dest+"/"+c.method+"/"+c.path+"/"+c.host+"/"+c.remote, func(t *testing.T) {
			r := httptest.NewRequest(c.method, "http://"+c.host+c.path, nil)
			r.RemoteAddr = c.remote
			r.Header.Set("Sec-Fetch-Site", c.site)
			r.Header.Set("Sec-Fetch-Mode", c.mode)
			r.Header.Set("Sec-Fetch-Dest", c.dest)
			r.Header.Set("Sec-Fetch-User", c.user)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("preview status %d want %d", w.Code, c.want)
			}
			if c.want == 200 {
				want := index
				if c.method == "HEAD" {
					want = nil
				}
				if !bytes.Equal(w.Body.Bytes(), want) || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
					t.Fatal("public document changed or lost its protections")
				}
			}
		})
	}
	if apiCalls != 0 {
		t.Fatal("preview dispatched an authenticated API")
	}
}

func TestDevelopmentStudioPreviewUsesExplicitUnrelatedPlayerPort(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<html><head></head><body>Studio</body></html>`), 0600); err != nil {
		t.Fatal(err)
	}
	bootstrap, _ := json.Marshal(map[string]any{"kind": "authoring", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("a", 40)})
	config := DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8123", PlayerHost: "127.0.0.1:8459", StudioDirectory: dir, BootstrapJSON: bootstrap, API: http.NotFoundHandler()}
	h, err := NewDevelopmentStudioHostHandler(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.(io.Closer).Close() })
	for _, c := range []struct {
		method, path, site, origin string
		want                       int
	}{
		{"GET", openPlayerPreviewPath, "same-origin", "", 302},
		{"HEAD", openPlayerPreviewPath, "same-origin", "", 302},
		{"POST", openPlayerPreviewPath, "same-origin", "", 405},
		{"OPTIONS", openPlayerPreviewPath, "same-origin", "", 405},
		{"GET", openPlayerPreviewPath + "?next=http://attacker.example", "same-origin", "", 400},
		{"GET", openPlayerPreviewPath, "cross-site", "https://attacker.example", 403},
	} {
		r := httptest.NewRequest(c.method, "http://127.0.0.1:8123"+c.path, nil)
		r.RemoteAddr = "127.0.0.1:40000"
		r.Header.Set("Sec-Fetch-Site", c.site)
		r.Header.Set("Origin", c.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Fatalf("redirect status=%d want=%d", w.Code, c.want)
		}
		if c.want == 302 {
			if w.Header().Get("Location") != "http://127.0.0.1:8459"+publicPreviewPath || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("redirect target differs")
			}
		} else if w.Header().Get("Location") != "" {
			t.Fatal("denial redirected")
		}
		if strings.Contains(w.Body.String(), "de_local_") || (c.method == "HEAD" && w.Body.Len() != 0) {
			t.Fatal("redirect disclosed bootstrap or HEAD body")
		}
	}
	for _, bad := range []string{"", "127.0.0.1:8123", "localhost:8459", "0.0.0.0:8459", "example.com:8459", "http://127.0.0.1:8459", "user@127.0.0.1:8459", "127.0.0.1:8459/a", "127.0.0.1:8459?next=/", "127.0.0.1:8459#fragment", "127.0.0.1:0001", "127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:http"} {
		config.PlayerHost = bad
		if got, err := NewDevelopmentStudioHostHandler(config); err == nil {
			_ = got.(io.Closer).Close()
			t.Fatalf("invalid preview target admitted: %q", bad)
		}
	}
}

func TestDevelopmentHostFreezesBuiltAssetsAcrossParallelBuilds(t *testing.T) {
	dir := t.TempDir()
	index := []byte(`<html><head></head><body>Original verified build</body></html>`)
	if err := os.WriteFile(filepath.Join(dir, "index.html"), index, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bundle.js"), []byte("original-build"), 0600); err != nil {
		t.Fatal(err)
	}
	bootstrap, _ := json.Marshal(map[string]any{"principalId": "de_principal_" + strings.Repeat("0", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("x", 40), "contentHash": "sha256:" + strings.Repeat("a", 64)})
	h, err := NewDevelopmentHostHandler(DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8459", PlayerDirectory: dir, BootstrapJSON: bootstrap, API: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.(io.Closer).Close() })
	for name, value := range map[string]string{"index.html": "<head></head>Replacement build", "bundle.js": "replacement-build", "new-bundle.js": "new-build"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string][]byte{publicPreviewPath: index, "/bundle.js": []byte("original-build")} {
		r := httptest.NewRequest("GET", "http://127.0.0.1:8459"+path, nil)
		r.RemoteAddr = "127.0.0.1:40000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), want) {
			t.Fatalf("parallel build replaced live asset %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	r := httptest.NewRequest("GET", "http://127.0.0.1:8459/new-bundle.js", nil)
	r.RemoteAddr = "127.0.0.1:40000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal("live asset inventory accepted a later build")
	}
	if err := os.Remove(filepath.Join(dir, "index.html")); err != nil {
		t.Fatal(err)
	}
	r = httptest.NewRequest("GET", "http://127.0.0.1:8459"+publicPreviewPath, nil)
	r.RemoteAddr = "127.0.0.1:40000"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), index) {
		t.Fatal("source build deletion invalidated an already started host")
	}
}

func TestDevelopmentAssetCaptureRejectsAnOversizedBuildBeforeServing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<head></head>"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, "oversized.js"))
	if err != nil {
		t.Fatal(err)
	}
	if err = file.Truncate(developmentAssetSingleLimit + 1); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	assets, err := freezeDevelopmentAssets(root)
	if err == nil || assets != nil {
		t.Fatal("oversized build acquired a serving inventory")
	}
}
