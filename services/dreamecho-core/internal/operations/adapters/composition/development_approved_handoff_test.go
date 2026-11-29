package composition

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApprovedPlayerHandoffSeparatesSessions(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "index.html"), []byte("<html><head></head><body>app</body></html>"), 0600); err != nil {
		t.Fatal(err)
	}
	author, _ := json.Marshal(map[string]any{"kind": "authoring", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("a", 40)})
	player, _ := json.Marshal(map[string]any{"principalId": "de_principal_" + strings.Repeat("2", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("b", 40), "contentHash": "sha256:" + strings.Repeat("a", 64)})
	studio, e := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8123", PlayerHost: "127.0.0.1:8459", StudioDirectory: d, BootstrapJSON: author, API: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}
	p, e := NewDevelopmentHostHandler(DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8459", PlayerDirectory: d, BootstrapJSON: player, API: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}
	req := func(h http.Handler, method, path, host, site, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		r.RemoteAddr = "127.0.0.1:40000"
		r.Header.Set("Sec-Fetch-Site", site)
		if site != "" {
			r.Header.Set("Sec-Fetch-Mode", "navigate")
			r.Header.Set("Sec-Fetch-Dest", "document")
			r.Header.Set("Sec-Fetch-User", "?1")
		}
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	path := "/_dreamecho/development/open-approved-player"
	landing := "/_dreamecho/development/approved-player-entry"
	if w := req(studio, "GET", path, "127.0.0.1:8123", "same-origin", ""); w.Code != 302 || w.Header().Get("Location") != "http://127.0.0.1:8459"+landing || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("redirect %d %q", w.Code, w.Header().Get("Location"))
	}
	for _, c := range []struct {
		method, path, site, origin string
		want                       int
	}{{"POST", path, "same-origin", "", 405}, {"GET", path + "?next=/", "same-origin", "", 400}, {"GET", path, "cross-site", "https://evil.example", 403}} {
		if w := req(studio, c.method, c.path, "127.0.0.1:8123", c.site, c.origin); w.Code != c.want {
			t.Fatalf("studio denial %d want %d", w.Code, c.want)
		}
	}
	w := req(p, "GET", landing, "127.0.0.1:8459", "same-site", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "de_local_") || !strings.Contains(w.Body.String(), "#dreamecho-approved-story?") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src") {
		t.Fatalf("uncredentialed landing %d", w.Code)
	}
	if w = req(p, "POST", landing, "127.0.0.1:8459", "same-origin", ""); w.Code != 405 {
		t.Fatal("landing method")
	}
	if w = req(p, "GET", "/", "127.0.0.1:8459", "same-site", ""); w.Code != 403 {
		t.Fatal("cross origin root admitted")
	}
	if w = req(p, "GET", "/", "127.0.0.1:8459", "same-origin", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "de_local_") {
		t.Fatal("same origin player root unavailable")
	}
}
