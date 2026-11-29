package composition

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const openStudioPath = "/_dreamecho/development/open-studio"
const studioEntryPath = "/_dreamecho/development/studio-entry"
const studioEntryMarker = `<meta name="dreamecho-development-studio-entry" content="/_dreamecho/development/open-studio">`

func navigationFixture(t *testing.T) (string, []byte, []byte) {
	t.Helper()
	dir := t.TempDir()
	index := []byte(`<html><head></head><body>Frozen application build</body></html>`)
	if err := os.WriteFile(filepath.Join(dir, "index.html"), index, 0600); err != nil {
		t.Fatal(err)
	}
	player, _ := json.Marshal(map[string]any{"principalId": "de_principal_" + strings.Repeat("0", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("p", 40), "contentHash": "sha256:" + strings.Repeat("a", 64)})
	author, _ := json.Marshal(map[string]any{"kind": "authoring", "principalId": "de_principal_" + strings.Repeat("1", 26), "sessionEpoch": 1, "accessToken": "de_local_" + strings.Repeat("a", 40)})
	return dir, player, author
}

func navigationRequest(h http.Handler, method, path, host, remote, site, mode, dest, user, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, nil)
	r.RemoteAddr = remote
	r.Header.Set("Sec-Fetch-Site", site)
	r.Header.Set("Sec-Fetch-Mode", mode)
	r.Header.Set("Sec-Fetch-Dest", dest)
	r.Header.Set("Sec-Fetch-User", user)
	r.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestDevelopmentStudioEntryIsScriptlessAndKeepsAuthorRootPrivate(t *testing.T) {
	dir, _, author := navigationFixture(t)
	apiCalls := 0
	h, err := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8123", PlayerHost: "127.0.0.1:8459", StudioDirectory: dir, BootstrapJSON: author, API: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { apiCalls++ })})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path, site, mode, dest, user string
		want                                 int
	}{
		{"GET", studioEntryPath, "same-site", "navigate", "document", "?1", 200},
		{"GET", studioEntryPath, "cross-site", "navigate", "document", "?1", 200},
		{"HEAD", studioEntryPath, "same-origin", "navigate", "document", "", 200},
		{"GET", studioEntryPath, "", "", "", "", 200},
		{"GET", studioEntryPath, "same-site", "navigate", "document", "", 403},
		{"GET", studioEntryPath, "same-site", "navigate", "iframe", "?1", 403},
		{"GET", studioEntryPath, "same-site", "cors", "empty", "?1", 403},
		{"POST", studioEntryPath, "same-origin", "navigate", "document", "?1", 405},
		{"GET", studioEntryPath + "?next=/", "same-origin", "navigate", "document", "?1", 400},
		{"GET", "/", "same-site", "navigate", "document", "?1", 403},
		{"GET", "/index.html", "same-site", "navigate", "document", "?1", 403},
		{"GET", "/api/dreamecho/v1/content-packages", "same-site", "navigate", "document", "?1", 403},
	} {
		w := navigationRequest(h, c.method, c.path, "127.0.0.1:8123", "127.0.0.1:40000", c.site, c.mode, c.dest, c.user, "")
		if w.Code != c.want {
			t.Fatalf("entry %s %s %s: status %d want %d", c.method, c.path, c.site, w.Code, c.want)
		}
		if c.want != 200 {
			continue
		}
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'none'") || w.Header().Get("Location") != "" {
			t.Fatal("entry changed navigation or privacy policy")
		}
		if c.method == "HEAD" {
			if w.Body.Len() != 0 {
				t.Fatal("HEAD entry had a body")
			}
			continue
		}
		decoder := xml.NewDecoder(strings.NewReader(w.Body.String()))
		links := 0
		for {
			token, err := decoder.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if node, ok := token.(xml.StartElement); ok {
				if node.Name.Local != "html" && node.Name.Local != "head" && node.Name.Local != "meta" && node.Name.Local != "title" && node.Name.Local != "body" && node.Name.Local != "h1" && node.Name.Local != "p" && node.Name.Local != "a" {
					t.Fatalf("entry has unexpected executable/resource element %s", node.Name.Local)
				}
				for _, attr := range node.Attr {
					if node.Name.Local == "a" && attr.Name.Local == "href" && attr.Value == "/" {
						links++
					} else if !((node.Name.Local == "html" && attr.Name.Local == "lang") || (node.Name.Local == "meta" && attr.Name.Local == "charset")) {
						t.Fatalf("unexpected entry attribute %s=%s", attr.Name.Local, attr.Value)
					}
				}
			}
		}
		if links != 1 || strings.Contains(w.Body.String(), "de_local_") || strings.Contains(w.Body.String(), "__DREAMECHO") {
			t.Fatal("entry must offer one explicit same-origin step without bootstrap")
		}
	}
	if apiCalls != 0 {
		t.Fatal("document navigation called an authenticated API")
	}
	w := navigationRequest(h, "GET", "/", "127.0.0.1:8123", "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "window.__DREAMECHO_STUDIO_DEVELOPMENT__=") || strings.Contains(w.Body.String(), "window.__DREAMECHO_DEVELOPMENT__=") {
		t.Fatal("explicit same-origin step did not reach the separate AUTHOR workspace")
	}
}

func TestDevelopmentPlayerStudioPairingUsesConfiguredPortAndPrivateMarker(t *testing.T) {
	dir, player, _ := navigationFixture(t)
	for _, configured := range []bool{false, true} {
		config := DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8459", PlayerDirectory: dir, BootstrapJSON: player, API: http.NotFoundHandler()}
		if configured {
			config.StudioHost = "127.0.0.1:8123"
		}
		h, err := NewDevelopmentHostHandler(config)
		if err != nil {
			t.Fatal(err)
		}
		w := navigationRequest(h, "GET", openStudioPath, "127.0.0.1:8459", "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "")
		want := 404
		if configured {
			want = 302
		}
		if w.Code != want {
			t.Fatalf("configured=%v: status %d want %d", configured, w.Code, want)
		}
		if configured && w.Header().Get("Location") != "http://127.0.0.1:8123"+studioEntryPath {
			t.Fatal("configured target was not exact")
		}
		private := navigationRequest(h, "GET", "/", "127.0.0.1:8459", "127.0.0.1:40000", "none", "navigate", "document", "", "")
		if strings.Contains(private.Body.String(), studioEntryMarker) != configured {
			t.Fatal("private document advertised the wrong navigation capability")
		}
		public := navigationRequest(h, "GET", publicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", "same-site", "navigate", "document", "?1", "")
		raw, _ := os.ReadFile(filepath.Join(dir, "index.html"))
		if public.Code != 200 || public.Body.String() != string(raw) {
			t.Fatal("public preview received private navigation or bootstrap")
		}
	}
}

func TestDevelopmentStudioNavigationRejectsCallerTargetsAndUntrustedHosts(t *testing.T) {
	dir, player, author := navigationFixture(t)
	config := DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8459", StudioHost: "127.0.0.1:8123", PlayerDirectory: dir, BootstrapJSON: player, API: http.NotFoundHandler()}
	h, err := NewDevelopmentHostHandler(config)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path, host, remote, site, mode, dest, user, origin string
		want                                                       int
	}{
		{"HEAD", openStudioPath, config.Host, "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "", 302},
		{"POST", openStudioPath, config.Host, "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "", 405},
		{"OPTIONS", openStudioPath, config.Host, "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "", 405},
		{"GET", openStudioPath + "?next=http://attacker.example/", config.Host, "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "", 400},
		{"GET", openStudioPath + "?", config.Host, "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "", 400},
		{"GET", openStudioPath, config.Host, "127.0.0.1:40000", "same-site", "navigate", "document", "?1", "http://127.0.0.1:8123", 403},
		{"GET", openStudioPath, config.Host, "127.0.0.1:40000", "cross-site", "navigate", "document", "?1", "https://attacker.example", 403},
		{"GET", openStudioPath, config.Host, "127.0.0.1:40000", "same-origin", "cors", "empty", "", "", 403},
		{"GET", openStudioPath, "attacker.example", "127.0.0.1:40000", "none", "navigate", "document", "", "", 403},
		{"GET", openStudioPath, config.Host, "10.0.0.1:40000", "none", "navigate", "document", "", "", 403},
		{"GET", "/%5fdreamecho/development/open-studio", config.Host, "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "", 403},
	} {
		w := navigationRequest(h, c.method, c.path, c.host, c.remote, c.site, c.mode, c.dest, c.user, c.origin)
		if w.Code != c.want || (c.want != 302 && w.Header().Get("Location") != "") || (c.method == "HEAD" && w.Body.Len() != 0) {
			t.Fatalf("source boundary %s %s %s: status %d want %d", c.method, c.path, c.site, w.Code, c.want)
		}
	}
	for _, bad := range []string{"127.0.0.1:8459", "localhost:8123", "0.0.0.0:8123", "example.com:8123", "http://127.0.0.1:8123", "user@127.0.0.1:8123", "127.0.0.1:8123/a", "127.0.0.1:8123?next=/", "127.0.0.1:8123#fragment", "127.0.0.1:0001", "127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:http"} {
		config.StudioHost = bad
		if _, err := NewDevelopmentHostHandler(config); err == nil {
			t.Fatalf("unsafe Studio destination accepted: %s", bad)
		}
	}
	studio, err := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8123", PlayerHost: "127.0.0.1:8459", StudioDirectory: dir, BootstrapJSON: author, API: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ host, remote, path string }{{"attacker.example", "127.0.0.1:40000", studioEntryPath}, {"127.0.0.1:8123", "10.0.0.1:40000", studioEntryPath}, {"127.0.0.1:8123", "127.0.0.1:40000", "/%5fdreamecho/development/studio-entry"}} {
		w := navigationRequest(studio, "GET", c.path, c.host, c.remote, "same-site", "navigate", "document", "?1", "")
		if w.Code != 403 {
			t.Fatalf("public landing lost base host admission: %d", w.Code)
		}
	}
}
