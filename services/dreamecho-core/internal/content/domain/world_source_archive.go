package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

type WorldSourceReference struct {
	SourceID       *string `json:"sourceId"`
	SourceRevision *string `json:"sourceRevision"`
}
type WorldSourceArchiveInput struct {
	ArchiveID       string               `json:"archiveId"`
	Format          string               `json:"format"`
	PayloadJSON     string               `json:"payloadJson"`
	PayloadSHA256   string               `json:"payloadSha256"`
	SourceReference WorldSourceReference `json:"sourceReference"`
}
type WorldSourceArchiveMetadata struct {
	ArchiveID        string               `json:"archiveId"`
	Format           string               `json:"format"`
	PayloadSHA256    string               `json:"payloadSha256"`
	PayloadUTF8Bytes uint64               `json:"payloadUtf8Bytes"`
	SourceReference  WorldSourceReference `json:"sourceReference"`
	CreatedAt        time.Time            `json:"createdAt"`
}
type WorldSourceArchiveQuery struct {
	PackageID, DraftID string
	Revision           uint64
	ContentHash        string
}
type WorldSourceArchiveSnapshot struct {
	Availability  string
	Metadata      *WorldSourceArchiveMetadata
	PayloadJSON   string
	Reason        string
	UnavailableAt time.Time
}
type WorldSourceArchiveErasureCommand struct{ ArchiveID, PayloadSHA256, ErasureID string }
type WorldSourceArchiveErasure struct {
	ArchiveID     string    `json:"archiveId"`
	PayloadSHA256 string    `json:"payloadSha256"`
	ErasureID     string    `json:"erasureId"`
	ErasedAt      time.Time `json:"erasedAt"`
}

func WorldSourceRawHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return "sha256:" + hex.EncodeToString(sum[:])
}
func (q WorldSourceArchiveQuery) Validate() error {
	if !TypedID(q.PackageID, "package") || !TypedID(q.DraftID, "draft") || q.Revision < 1 || q.Revision > MaxRevision || !ValidHash(q.ContentHash) {
		return ErrInvalid
	}
	return nil
}
func (i WorldSourceArchiveInput) Validate() error {
	if !TypedID(i.ArchiveID, "worldsource") || i.Format != "jtgo.theater_definition.v1" || len(i.PayloadJSON) < 2 || len(i.PayloadJSON) > MaxWorldSourceBytes || !utf8.ValidString(i.PayloadJSON) || WorldSourceRawHash(i.PayloadJSON) != i.PayloadSHA256 {
		return ErrInvalid
	}
	for _, value := range []*string{i.SourceReference.SourceID, i.SourceReference.SourceRevision} {
		if value != nil && (!utf8.ValidString(*value) || len([]rune(*value)) < 1 || len([]rune(*value)) > 256) {
			return ErrInvalid
		}
	}
	return validateWorldArchiveJSON(i.PayloadJSON)
}

// Source numbers remain lexical data; no float conversion or source execution.
// Every scalar and decoded object key is checked before source persistence.
func validateWorldArchiveJSON(raw string) error {
	for at := 0; at < len(raw); at++ {
		if raw[at] != '"' {
			continue
		}
		at++
		for at < len(raw) && raw[at] != '"' {
			if raw[at] == '\\' {
				at++
				if at >= len(raw) {
					return ErrInvalid
				}
				if raw[at] == 'u' {
					if at+4 >= len(raw) {
						return ErrInvalid
					}
					first, e := hex.DecodeString(raw[at+1 : at+5])
					if e != nil {
						return ErrInvalid
					}
					code := uint16(first[0])<<8 | uint16(first[1])
					at += 4
					if code >= 0xd800 && code <= 0xdbff {
						if at+6 >= len(raw) || raw[at+1:at+3] != "\\u" {
							return ErrInvalid
						}
						second, e := hex.DecodeString(raw[at+3 : at+7])
						if e != nil {
							return ErrInvalid
						}
						low := uint16(second[0])<<8 | uint16(second[1])
						if low < 0xdc00 || low > 0xdfff {
							return ErrInvalid
						}
						at += 6
					} else if code >= 0xdc00 && code <= 0xdfff {
						return ErrInvalid
					}
				}
			}
			at++
		}
		if at >= len(raw) {
			return ErrInvalid
		}
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	nodes := 0
	var walk func(int) error
	walk = func(depth int) error {
		nodes++
		if nodes > 200000 {
			return ErrInvalid
		}
		token, e := decoder.Token()
		if e != nil {
			return ErrInvalid
		}
		delimiter, container := token.(json.Delim)
		if !container {
			return nil
		}
		if depth >= 64 {
			return ErrInvalid
		}
		if delimiter != '{' && delimiter != '[' {
			return ErrInvalid
		}
		keys := map[string]bool{}
		items := 0
		for decoder.More() {
			if delimiter == '{' {
				key, e := decoder.Token()
				if e != nil {
					return ErrInvalid
				}
				name, ok := key.(string)
				if !ok || len([]rune(name)) > 1024 || keys[name] {
					return ErrInvalid
				}
				keys[name] = true
			} else {
				items++
				if items > 4096 {
					return ErrInvalid
				}
			}
			if walk(depth+1) != nil {
				return ErrInvalid
			}
		}
		end, e := decoder.Token()
		if e != nil || end != map[json.Delim]json.Delim{'{': '}', '[': ']'}[delimiter] {
			return ErrInvalid
		}
		return nil
	}
	if walk(0) != nil {
		return ErrInvalid
	}
	if _, e := decoder.Token(); e != io.EOF {
		return ErrInvalid
	}
	if !strings.HasPrefix(strings.TrimLeft(raw, " \r\n\t"), "{") {
		return ErrInvalid
	}
	return nil
}

// Legacy requests keep their exact 1MiB cap. Only the explicit attached archive
// envelope can use the bounded larger upload; its decoder still checks every field.
func WithinWorldSourceRequestBudget(raw []byte) bool {
	if len(raw) <= MaxRequestBytes {
		return true
	}
	if len(raw) > MaxWorldSourceRequestBytes {
		return false
	}
	var envelope struct {
		WorldSourceArchive json.RawMessage `json:"worldSourceArchive"`
	}
	return json.Unmarshal(raw, &envelope) == nil && len(envelope.WorldSourceArchive) > 2 && string(envelope.WorldSourceArchive) != "null"
}
