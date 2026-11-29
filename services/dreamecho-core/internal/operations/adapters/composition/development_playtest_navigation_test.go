package composition

import (
	"encoding/xml"
	"io"
	"net/http"
	"strings"
	"testing"
)

const playtestNavigationGrant = "de_playtestgrant_00000000000000000000000000"
const openPrivatePath = "/_dreamecho/development/open-private-playtest/"
const privateEntryPath = "/_dreamecho/development/private-playtest-entry/"
const privateDocumentPath = "/_dreamecho/development/private-playtest/"

func privateNavigationHosts(t *testing.T, enabled bool) (http.Handler, http.Handler) {
	t.Helper()
	dir, player, author := navigationFixture(t)
	p, err := NewDevelopmentHostHandler(DevelopmentHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8459", StudioHost: "127.0.0.1:8123", PlayerDirectory: dir, BootstrapJSON: player, API: http.NotFoundHandler(), PrivatePlaytestEnabled: enabled})
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewDevelopmentStudioHostHandler(DevelopmentStudioHostConfig{ExplicitDevelopmentLoopback: true, Host: "127.0.0.1:8123", PlayerHost: "127.0.0.1:8459", StudioDirectory: dir, BootstrapJSON: author, API: http.NotFoundHandler(), PrivatePlaytestEnabled: enabled})
	if err != nil {
		t.Fatal(err)
	}
	return p, a
}

func TestPrivatePlaytestNavigationIsExplicitLocatorOnly(t *testing.T) {
	p, a := privateNavigationHosts(t, true)
	w := navigationRequest(a, "GET", openPrivatePath+playtestNavigationGrant, "127.0.0.1:8123", "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "")
	if w.Code != 302 || w.Header().Get("Location") != "http://127.0.0.1:8459"+privateEntryPath+playtestNavigationGrant {
		t.Fatalf("wrong fixed destination: %d %s", w.Code, w.Header().Get("Location"))
	}
	w = navigationRequest(p, "GET", privateEntryPath+playtestNavigationGrant, "127.0.0.1:8459", "127.0.0.1:40000", "same-site", "navigate", "document", "?1", "")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'none'") {
		t.Fatalf("landing policy: %d %v", w.Code, w.Header())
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
		if n, ok := token.(xml.StartElement); ok {
			switch n.Name.Local {
			case "html", "head", "meta", "title", "body", "h1", "p", "a":
			default:
				t.Fatalf("active or unexpected landing element: %s", n.Name.Local)
			}
			for _, attr := range n.Attr {
				if n.Name.Local == "a" && attr.Name.Local == "href" && attr.Value == privateDocumentPath+playtestNavigationGrant {
					links++
				} else if !((n.Name.Local == "html" && attr.Name.Local == "lang") || (n.Name.Local == "meta" && attr.Name.Local == "charset")) {
					t.Fatalf("unexpected landing attribute: %s", attr.Name.Local)
				}
			}
		}
	}
	if links != 1 || strings.Contains(w.Body.String(), "de_local_") || strings.Contains(w.Body.String(), "__DREAMECHO") {
		t.Fatal("landing transferred session or lacks one explicit step")
	}
	w = navigationRequest(p, "GET", privateDocumentPath+playtestNavigationGrant, "127.0.0.1:8459", "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `name="dreamecho-private-playtest-grant" content="`+playtestNavigationGrant+`"`) || !strings.Contains(w.Body.String(), "window.__DREAMECHO_DEVELOPMENT__=") || strings.Contains(w.Body.String(), "__DREAMECHO_STUDIO_DEVELOPMENT__") {
		t.Fatal("private document lost locator or independent PLAYER bootstrap")
	}
	for _, item := range []struct {
		h    http.Handler
		host string
	}{{a, "127.0.0.1:8123"}, {p, "127.0.0.1:8459"}} {
		w = navigationRequest(item.h, "GET", "/", item.host, "127.0.0.1:40000", "none", "navigate", "document", "", "")
		if strings.Count(w.Body.String(), `name="dreamecho-private-playtest-enabled" content="1"`) != 1 || strings.Contains(w.Body.String(), `name="dreamecho-private-playtest-grant"`) {
			t.Fatal("root capability must have no selected grant")
		}
	}
	w = navigationRequest(p, "GET", developmentPublicPreviewPath, "127.0.0.1:8459", "127.0.0.1:40000", "same-site", "navigate", "document", "?1", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "dreamecho-private-playtest") || strings.Contains(w.Body.String(), "de_local_") {
		t.Fatal("public preview received private playtest capability")
	}
}

func TestPrivatePlaytestNavigationRejectsCrossOriginPrivateStepAndAmbiguousLocators(t *testing.T) {
	p, a := privateNavigationHosts(t, true)
	for _, item := range []struct {
		h          http.Handler
		host, path string
		landing    bool
	}{{a, "127.0.0.1:8123", openPrivatePath, false}, {p, "127.0.0.1:8459", privateEntryPath, true}, {p, "127.0.0.1:8459", privateDocumentPath, false}} {
		for _, suffix := range []string{"", "de_playtestgrant_0000000000000000000000000", playtestNavigationGrant + "/", playtestNavigationGrant + "/x", strings.Replace(playtestNavigationGrant, "de_", "DE_", 1), playtestNavigationGrant + "?returnUrl=http://attacker.example/", playtestNavigationGrant + "?"} {
			w := navigationRequest(item.h, "GET", item.path+suffix, item.host, "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "")
			if w.Code != 400 && w.Code != 404 {
				t.Fatalf("ambiguous path admitted: %s %d", item.path+suffix, w.Code)
			}
			if strings.Contains(w.Body.String(), "de_local_") || w.Header().Get("Location") != "" {
				t.Fatal("invalid locator transferred capability")
			}
		}
		for _, site := range []string{"same-site", "cross-site"} {
			w := navigationRequest(item.h, "GET", item.path+playtestNavigationGrant, item.host, "127.0.0.1:40000", site, "navigate", "document", "?1", "")
			want := 403
			if item.landing {
				want = 200
			}
			if w.Code != want {
				t.Fatalf("%s %s: %d want %d", item.path, site, w.Code, want)
			}
		}
		for _, c := range []struct {
			method, remote, mode, dest, user string
			want                             int
		}{{"POST", "127.0.0.1:40000", "navigate", "document", "?1", 405}, {"GET", "10.0.0.1:40000", "navigate", "document", "?1", 403}, {"GET", "127.0.0.1:40000", "cors", "empty", "", 403}, {"GET", "127.0.0.1:40000", "navigate", "iframe", "?1", 403}} {
			w := navigationRequest(item.h, c.method, item.path+playtestNavigationGrant, item.host, c.remote, "same-origin", c.mode, c.dest, c.user, "")
			if w.Code != c.want || strings.Contains(w.Body.String(), "de_local_") {
				t.Fatalf("navigation boundary: %s %d want %d", item.path, w.Code, c.want)
			}
		}
		w := navigationRequest(item.h, "HEAD", item.path+playtestNavigationGrant, item.host, "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "")
		if (w.Code != 200 && w.Code != 302) || w.Body.Len() != 0 {
			t.Fatal("HEAD must preserve status without body")
		}
	}
}

func TestPrivatePlaytestNavigationIsDisabledByDefault(t *testing.T) {
	p, a := privateNavigationHosts(t, false)
	for _, item := range []struct {
		h          http.Handler
		host, path string
	}{{a, "127.0.0.1:8123", openPrivatePath}, {p, "127.0.0.1:8459", privateEntryPath}, {p, "127.0.0.1:8459", privateDocumentPath}} {
		w := navigationRequest(item.h, "GET", item.path+playtestNavigationGrant, item.host, "127.0.0.1:40000", "same-origin", "navigate", "document", "?1", "")
		if w.Code != 404 || strings.Contains(w.Body.String(), "de_local_") {
			t.Fatalf("disabled path: %s %d", item.path, w.Code)
		}
		w = navigationRequest(item.h, "GET", "/", item.host, "127.0.0.1:40000", "none", "navigate", "document", "", "")
		if strings.Contains(w.Body.String(), "dreamecho-private-playtest") {
			t.Fatal("incomplete composition advertised feature")
		}
	}
}
