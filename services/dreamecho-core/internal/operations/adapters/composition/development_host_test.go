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

func TestDevelopmentHostNeverExposesBootstrapAcrossOriginsOrHosts(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<html><head></head><body>DreamEcho</body></html>`), 0600); e != nil {
		t.Fatal(e)
	}
	bootstrap, _ := json.Marshal(map[string]any{"principalId": "de_principal_" + strings.Repeat("0", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("x", 40), "contentHash": "sha256:" + strings.Repeat("a", 64)})
	h, e := NewDevelopmentHostHandler(DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8080", PlayerDirectory: dir, BootstrapJSON: bootstrap, API: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if closer, ok := h.(interface{ Close() error }); ok {
			_ = closer.Close()
		}
	})
	for _, c := range []struct {
		host, remote, origin, fetch string
		status                      int
	}{{"127.0.0.1:8080", "127.0.0.1:40000", "", "none", 200}, {"attacker.example", "127.0.0.1:40000", "", "none", 403}, {"127.0.0.1:8080", "10.0.0.1:40000", "", "none", 403}, {"127.0.0.1:8080", "127.0.0.1:40000", "https://attacker.example", "cross-site", 403}, {"127.0.0.1:8080", "127.0.0.1:40000", "", "cross-site", 403}} {
		r := httptest.NewRequest("GET", "http://"+c.host+"/", nil)
		r.Host = c.host
		r.RemoteAddr = c.remote
		r.Header.Set("Origin", c.origin)
		r.Header.Set("Sec-Fetch-Site", c.fetch)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Fatalf("host boundary status=%d want=%d", w.Code, c.status)
		}
		if c.status == 200 {
			if !strings.Contains(w.Body.String(), "window.__DREAMECHO_DEVELOPMENT__=") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "nonce-") || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("missing memory bootstrap protections")
			}
		} else if strings.Contains(w.Body.String(), "de_local_") {
			t.Fatal("bootstrap leaked")
		}
	}
	if _, e = NewDevelopmentHostHandler(DevelopmentHostConfig{Host: "127.0.0.1:8080", PlayerDirectory: dir, BootstrapJSON: bootstrap, API: http.NotFoundHandler()}); e == nil {
		t.Fatal("development host enabled implicitly")
	}
}
