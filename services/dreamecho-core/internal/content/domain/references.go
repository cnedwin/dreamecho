package domain

// CharacterReference binds a world-local slot to an immutable reusable asset.
// It grants neither acquired memory nor public disclosure rights.
type CharacterReference struct {
	CharacterID      string `json:"characterId"`
	CharacterAssetID string `json:"characterAssetId"`
	Revision         uint64 `json:"revision"`
	ContentHash      string `json:"contentHash"`
}

func (r CharacterReference) Validate() error {
	if !TypedID(r.CharacterID, "character") || !TypedID(r.CharacterAssetID, "characterasset") || r.Revision < 1 || r.Revision > MaxRevision || !ValidHash(r.ContentHash) {
		return ErrInvalid
	}
	return nil
}
