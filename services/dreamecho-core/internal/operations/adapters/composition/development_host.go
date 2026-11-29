package composition

import (
	"bytes"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type DevelopmentHostConfig struct {
	ExplicitDevelopmentLoopback bool
	Host, PlayerDirectory       string
	StudioHost                  string
	// Composition enables this only after the complete private entry lifecycle is installed.
	PrivatePlaytestEnabled   bool
	PlayerRetailTurnsEnabled bool
	MediaEnabled             bool
	CommunityEnabled         bool
	RetailPurchasesEnabled   bool
	BootstrapJSON            []byte
	API                      http.Handler
}
type developmentHost struct {
	host                       string
	assets                     map[string]developmentAsset
	bootstrap                  []byte
	bootstrapGlobal            string
	api                        http.Handler
	publicPreview              bool
	previewDestination         string
	studioEntry                bool
	authorSyntheticEnabled     bool
	studioDestination          string
	privatePlaytestEnabled     bool
	playerRetailTurnsEnabled   bool
	mediaEnabled               bool
	retailPurchasesEnabled     bool
	communityEnabled           bool
	privatePlaytestDestination string
}

var bootstrapPrincipal = regexp.MustCompile(`^de_principal_[0-9a-hjkmnp-tv-z]{26}$`)
var bootstrapHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func NewDevelopmentHostHandler(c DevelopmentHostConfig) (http.Handler, error) {
	address, port, e := net.SplitHostPort(c.Host)
	if e != nil || port == "" || net.ParseIP(address) == nil || !net.ParseIP(address).IsLoopback() || !c.ExplicitDevelopmentLoopback || c.API == nil {
		return nil, errors.New("explicit literal-loopback development host required")
	}
	if c.StudioHost != "" && (!literalLoopbackPreviewHost(c.StudioHost) || c.StudioHost == c.Host) {
		return nil, errors.New("distinct literal-loopback Studio target required")
	}
	if _, e = wire.CanonicalHash(c.BootstrapJSON); e != nil {
		return nil, errors.New("invalid development bootstrap")
	}
	var value struct {
		PrincipalID  string `json:"principalId"`
		SessionEpoch uint64 `json:"sessionEpoch"`
		AccessToken  string `json:"accessToken"`
		ContentHash  string `json:"contentHash"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(c.BootstrapJSON)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&value) != nil || !bootstrapPrincipal.MatchString(value.PrincipalID) || value.SessionEpoch > 9007199254740991 || !strings.HasPrefix(value.AccessToken, "de_local_") || len(value.AccessToken) > 8192 || len(value.AccessToken) < 40 || !bootstrapHash.MatchString(value.ContentHash) {
		return nil, errors.New("bounded local bootstrap required")
	}
	bootstrap, e := json.Marshal(value)
	if e != nil {
		return nil, e
	}
	h, e := newDevelopmentStaticHost(c.Host, c.PlayerDirectory, bootstrap, "__DREAMECHO_DEVELOPMENT__", c.API)
	if e != nil {
		return nil, e
	}
	h.publicPreview = true
	h.studioDestination = developmentStudioDestination(c.StudioHost)
	h.privatePlaytestEnabled = c.PrivatePlaytestEnabled
	h.playerRetailTurnsEnabled = c.PlayerRetailTurnsEnabled
	h.mediaEnabled = c.MediaEnabled
	h.retailPurchasesEnabled = c.RetailPurchasesEnabled
	h.communityEnabled = c.CommunityEnabled
	return h, nil
}

// The two typed constructors choose their own fixed bootstrap global. Callers
// cannot mix a Player credential with the Studio workspace through configuration.
func newDevelopmentStaticHost(host, buildDirectory string, bootstrap []byte, global string, api http.Handler) (*developmentHost, error) {
	directory, e := filepath.Abs(buildDirectory)
	if e != nil {
		return nil, e
	}
	root, e := os.OpenRoot(directory)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	assets, e := freezeDevelopmentAssets(root)
	if e != nil {
		return nil, e
	}
	return &developmentHost{host: host, assets: assets, bootstrap: bootstrap, bootstrapGlobal: global, api: api}, nil
}
func (h *developmentHost) Close() error { return nil }
func (h *developmentHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	remote, _, e := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(remote)
	origin := r.Header.Get("Origin")
	site := r.Header.Get("Sec-Fetch-Site")
	if e != nil || ip == nil || !ip.IsLoopback() || r.Host != h.host || r.URL.RawPath != "" {
		http.Error(w, "DreamEcho development host denied", http.StatusForbidden)
		return
	}
	if h.publicPreview && r.URL.Path == developmentPublicPreviewPath {
		h.servePublicPreview(w, r)
		return
	}
	if h.publicPreview && r.URL.Path == developmentApprovedPlayerEntryPath {
		h.serveApprovedPlayerEntry(w, r)
		return
	}
	if h.studioEntry && r.URL.Path == developmentStudioEntryPath {
		h.serveStudioEntry(w, r)
		return
	}
	if h.publicPreview && strings.HasPrefix(r.URL.Path, developmentPrivatePlaytestEntryPath) {
		h.servePrivatePlaytestLanding(w, r)
		return
	}
	if (origin != "" && origin != "http://"+h.host) || (site != "" && site != "none" && site != "same-origin") {
		http.Error(w, "DreamEcho development host denied", http.StatusForbidden)
		return
	}
	if strings.HasPrefix(r.URL.Path, developmentOpenPrivatePlaytestPath) {
		h.openPrivatePlaytest(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, developmentPrivatePlaytestPath) {
		h.servePrivatePlaytestDocument(w, r)
		return
	}
	if r.URL.Path == developmentOpenApprovedPlayerPath {
		h.openApprovedPlayer(w, r)
		return
	}
	if r.URL.Path == developmentOpenStudioPath {
		h.openStudio(w, r)
		return
	}
	if h.previewDestination != "" && r.URL.Path == developmentOpenPlayerPreviewPath {
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "Method unavailable", 405)
			return
		}
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			http.Error(w, "Preview parameters unavailable", 400)
			return
		}
		http.Redirect(w, r, h.previewDestination, http.StatusFound)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/dreamecho/") {
		h.api.ServeHTTP(w, r)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method unavailable", http.StatusMethodNotAllowed)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	if !fs.ValidPath(path) || strings.Contains(path, "\\") {
		http.NotFound(w, r)
		return
	}
	asset, exists := h.assets[path]
	if !exists {
		http.NotFound(w, r)
		return
	}
	if path == "index.html" {
		h.serveIndex(w, r, true)
		return
	}
	if value := mime.TypeByExtension(filepath.Ext(path)); value != "" {
		w.Header().Set("Content-Type", value)
	}
	http.ServeContent(w, r, filepath.Base(path), asset.modified, bytes.NewReader(asset.raw))
}

func NewLoopbackHTTPServer(address string, handler http.Handler) (*http.Server, error) {
	host, port, e := net.SplitHostPort(address)
	ip := net.ParseIP(host)
	if e != nil || ip == nil || !ip.IsLoopback() || port == "" || handler == nil {
		return nil, errors.New("literal loopback address and handler required")
	}
	return &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}, nil
}
