package httptransport

import (
	"net/http"
	"strings"
	"time"

	asset "dreamecho.local/core/internal/asset/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

// Read-only original metadata remains queryable after permission expiry or
// logical erasure. No body, grant renewal, object I/O or new command is executed.
func (h *MediaHandler) serveMediaOriginal(w http.ResponseWriter, r *http.Request, sub identity.Subject, path string) bool {
	if r.Method != http.MethodPost {
		return false
	}
	var out any
	var err error
	switch {
	case path == "playtest-shares/original":
		var q struct {
			GrantID      string    `json:"grantId"`
			AssetID      string    `json:"assetId"`
			AssetVersion uint64    `json:"assetVersion"`
			ExpiresAt    time.Time `json:"expiresAt"`
		}
		err = mediaDecodeContract(r, 2048, &q, h.validator, "MediaPlaytestShareRequestV1")
		if err == nil {
			out, err = h.media.InspectShare(r.Context(), sub, asset.PlaytestShare{GrantID: q.GrantID, AssetID: q.AssetID, AssetVersion: q.AssetVersion, ExpiresAt: q.ExpiresAt})
		}
	case path == "license-originals":
		var q struct {
			LicenseID string `json:"licenseId"`
			Version   string `json:"licenseVersion"`
		}
		err = mediaDecodeContract(r, 2048, &q, h.validator, "MediaLicenseOriginalQueryV1")
		if err == nil {
			out, err = h.media.InspectLicense(r.Context(), sub, q.LicenseID, q.Version)
		}
	case strings.HasPrefix(path, "assets/") && strings.HasSuffix(path, "/lifecycle/original"):
		parts := strings.Split(path, "/")
		if len(parts) != 4 {
			mediaError(w, asset.ErrInvalid)
			return true
		}
		var q struct {
			CommandID string `json:"commandId"`
			Action    string `json:"action"`
		}
		err = mediaDecodeContract(r, 2048, &q, h.validator, "MediaLifecycleRequestV1")
		if err == nil {
			out, err = h.media.InspectLifecycle(r.Context(), sub, parts[1], q.CommandID, q.Action)
		}
	case strings.HasPrefix(path, "assets/") && strings.HasSuffix(path, "/erasure-status"):
		parts := strings.Split(path, "/")
		if len(parts) != 3 {
			mediaError(w, asset.ErrInvalid)
			return true
		}
		var q struct{}
		err = mediaDecodeContract(r, 16, &q, h.validator, "MediaEmptyBodyV1")
		if err == nil {
			out, err = h.media.InspectErasure(r.Context(), sub, parts[1])
		}
	default:
		return false
	}
	if err != nil {
		mediaError(w, err)
	} else {
		mediaJSON(w, 200, out)
	}
	return true
}
