package domain

import "encoding/json"

// A real Core material-use artifact in a real viewer run. It is not an
// acquisition, World observation or the author's account-scoped upload origin.
type AuthoringAssetUse struct {
	SourceID, ManifestID, BindingID, AssetID, ObjectVersionID, ContentHash, LicenseVersion, TurnID, RunID string
	AssetVersion                                                                                          uint64
	SourceManifest, Audience                                                                              json.RawMessage
}
