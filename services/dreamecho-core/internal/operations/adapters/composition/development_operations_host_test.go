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

func TestDevelopmentOperationsHostIsSeparateAndOriginBound(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<html><head></head><body>DreamEcho Operations</body></html>`), 0600); e != nil {
		t.Fatal(e)
	}
	bootstrap, _ := json.Marshal(map[string]any{"kind": "operations", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("a", 40)})
	h, e := NewDevelopmentOperationsHostHandler(DevelopmentOperationsHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8082", PlayerHost: "127.0.0.1:8080", StudioHost: "127.0.0.1:8081", StudioDirectory: dir, BootstrapJSON: bootstrap, API: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = h.(io.Closer).Close() })
	for _, c := range []struct {
		host, origin, site string
		want               int
	}{
		{"127.0.0.1:8082", "", "none", 200},
		{"127.0.0.1:8080", "", "none", 403},
		{"127.0.0.1:8082", "http://127.0.0.1:8080", "same-site", 403},
		{"127.0.0.1:8082", "https://attacker.example", "cross-site", 403},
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
				t.Fatal("Operations bootstrap isolation/protection missing")
			}
		} else if strings.Contains(w.Body.String(), "de_local_") {
			t.Fatal("bootstrap leaked")
		}
	}
	for _, target := range []string{"/_dreamecho/development/open-player-preview", "/_dreamecho/development/open-studio", "/_dreamecho/development/open-private-playtest"} {
		r := httptest.NewRequest("GET", "http://127.0.0.1:8082"+target, nil)
		r.RemoteAddr = "127.0.0.1:40000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code >= 300 && w.Code < 400 || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "de_local_") {
			t.Fatal("operations host forwarded authority through navigation")
		}
	}
	r := httptest.NewRequest("POST", "http://127.0.0.1:8082/api/dreamecho/v1/content-packages", nil)
	r.RemoteAddr = "127.0.0.1:40000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 204 {
		t.Fatal("same-origin API unavailable")
	}
}

func TestDevelopmentOperationsHostRejectsPlayerOrAmbiguousBootstrap(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("<head></head>"), 0600)
	base := map[string]any{"kind": "operations", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("a", 40)}
	for _, change := range []func(map[string]any){func(v map[string]any) { delete(v, "kind") }, func(v map[string]any) { v["kind"] = "authoring" }, func(v map[string]any) { v["kind"] = "player" }, func(v map[string]any) { v["sessionEpoch"] = -1 }, func(v map[string]any) { v["sessionEpoch"] = "1" }, func(v map[string]any) { v["sessionEpoch"] = uint64(9007199254740992) }, func(v map[string]any) { v["contentHash"] = "sha256:" + strings.Repeat("a", 64) }, func(v map[string]any) { v["sessionEpoch"] = nil }} {
		v := map[string]any{}
		for k, x := range base {
			v[k] = x
		}
		change(v)
		raw, _ := json.Marshal(v)
		if h, e := NewDevelopmentOperationsHostHandler(DevelopmentOperationsHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8082", PlayerHost: "127.0.0.1:8080", StudioHost: "127.0.0.1:8081", StudioDirectory: dir, BootstrapJSON: raw, API: http.NotFoundHandler()}); e == nil {
			_ = h.(io.Closer).Close()
			t.Fatal("ambiguous bootstrap accepted")
		}
	}
	raw, _ := json.Marshal(base)
	for _, host := range []string{"0.0.0.0:8082", "localhost:8082", "127.0.0.1:8081", "[::1]:8081", "127.0.0.1:08082", "127.0.0.1:0", "127.0.0.1:65536"} {
		if _, e := NewDevelopmentOperationsHostHandler(DevelopmentOperationsHostConfig{ExplicitDevelopmentLoopback: true, Host: host, PlayerHost: "127.0.0.1:8080", StudioHost: "127.0.0.1:8081", StudioDirectory: dir, BootstrapJSON: raw, API: http.NotFoundHandler()}); e == nil {
			t.Fatal("nonliteral loopback accepted")
		}
	}
	if _, e := NewDevelopmentOperationsHostHandler(DevelopmentOperationsHostConfig{Host: "127.0.0.1:8082", PlayerHost: "127.0.0.1:8080", StudioHost: "127.0.0.1:8081", StudioDirectory: dir, BootstrapJSON: raw, API: http.NotFoundHandler()}); e == nil {
		t.Fatal("implicit operations")
	}
}
