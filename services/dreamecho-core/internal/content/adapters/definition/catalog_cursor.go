package definition

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"time"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
)

type DraftCatalogCursor struct{ base *CharacterCursor }

var _ ports.DraftCatalogCursorCodec = (*DraftCatalogCursor)(nil)

const draftCatalogCursorPurpose = "dreamecho.content.private_draft_catalog.cursor.v1"

type draftCatalogEnvelope struct {
	Kind             string                      `json:"kind"`
	Scope            domain.Scope                `json:"scope"`
	QueryFingerprint string                      `json:"queryFingerprint"`
	Position         domain.DraftCatalogPosition `json:"position"`
	ExpiresAt        time.Time                   `json:"expiresAt"`
}

func NewDraftCatalogCursorCodec(key []byte, ttl time.Duration) (*DraftCatalogCursor, error) {
	if ttl <= 0 || ttl > 10*time.Minute {
		return nil, domain.ErrDraftCatalogUnavailable
	}
	base, e := NewCharacterCursorCodec(key, ttl)
	if e != nil {
		return nil, domain.ErrDraftCatalogUnavailable
	}
	return &DraftCatalogCursor{base: base}, nil
}
func draftCatalogFingerprint(q domain.DraftListQuery) (string, error) {
	raw, e := json.Marshal(map[string]any{"limit": q.Limit})
	if e != nil {
		return "", e
	}
	return wire.CanonicalHash(raw)
}
func validDraftPosition(p domain.DraftCatalogPosition) bool {
	return p.Watermark > 0 && p.Watermark <= domain.MaxRevision && p.LastOrdinal > 0 && p.LastOrdinal <= p.Watermark && domain.TypedID(p.LastPackageID, "package")
}
func (c *DraftCatalogCursor) Encode(s domain.Scope, q domain.DraftListQuery, p domain.DraftCatalogPosition) (string, error) {
	if c == nil || c.base == nil {
		return "", domain.ErrDraftCatalogUnavailable
	}
	if s.Validate() != nil || q.Limit < 1 || q.Limit > 32 || !validDraftPosition(p) {
		return "", domain.ErrDraftCatalogCursor
	}
	fp, e := draftCatalogFingerprint(q)
	if e != nil {
		return "", domain.ErrDraftCatalogCursor
	}
	raw, e := json.Marshal(draftCatalogEnvelope{Kind: draftCatalogCursorPurpose, Scope: s, QueryFingerprint: fp, Position: p, ExpiresAt: time.Now().UTC().Add(c.base.ttl)})
	if e != nil {
		return "", domain.ErrDraftCatalogCursor
	}
	nonce := make([]byte, c.base.aead.NonceSize())
	if _, e = io.ReadFull(rand.Reader, nonce); e != nil {
		return "", domain.ErrDraftCatalogUnavailable
	}
	sealed := c.base.aead.Seal(nonce, nonce, raw, []byte(draftCatalogCursorPurpose))
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}
func (c *DraftCatalogCursor) Decode(s domain.Scope, q domain.DraftListQuery, token string) (domain.DraftCatalogPosition, error) {
	if c == nil || c.base == nil {
		return domain.DraftCatalogPosition{}, domain.ErrDraftCatalogUnavailable
	}
	if s.Validate() != nil || q.Limit < 1 || q.Limit > 32 || len(token) < 32 || len(token) > 4096 {
		return domain.DraftCatalogPosition{}, domain.ErrDraftCatalogCursor
	}
	sealed, e := base64.RawURLEncoding.DecodeString(token)
	if e != nil || len(sealed) < c.base.aead.NonceSize()+c.base.aead.Overhead() {
		return domain.DraftCatalogPosition{}, domain.ErrDraftCatalogCursor
	}
	raw, e := c.base.aead.Open(nil, sealed[:c.base.aead.NonceSize()], sealed[c.base.aead.NonceSize():], []byte(draftCatalogCursorPurpose))
	if e != nil {
		return domain.DraftCatalogPosition{}, domain.ErrDraftCatalogCursor
	}
	var envelope draftCatalogEnvelope
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&envelope) != nil || decoder.Decode(new(any)) != io.EOF {
		return domain.DraftCatalogPosition{}, domain.ErrDraftCatalogCursor
	}
	fp, e := draftCatalogFingerprint(q)
	if e != nil || envelope.Kind != draftCatalogCursorPurpose || envelope.Scope != s || envelope.QueryFingerprint != fp || !envelope.ExpiresAt.After(time.Now().UTC()) || !validDraftPosition(envelope.Position) {
		return domain.DraftCatalogPosition{}, domain.ErrDraftCatalogCursor
	}
	return envelope.Position, nil
}
