package definition_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/internal/content/domain"
)

func TestCharacterAssetCursorBindsOwnerQueryWatermarkAndExpiry(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	c, err := definition.NewCharacterCursorCodec(key, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	s := domain.Scope{TenantID: "de_tenant_11111111111111111111111111", PrincipalID: "de_principal_11111111111111111111111111", Region: "character-tests"}
	q := domain.CharacterListQuery{Search: "Mira%_", Tags: []string{"public"}, Status: "active", Limit: 2}
	p := domain.CharacterPosition{Watermark: 9, LastCreatedAt: time.Now().UTC().Truncate(time.Microsecond), LastAssetID: "de_characterasset_11111111111111111111111111"}
	token, err := c.Encode(s, q, p)
	if err != nil {
		t.Fatal("valid directory continuation must encode", err)
	}
	got, err := c.Decode(s, q, token)
	if err != nil || got != p {
		t.Fatal("exact directory continuation lost", got, err)
	}
	other := s
	other.PrincipalID = "de_principal_22222222222222222222222222"
	if _, err = c.Decode(other, q, token); !errors.Is(err, domain.ErrCharacterCursor) {
		t.Fatal("foreign scope borrowed directory cursor", err)
	}
	changed := q
	changed.Search = "Mira"
	if _, err = c.Decode(s, changed, token); !errors.Is(err, domain.ErrCharacterCursor) {
		t.Fatal("query changed beneath cursor", err)
	}
	corrupt := []byte(token)
	if corrupt[len(corrupt)/2] == 'A' {
		corrupt[len(corrupt)/2] = 'B'
	} else {
		corrupt[len(corrupt)/2] = 'A'
	}
	if _, err = c.Decode(s, q, string(corrupt)); !errors.Is(err, domain.ErrCharacterCursor) {
		t.Fatal("modified cursor accepted", err)
	}
	rotated, _ := definition.NewCharacterCursorCodec(bytes.Repeat([]byte{8}, 32), time.Second)
	if _, err = rotated.Decode(s, q, token); !errors.Is(err, domain.ErrCharacterCursor) {
		t.Fatal("rotated key accepted old cursor", err)
	}
	short, _ := definition.NewCharacterCursorCodec(key, time.Millisecond)
	expiring, err := short.Encode(s, q, p)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err = short.Decode(s, q, expiring); !errors.Is(err, domain.ErrCharacterCursor) {
		t.Fatal("expired cursor accepted", err)
	}
}
