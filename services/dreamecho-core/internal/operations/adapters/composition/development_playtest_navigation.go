package composition

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const developmentOpenPrivatePlaytestPath = "/_dreamecho/development/open-private-playtest/"
const developmentPrivatePlaytestEntryPath = "/_dreamecho/development/private-playtest-entry/"
const developmentPrivatePlaytestPath = "/_dreamecho/development/private-playtest/"
const developmentPrivatePlaytestEnabledMarker = `<meta name="dreamecho-private-playtest-enabled" content="1">`

var developmentPlaytestGrantID = regexp.MustCompile(`^de_playtestgrant_[0-9a-hjkmnp-tv-z]{26}$`)

// A locator chooses a resource to reauthorize. It never transfers AUTHOR state,
// a token, a projection, or a client claim of grant validity.
func (h *developmentHost) playtestNavigation(w http.ResponseWriter, r *http.Request, prefix string) (string, bool) {
	if !h.privatePlaytestEnabled {
		http.NotFound(w, r)
		return "", false
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method unavailable", http.StatusMethodNotAllowed)
		return "", false
	}
	grantID := strings.TrimPrefix(r.URL.Path, prefix)
	if r.URL.RawQuery != "" || r.URL.ForceQuery || !developmentPlaytestGrantID.MatchString(grantID) {
		http.Error(w, "Exact grant locator required", http.StatusBadRequest)
		return "", false
	}
	if !publicPreviewNavigation(r) {
		http.Error(w, "Document navigation required", http.StatusForbidden)
		return "", false
	}
	return grantID, true
}

func (h *developmentHost) openPrivatePlaytest(w http.ResponseWriter, r *http.Request) {
	if !h.studioEntry || h.privatePlaytestDestination == "" {
		http.NotFound(w, r)
		return
	}
	grantID, ok := h.playtestNavigation(w, r, developmentOpenPrivatePlaytestPath)
	if !ok {
		return
	}
	destination := (&url.URL{Scheme: "http", Host: h.privatePlaytestDestination, Path: developmentPrivatePlaytestEntryPath + grantID}).String()
	http.Redirect(w, r, destination, http.StatusFound)
}

// This scriptless public landing requires a second explicit same-origin click
// before the Player document may receive its separate in-memory session.
func (h *developmentHost) servePrivatePlaytestLanding(w http.ResponseWriter, r *http.Request) {
	grantID, ok := h.playtestNavigation(w, r, developmentPrivatePlaytestEntryPath)
	if !ok {
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == "GET" {
		_, _ = w.Write([]byte(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"/><title>DreamEcho private playtest</title></head><body><h1>DreamEcho private playtest / 私有试演</h1><p>This opens a separate player session. / 将使用独立的玩家身份进入。</p><p><a href="` + developmentPrivatePlaytestPath + grantID + `">Open private playtest / 进入私有试演</a></p></body></html>`))
	}
}

func (h *developmentHost) servePrivatePlaytestDocument(w http.ResponseWriter, r *http.Request) {
	if !h.publicPreview {
		http.NotFound(w, r)
		return
	}
	grantID, ok := h.playtestNavigation(w, r, developmentPrivatePlaytestPath)
	if !ok {
		return
	}
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	h.serveIndexWithPlaytestLocator(w, r, true, grantID)
}
