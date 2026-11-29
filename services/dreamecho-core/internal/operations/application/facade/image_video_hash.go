package facade

import "encoding/json"

// imageVideoJSONHash hashes an existing JSON value, without encoding its bytes again.
func imageVideoJSONHash(raw []byte) (string, error) { return canonicalHash(raw) }

// imageVideoObjectHash serializes an object before hashing its canonical JSON.
func imageVideoObjectHash(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return canonicalHash(raw)
}

func imageVideoJSONEqual(left, right []byte) (bool, error) {
	a, err := imageVideoJSONHash(left)
	if err != nil {
		return false, err
	}
	b, err := imageVideoJSONHash(right)
	if err != nil {
		return false, err
	}
	return a == b, nil
}
