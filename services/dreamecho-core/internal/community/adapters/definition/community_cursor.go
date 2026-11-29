package definition

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	community "dreamecho.local/core/internal/community/application/facade"
	"dreamecho.local/core/internal/community/domain"
	"encoding/base64"
	"regexp"
	"strings"
	"time"
)

type CursorCodec struct {
	keyID  string
	cipher cipher.AEAD
	now    func() time.Time
}

func NewCursorCodec(keyID string, key []byte, now func() time.Time) (*CursorCodec, error) {
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`).MatchString(keyID) || len(key) != 32 || now == nil {
		return nil, domain.ErrUnavailable
	}
	block, e := aes.NewCipher(append([]byte(nil), key...))
	if e != nil {
		return nil, e
	}
	aead, e := cipher.NewGCM(block)
	if e != nil {
		return nil, e
	}
	return &CursorCodec{keyID, aead, now}, nil
}

type envelope struct {
	SchemaVersion string          `json:"schemaVersion"`
	BindingHash   string          `json:"bindingHash"`
	Position      domain.Position `json:"position"`
}

func binding(a domain.Actor, q domain.Query) string {
	q.Cursor = nil
	raw, _ := community.Canonical(struct {
		TenantID             string       `json:"tenantId"`
		PrincipalID          string       `json:"principalId"`
		Region               string       `json:"region"`
		Role                 string       `json:"role"`
		SessionEpoch         uint64       `json:"sessionEpoch"`
		AuthorizationVersion uint64       `json:"authorizationVersion"`
		Query                domain.Query `json:"query"`
	}{a.TenantID, a.PrincipalID, a.Region, a.Role, a.SessionEpoch, a.AuthorizationVersion, q})
	return domain.Hash(raw)
}
func (c *CursorCodec) Encode(a domain.Actor, q domain.Query, p domain.Position) (string, error) {
	if c == nil || !a.Valid() || !q.Valid(a.Role) || !p.ExpiresAt.After(c.now()) || p.ExpiresAt.After(c.now().Add(15*time.Second)) || p.LastOrdinal > p.Watermark || p.VisibilityRevision < 1 || p.PrivacyEpoch < 1 {
		return "", domain.ErrConflict
	}
	raw, e := community.Canonical(envelope{"1", binding(a, q), p})
	if e != nil {
		return "", e
	}
	nonce := make([]byte, c.cipher.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return "", e
	}
	sealed := c.cipher.Seal(nonce, nonce, raw, []byte("dreamecho.community.cursor.v1:"+c.keyID))
	return c.keyID + "." + base64.RawURLEncoding.EncodeToString(sealed), nil
}
func (c *CursorCodec) Decode(a domain.Actor, q domain.Query, token string) (domain.Position, error) {
	var out domain.Position
	if c == nil || len(token) > 4096 || !a.Valid() || !q.Valid(a.Role) {
		return out, domain.ErrConflict
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] != c.keyID {
		return out, domain.ErrConflict
	}
	sealed, e := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if e != nil || len(sealed) < c.cipher.NonceSize()+c.cipher.Overhead() {
		return out, domain.ErrConflict
	}
	nonce := sealed[:c.cipher.NonceSize()]
	raw, e := c.cipher.Open(nil, nonce, sealed[c.cipher.NonceSize():], []byte("dreamecho.community.cursor.v1:"+c.keyID))
	if e != nil {
		return out, domain.ErrConflict
	}
	var wire envelope
	if community.ClosedJSON(raw, &wire) != nil || wire.SchemaVersion != "1" || wire.BindingHash != binding(a, q) || wire.Position.LastOrdinal > wire.Position.Watermark || wire.Position.VisibilityRevision < 1 || wire.Position.PrivacyEpoch < 1 || !wire.Position.ExpiresAt.After(c.now()) || wire.Position.ExpiresAt.After(c.now().Add(15*time.Second)) {
		return out, domain.ErrConflict
	}
	return wire.Position, nil
}
