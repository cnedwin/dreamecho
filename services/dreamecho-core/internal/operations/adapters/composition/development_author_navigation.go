package composition

import (
	"net/http"
	"net/url"
)

const developmentOpenStudioPath = "/_dreamecho/development/open-studio"
const developmentStudioEntryPath = "/_dreamecho/development/studio-entry"
const developmentStudioEntryMarker = `<meta name="dreamecho-development-studio-entry" content="/_dreamecho/development/open-studio">`
const developmentStudioEntryDocument = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"/><title>DreamEcho author workspace</title></head><body><h1>DreamEcho Studio</h1><p>This development author workspace uses a separate session from your player account.</p><p><a href="/">Open author workspace</a></p></body></html>`

func developmentStudioDestination(host string) string {
	if host == "" {
		return ""
	}
	return (&url.URL{Scheme: "http", Host: host, Path: developmentStudioEntryPath}).String()
}

func (h *developmentHost) openStudio(w http.ResponseWriter, r *http.Request) {
	if h.studioDestination == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method unavailable", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "Navigation parameters unavailable", http.StatusBadRequest)
		return
	}
	if !publicPreviewNavigation(r) {
		http.Error(w, "Document navigation required", http.StatusForbidden)
		return
	}
	http.Redirect(w, r, h.studioDestination, http.StatusFound)
}

// This document carries no session and performs no automatic step into the
// private AUTHOR document. The next navigation is an explicit same-origin click.
func (h *developmentHost) serveStudioEntry(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method unavailable", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "Navigation parameters unavailable", http.StatusBadRequest)
		return
	}
	if !publicPreviewNavigation(r) {
		http.Error(w, "Document navigation required", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == "GET" {
		_, _ = w.Write([]byte(developmentStudioEntryDocument))
	}
}
