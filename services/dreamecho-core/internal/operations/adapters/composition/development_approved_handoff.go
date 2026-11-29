package composition

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
)

const developmentOpenApprovedPlayerPath = "/_dreamecho/development/open-approved-player"
const developmentApprovedPlayerEntryPath = "/_dreamecho/development/approved-player-entry"

// The fragment is never sent to this server. Unknown references are removed;
// the Player's existing decoder and Core still validate any approved locator.
const approvedPlayerEntryScript = `(function(){var h=location.hash,a=document.getElementById('enter'),m=document.getElementById('message'),prefix='#dreamecho-approved-story?',keys=['schemaVersion','authorPrincipalId','publicationId','publicationHash','locale'],ok=false;if(h.startsWith(prefix)&&h.length<=1024){var p=new URLSearchParams(h.slice(prefix.length)),e=Array.from(p.entries()),v=Object.fromEntries(e);ok=e.length===keys.length&&keys.every(function(k,i){return e[i][0]===k})&&v.schemaVersion==='1'&&/^de_principal_[0-9a-hjkmnp-tv-z]{26}$/.test(v.authorPrincipalId)&&/^de_publication_[0-9a-hjkmnp-tv-z]{26}$/.test(v.publicationId)&&/^sha256:[a-f0-9]{64}$/.test(v.publicationHash)&&/^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$/.test(v.locale)&&v.locale.length<=35&&prefix+p.toString()===h}if(ok){a.href='/'+h;a.hidden=false}else{history.replaceState(null,'',location.pathname);m.textContent='Invalid approved story reference. Return to Studio. / 试玩引用无效，请返回 Studio。';}})();`

func (h *developmentHost) openApprovedPlayer(w http.ResponseWriter, r *http.Request) {
	if !h.studioEntry || h.privatePlaytestDestination == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method unavailable", 405)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "Parameters unavailable", 400)
		return
	}
	if !publicPreviewNavigation(r) {
		http.Error(w, "Document navigation required", 403)
		return
	}
	destination := (&url.URL{Scheme: "http", Host: h.privatePlaytestDestination, Path: developmentApprovedPlayerEntryPath}).String()
	http.Redirect(w, r, destination, http.StatusFound)
}
func (h *developmentHost) serveApprovedPlayerEntry(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method unavailable", 405)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "Parameters unavailable", 400)
		return
	}
	if !publicPreviewNavigation(r) {
		http.Error(w, "Document navigation required", 403)
		return
	}
	sum := sha256.Sum256([]byte(approvedPlayerEntryScript))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == "GET" {
		_, _ = w.Write([]byte(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>DreamEcho approved story</title></head><body><h1>Approved story / 已批准的故事</h1><p>Continue using your separate player identity. / 将使用独立的玩家身份继续。</p><p id="message"></p><a id="enter" hidden>Open player / 进入玩家世界</a><script>` + approvedPlayerEntryScript + `</script></body></html>`))
	}
}
