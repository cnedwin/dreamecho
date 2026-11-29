package composition

import (
	"crypto/rand"
	"encoding/base64"
	"net"
	"net/http"
	"strconv"
	"strings"
)

const developmentPublicPreviewPath = "/_dreamecho/development/player-preview"
const developmentOpenPlayerPreviewPath = "/_dreamecho/development/open-player-preview"

func literalLoopbackPreviewHost(value string) bool {
	host, port, err := net.SplitHostPort(value)
	ip := net.ParseIP(host)
	if err != nil || ip == nil || !ip.IsLoopback() || len(port) < 1 || len(port) > 5 || port[0] == '0' {
		return false
	}
	for _, r := range port {
		if r < '0' || r > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}

func publicPreviewNavigation(r *http.Request) bool {
	site, mode, dest, user := r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Sec-Fetch-Mode"), r.Header.Get("Sec-Fetch-Dest"), r.Header.Get("Sec-Fetch-User")
	if site == "" && mode == "" && dest == "" && user == "" {
		return true
	}
	if mode != "navigate" || dest != "document" || (user != "" && user != "?1") {
		return false
	}
	switch site {
	case "none", "same-origin":
		return true
	case "same-site", "cross-site":
		return user == "?1"
	default:
		return false
	}
}

// Only this public document bypasses cross-origin navigation rejection. It has
// no session bootstrap and cannot acquire API authority from the caller.
func (h *developmentHost) servePublicPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method unavailable", 405)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "Preview parameters unavailable", 400)
		return
	}
	if !publicPreviewNavigation(r) {
		http.Error(w, "Public document navigation required", 403)
		return
	}
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	h.serveIndex(w, r, false)
}

func (h *developmentHost) serveIndex(w http.ResponseWriter, r *http.Request, includeBootstrap bool) {
	h.serveIndexWithPlaytestLocator(w, r, includeBootstrap, "")
}

func (h *developmentHost) serveIndexWithPlaytestLocator(w http.ResponseWriter, r *http.Request, includeBootstrap bool, grantID string) {
	asset, exists := h.assets["index.html"]
	if !exists {
		http.NotFound(w, r)
		return
	}
	raw := asset.raw
	if len(raw) > 1048576 || !strings.Contains(string(raw), "</head>") {
		http.Error(w, "Invalid development build", 503)
		return
	}
	scriptPolicy := "'self'"
	if includeBootstrap {
		if h.communityEnabled {
			raw = []byte(strings.Replace(string(raw), "</head>", `<meta name="dreamecho-community-enabled" content="1">`+"</head>", 1))
		}
		if h.retailPurchasesEnabled {
			raw = []byte(strings.Replace(string(raw), "</head>", `<meta name="dreamecho-retail-purchases-enabled" content="1">`+"</head>", 1))
		}
		if h.mediaEnabled && h.bootstrapGlobal == "__DREAMECHO_DEVELOPMENT__" {
			raw = []byte(strings.Replace(string(raw), "</head>", `<meta name="dreamecho-media-enabled" content="1">`+"</head>", 1))
		}
		if h.playerRetailTurnsEnabled && !h.studioEntry && h.bootstrapGlobal == "__DREAMECHO_DEVELOPMENT__" {
			raw = []byte(strings.Replace(string(raw), "</head>", `<meta name="dreamecho-player-retail-turns-enabled" content="1">`+"</head>", 1))
		}
		if h.studioEntry && h.authorSyntheticEnabled {
			raw = []byte(strings.Replace(string(raw), "</head>", `<meta name="dreamecho-author-synthetic" content="synthetic_fixture">`+"</head>", 1))
		}
		if h.privatePlaytestEnabled {
			raw = []byte(strings.Replace(string(raw), "</head>", developmentPrivatePlaytestEnabledMarker+"</head>", 1))
			if grantID != "" {
				raw = []byte(strings.Replace(string(raw), "</head>", `<meta name="dreamecho-private-playtest-grant" content="`+grantID+`">`+"</head>", 1))
			}
		}
		if h.studioDestination != "" {
			raw = []byte(strings.Replace(string(raw), "</head>", developmentStudioEntryMarker+"</head>", 1))
		}
		var nonce [18]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			http.Error(w, "Service unavailable", 503)
			return
		}
		n := base64.RawStdEncoding.EncodeToString(nonce[:])
		scriptPolicy += " 'nonce-" + n + "'"
		raw = []byte(strings.Replace(string(raw), "</head>", "<script nonce=\""+n+"\">window."+h.bootstrapGlobal+"="+string(h.bootstrap)+";</script></head>", 1))
	}
	mediaPolicy, imagePolicy := "'none'", "'self' data:"
	if h.mediaEnabled && includeBootstrap {
		mediaPolicy, imagePolicy = "'self' blob:", "'self' data: blob:"
	}
	if h.studioEntry && includeBootstrap {
		// Studio previews materialized image bytes after the client's source,
		// lease and content-hash checks. This does not enable scripts or video.
		imagePolicy = "'self' data: blob:"
	}
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src "+scriptPolicy+"; style-src 'self' 'unsafe-inline'; img-src "+imagePolicy+"; media-src "+mediaPolicy+"; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == "GET" {
		_, _ = w.Write(raw)
	}
}
