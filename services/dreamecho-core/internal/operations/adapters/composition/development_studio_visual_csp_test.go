package composition

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestDevelopmentStudioVisualBlobCSPIsolation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<html><head></head><body>test</body></html>`), 0600); err != nil {
		t.Fatal(err)
	}
	token := "de_local_" + strings.Repeat("a", 40)
	author, _ := json.Marshal(map[string]any{"kind": "authoring", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": token})
	operations, _ := json.Marshal(map[string]any{"kind": "operations", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": token})
	player, _ := json.Marshal(map[string]any{"principalId": "de_principal_" + strings.Repeat("0", 26), "sessionEpoch": 1, "accessToken": token, "contentHash": "sha256:" + strings.Repeat("a", 64)})
	api := http.NotFoundHandler()
	studio, err := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8081", PlayerHost: "127.0.0.1:8080", StudioDirectory: dir, BootstrapJSON: author, API: api})
	if err != nil {
		t.Fatal(err)
	}
	playerHost, err := NewDevelopmentHostHandler(DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8080", PlayerDirectory: dir, BootstrapJSON: player, API: api})
	if err != nil {
		t.Fatal(err)
	}
	ops, err := NewDevelopmentOperationsHostHandler(DevelopmentOperationsHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8082", PlayerHost: "127.0.0.1:8080", StudioHost: "127.0.0.1:8081", StudioDirectory: dir, BootstrapJSON: operations, API: api})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, host string
		handler    http.Handler
		images     []string
	}{
		{"studio", "127.0.0.1:8081", studio, []string{"'self'", "data:", "blob:"}},
		{"player", "127.0.0.1:8080", playerHost, []string{"'self'", "data:"}},
		{"operations", "127.0.0.1:8082", ops, []string{"'self'", "data:"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if closer, ok := tc.handler.(io.Closer); ok {
				t.Cleanup(func() { _ = closer.Close() })
			}
			req := httptest.NewRequest("GET", "http://"+tc.host+"/", nil)
			req.Host = tc.host
			req.RemoteAddr = "127.0.0.1:40000"
			req.Header.Set("Sec-Fetch-Site", "none")
			w := httptest.NewRecorder()
			tc.handler.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status %d", w.Code)
			}
			policies := w.Header().Values("Content-Security-Policy")
			if len(policies) != 1 {
				t.Fatalf("expected one policy, got %d", len(policies))
			}
			directives := map[string][]string{}
			for _, part := range strings.Split(policies[0], ";") {
				fields := strings.Fields(part)
				if len(fields) == 0 {
					continue
				}
				if _, exists := directives[fields[0]]; exists {
					t.Fatalf("duplicate directive %s", fields[0])
				}
				directives[fields[0]] = fields[1:]
			}
			exact := func(name string, want ...string) {
				t.Helper()
				got, ok := directives[name]
				if !ok {
					t.Errorf("missing directive %s", name)
					return
				}
				got = append([]string(nil), got...)
				want = append([]string(nil), want...)
				sort.Strings(got)
				sort.Strings(want)
				if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
					t.Errorf("%s=%q want %q", name, got, want)
				}
			}
			exact("img-src", tc.images...)
			exact("connect-src", "'self'")
			exact("object-src", "'none'")
			exact("base-uri", "'none'")
			exact("frame-ancestors", "'none'")
			scripts := directives["script-src"]
			nonce := regexp.MustCompile(`^'nonce-[A-Za-z0-9+/]{24}'$`)
			if len(scripts) != 2 || !((scripts[0] == "'self'" && nonce.MatchString(scripts[1])) || (scripts[1] == "'self'" && nonce.MatchString(scripts[0]))) {
				t.Errorf("script-src unexpected: %q", scripts)
			}
		})
	}
}
